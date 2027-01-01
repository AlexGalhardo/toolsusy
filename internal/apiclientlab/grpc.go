package apiclientlab

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection/grpc_reflection_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

// GRPCMethodInfo describes a single RPC method discovered from reflection or descriptors.
type GRPCMethodInfo struct {
	Name            string `json:"name"`
	FullName        string `json:"full_name"`
	InputType       string `json:"input_type"`
	OutputType      string `json:"output_type"`
	ClientStreaming bool   `json:"client_streaming"`
	ServerStreaming bool   `json:"server_streaming"`
	RequestSkeleton string `json:"request_skeleton,omitempty"`
}

// GRPCServiceInfo describes a discovered gRPC service and its RPC methods.
type GRPCServiceInfo struct {
	Name    string           `json:"name"`
	Methods []GRPCMethodInfo `json:"methods"`
}

// GRPCInvokeRequest configures a dynamic gRPC Unary or Server-Streaming invocation.
type GRPCInvokeRequest struct {
	Target        string                          `json:"target"`
	Service       string                          `json:"service"`
	Method        string                          `json:"method"`
	Payload       string                          `json:"payload"`
	Metadata      []KeyValue                      `json:"metadata,omitempty"`
	Auth          AuthConfig                      `json:"auth,omitzero"`
	Plaintext     bool                            `json:"plaintext,omitempty"`
	TLSInsecure   bool                            `json:"tls_insecure,omitempty"`
	Timeout       time.Duration                   `json:"timeout_ns,omitempty"`
	DescriptorSet *descriptorpb.FileDescriptorSet `json:"-"`
}

// GRPCResponse holds the structured outcome of an executed gRPC RPC.
type GRPCResponse struct {
	StatusCode    string              `json:"status_code"`
	StatusCodeNum int                 `json:"status_code_num"`
	StatusMessage string              `json:"status_message,omitempty"`
	Headers       map[string][]string `json:"headers,omitempty"`
	Trailers      map[string][]string `json:"trailers,omitempty"`
	Messages      []string            `json:"messages,omitempty"`
	ElapsedMS     float64             `json:"elapsed_ms"`
}

// DiscoverGRPCServices queries a gRPC server via Server Reflection (v1 with
// automatic fallback to v1alpha) and returns discovered services and descriptors.
func DiscoverGRPCServices(
	ctx context.Context,
	target string,
	plaintext bool,
	tlsInsecure bool,
	meta []KeyValue,
	limits Limits,
) ([]GRPCServiceInfo, *protoregistry.Files, error) {
	eff := limits.Effective()
	if tlsInsecure && eff.DisallowInsecureTLS {
		return nil, nil, ErrInsecureTLSDisallowed
	}

	conn, err := dialGRPC(target, plaintext, tlsInsecure, eff)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		_ = conn.Close()
	}()

	callCtx, cancel := context.WithTimeout(ctx, eff.Timeout)
	defer cancel()

	callCtx = attachGRPCMetadata(callCtx, meta, AuthConfig{})

	fds, err := reflectDescriptorSet(callCtx, conn, reflectionMethodV1)
	if err != nil && status.Code(err) == codes.Unimplemented {
		fds, err = reflectDescriptorSet(callCtx, conn, reflectionMethodV1Alpha)
	}

	if err != nil {
		return nil, nil, fmt.Errorf("gRPC reflection: %w", err)
	}

	return buildServicesFromDescriptorSet(fds)
}

// LoadGRPCDescriptorSetBytes parses a compiled protobuf FileDescriptorSet (.pb)
// and returns discovered services and a descriptor registry.
func LoadGRPCDescriptorSetBytes(data []byte) ([]GRPCServiceInfo, *protoregistry.Files, error) {
	var fds descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(data, &fds); err != nil {
		return nil, nil, fmt.Errorf("unmarshal FileDescriptorSet: %w", err)
	}

	return buildServicesFromDescriptorSet(&fds)
}

// LoadGRPCDescriptorSetFile reads a compiled protobuf FileDescriptorSet (.pb) file
// from disk and returns discovered services and a descriptor registry.
func LoadGRPCDescriptorSetFile(path string) ([]GRPCServiceInfo, *protoregistry.Files, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, nil, fmt.Errorf("read descriptor set %q: %w", path, err)
	}

	return LoadGRPCDescriptorSetBytes(data)
}

// LoadGRPCProtoSources parses one or more proto3 source files (keyed by filename)
// into a descriptor registry and discovered service list.
func LoadGRPCProtoSources(sources map[string]string) ([]GRPCServiceInfo, *protoregistry.Files, error) {
	if len(sources) == 0 {
		return nil, nil, fmt.Errorf("%w: no proto sources provided", ErrInvalidRequest)
	}

	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}

	slices.Sort(names)

	fds := &descriptorpb.FileDescriptorSet{}
	for _, name := range names {
		fdp, err := ParseProtoSource(name, sources[name])
		if err != nil {
			return nil, nil, fmt.Errorf("parse proto %q: %w", name, err)
		}

		fds.File = append(fds.File, fdp)
	}

	return buildServicesFromDescriptorSet(fds)
}

// LoadGRPCProtoFiles reads proto3 text files from disk and parses them into a
// descriptor registry and discovered service list.
func LoadGRPCProtoFiles(paths []string) ([]GRPCServiceInfo, *protoregistry.Files, error) {
	if len(paths) == 0 {
		return nil, nil, fmt.Errorf("%w: no proto files provided", ErrInvalidRequest)
	}

	sources := make(map[string]string, len(paths))
	for _, p := range paths {
		clean := filepath.Clean(p)
		data, err := os.ReadFile(clean)
		if err != nil {
			return nil, nil, fmt.Errorf("read proto file %q: %w", p, err)
		}

		sources[filepath.Base(clean)] = string(data)
	}

	return LoadGRPCProtoSources(sources)
}

// InvokeGRPC executes a dynamic Unary or Server-Streaming RPC using dynamicpb and protojson.
// When files is nil, descriptors are loaded from req.DescriptorSet or discovered via reflection.
func InvokeGRPC(
	ctx context.Context,
	req GRPCInvokeRequest,
	files *protoregistry.Files,
	limits Limits,
) (*GRPCResponse, error) {
	eff := limits.Effective()
	if req.TLSInsecure && eff.DisallowInsecureTLS {
		return nil, ErrInsecureTLSDisallowed
	}

	if strings.TrimSpace(req.Target) == "" {
		return nil, fmt.Errorf("%w: gRPC target is required", ErrInvalidRequest)
	}

	serviceName, methodName := splitGRPCServiceMethod(req.Service, req.Method)
	if serviceName == "" || methodName == "" {
		return nil, fmt.Errorf("%w: gRPC service and method are required", ErrInvalidRequest)
	}

	conn, err := dialGRPC(req.Target, req.Plaintext, req.TLSInsecure, eff)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = conn.Close()
	}()

	timeout := effectiveTimeout(req.Timeout, limits.Timeout, eff.Timeout)
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	callCtx = attachGRPCMetadata(callCtx, req.Metadata, req.Auth)

	reg := files
	if reg == nil {
		if req.DescriptorSet != nil {
			_, reg, err = buildServicesFromDescriptorSet(req.DescriptorSet)
			if err != nil {
				return nil, err
			}
		} else {
			fds, refErr := reflectDescriptorSet(callCtx, conn, reflectionMethodV1)
			if refErr != nil && status.Code(refErr) == codes.Unimplemented {
				fds, refErr = reflectDescriptorSet(callCtx, conn, reflectionMethodV1Alpha)
			}

			if refErr != nil {
				return nil, fmt.Errorf("gRPC reflection: %w", refErr)
			}

			_, reg, err = buildServicesFromDescriptorSet(fds)
			if err != nil {
				return nil, err
			}
		}
	}

	md, err := findGRPCMethod(reg, serviceName, methodName)
	if err != nil {
		return nil, err
	}

	if md.IsStreamingClient() {
		return nil, fmt.Errorf("%w: client-streaming RPC %s is not supported", ErrUnsupportedProtocol, md.FullName())
	}

	inMsg := dynamicpb.NewMessage(md.Input())
	payload := strings.TrimSpace(req.Payload)
	if payload == "" {
		payload = "{}"
	}

	if err := (protojson.UnmarshalOptions{DiscardUnknown: false}).Unmarshal([]byte(payload), inMsg); err != nil {
		return nil, fmt.Errorf("%w: unmarshal gRPC payload: %w", ErrInvalidJSON, err)
	}

	fullMethod := fmt.Sprintf("/%s/%s", md.Parent().FullName(), md.Name())
	marshalOpts := protojson.MarshalOptions{
		Multiline:       true,
		Indent:          "  ",
		EmitUnpopulated: true,
	}

	start := time.Now()

	if md.IsStreamingServer() {
		return invokeGRPCServerStream(
			callCtx,
			conn,
			fullMethod,
			inMsg,
			md.Output(),
			marshalOpts,
			eff.MaxResponseBytes,
			start,
		)
	}

	return invokeGRPCUnary(callCtx, conn, fullMethod, inMsg, md.Output(), marshalOpts, start)
}

func invokeGRPCUnary(
	ctx context.Context,
	conn *grpc.ClientConn,
	fullMethod string,
	inMsg *dynamicpb.Message,
	outDesc protoreflect.MessageDescriptor,
	marshalOpts protojson.MarshalOptions,
	start time.Time,
) (*GRPCResponse, error) {
	outMsg := dynamicpb.NewMessage(outDesc)

	var (
		respHeaders  metadata.MD
		respTrailers metadata.MD
	)

	err := conn.Invoke(ctx, fullMethod, inMsg, outMsg, grpc.Header(&respHeaders), grpc.Trailer(&respTrailers))
	elapsed := durationMS(time.Since(start))

	st, _ := status.FromError(err)
	resp := &GRPCResponse{
		StatusCode:    st.Code().String(),
		StatusCodeNum: int(st.Code()),
		StatusMessage: st.Message(),
		Headers:       mdToMap(respHeaders),
		Trailers:      mdToMap(respTrailers),
		ElapsedMS:     elapsed,
	}

	if err == nil {
		rendered, mErr := marshalOpts.Marshal(outMsg)
		if mErr != nil {
			return nil, fmt.Errorf("marshal gRPC response: %w", mErr)
		}

		resp.Messages = []string{string(rendered)}
	}

	return resp, nil
}

func invokeGRPCServerStream(
	ctx context.Context,
	conn *grpc.ClientConn,
	fullMethod string,
	inMsg *dynamicpb.Message,
	outDesc protoreflect.MessageDescriptor,
	marshalOpts protojson.MarshalOptions,
	maxBytes int64,
	start time.Time,
) (*GRPCResponse, error) {
	stream, err := conn.NewStream(ctx, &grpc.StreamDesc{ServerStreams: true}, fullMethod)
	if err != nil {
		st, _ := status.FromError(err)
		return &GRPCResponse{
			StatusCode:    st.Code().String(),
			StatusCodeNum: int(st.Code()),
			StatusMessage: st.Message(),
			ElapsedMS:     durationMS(time.Since(start)),
		}, nil
	}

	if err := stream.SendMsg(inMsg); err != nil {
		st, _ := status.FromError(err)
		return &GRPCResponse{
			StatusCode:    st.Code().String(),
			StatusCodeNum: int(st.Code()),
			StatusMessage: st.Message(),
			Trailers:      mdToMap(stream.Trailer()),
			ElapsedMS:     durationMS(time.Since(start)),
		}, nil
	}

	if err := stream.CloseSend(); err != nil {
		st, _ := status.FromError(err)
		return &GRPCResponse{
			StatusCode:    st.Code().String(),
			StatusCodeNum: int(st.Code()),
			StatusMessage: st.Message(),
			Trailers:      mdToMap(stream.Trailer()),
			ElapsedMS:     durationMS(time.Since(start)),
		}, nil
	}

	respHeaders, _ := stream.Header()

	var (
		messages   []string
		totalBytes int64
		recvErr    error
	)

	for {
		outMsg := dynamicpb.NewMessage(outDesc)
		err := stream.RecvMsg(outMsg)
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			recvErr = err
			break
		}

		rendered, mErr := marshalOpts.Marshal(outMsg)
		if mErr != nil {
			return nil, fmt.Errorf("marshal gRPC stream message: %w", mErr)
		}

		totalBytes += int64(len(rendered))
		if maxBytes > 0 && totalBytes > maxBytes {
			return nil, fmt.Errorf("%w: gRPC stream exceeded %d bytes", ErrResponseTooLarge, maxBytes)
		}

		messages = append(messages, string(rendered))
	}

	elapsed := durationMS(time.Since(start))
	st, _ := status.FromError(recvErr)

	return &GRPCResponse{
		StatusCode:    st.Code().String(),
		StatusCodeNum: int(st.Code()),
		StatusMessage: st.Message(),
		Headers:       mdToMap(respHeaders),
		Trailers:      mdToMap(stream.Trailer()),
		Messages:      messages,
		ElapsedMS:     elapsed,
	}, nil
}

func dialGRPC(target string, plaintext bool, tlsInsecure bool, eff Limits) (*grpc.ClientConn, error) {
	cleaned := strings.TrimSpace(target)
	if trimmed, ok := strings.CutPrefix(cleaned, "grpc://"); ok {
		cleaned = trimmed
		plaintext = true
	} else if trimmed, ok := strings.CutPrefix(cleaned, "grpcs://"); ok {
		cleaned = trimmed
	}

	if cleaned == "" {
		return nil, fmt.Errorf("%w: empty gRPC target", ErrInvalidRequest)
	}

	var opts []grpc.DialOption

	if plaintext {
		opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	} else {
		tlsCfg := buildTLSConfig(nil, "", tlsInsecure)
		opts = append(opts, grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)))
	}

	if eff.DialContext != nil {
		opts = append(opts, grpc.WithContextDialer(func(ctx context.Context, addr string) (net.Conn, error) {
			return eff.DialContext(ctx, "tcp", addr)
		}))
	}

	if eff.MaxResponseBytes > 0 && eff.MaxResponseBytes <= int64(int(^uint(0)>>1)) {
		opts = append(opts, grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(int(eff.MaxResponseBytes))))
	}

	conn, err := grpc.NewClient(cleaned, opts...)
	if err != nil {
		return nil, fmt.Errorf("create gRPC client for %q: %w", cleaned, err)
	}

	return conn, nil
}

func attachGRPCMetadata(ctx context.Context, pairs []KeyValue, auth AuthConfig) context.Context {
	md := metadata.MD{}

	for _, kv := range pairs {
		if !kv.Enabled {
			continue
		}

		k := strings.ToLower(strings.TrimSpace(kv.Key))
		if k == "" {
			continue
		}

		md.Append(k, kv.Value)
	}

	switch auth.Type {
	case "", AuthNone:
	case AuthBearer:
		if auth.Token != "" {
			md.Set("authorization", "Bearer "+auth.Token)
		}
	case AuthBasic:
		if auth.Username != "" || auth.Password != "" {
			cred := base64.StdEncoding.EncodeToString([]byte(auth.Username + ":" + auth.Password))
			md.Set("authorization", "Basic "+cred)
		}
	case AuthAPIKey:
		if auth.APIKeyValue != "" {
			name := strings.ToLower(strings.TrimSpace(auth.APIKeyName))
			if name == "" {
				name = "x-api-key"
			}

			md.Set(name, auth.APIKeyValue)
		}
	}

	if len(md) == 0 {
		return ctx
	}

	return metadata.NewOutgoingContext(ctx, md)
}

func mdToMap(md metadata.MD) map[string][]string {
	if len(md) == 0 {
		return nil
	}

	out := make(map[string][]string, len(md))
	maps.Copy(out, md)

	return out
}

func splitGRPCServiceMethod(service, method string) (string, string) {
	svc := strings.TrimSpace(service)
	meth := strings.TrimSpace(method)

	if svc == "" && strings.Contains(meth, "/") {
		trimmed := strings.TrimPrefix(meth, "/")
		s, m, ok := strings.Cut(trimmed, "/")
		if ok {
			return s, m
		}
	}

	return svc, meth
}

func findGRPCMethod(files *protoregistry.Files, serviceName, methodName string) (protoreflect.MethodDescriptor, error) {
	desc, err := files.FindDescriptorByName(protoreflect.FullName(serviceName))
	if err != nil {
		return nil, fmt.Errorf("gRPC service %q not found: %w", serviceName, err)
	}

	sd, ok := desc.(protoreflect.ServiceDescriptor)
	if !ok {
		return nil, fmt.Errorf("%w: %q is not a gRPC service", ErrInvalidRequest, serviceName)
	}

	md := sd.Methods().ByName(protoreflect.Name(methodName))
	if md == nil {
		return nil, fmt.Errorf("%w: method %q not found in service %q", ErrInvalidRequest, methodName, serviceName)
	}

	return md, nil
}

const (
	reflectionMethodV1      = "/grpc.reflection.v1.ServerReflection/ServerReflectionInfo"
	reflectionMethodV1Alpha = "/grpc.reflection.v1alpha.ServerReflection/ServerReflectionInfo"
)

func grpcErrorCodeFromInt32(code int32) codes.Code {
	if code < 0 {
		return codes.Unknown
	}

	return codes.Code(code)
}

// reflectDescriptorSet runs the bidirectional gRPC Server Reflection protocol
// against either the v1 or wire-identical v1alpha endpoint.
func reflectDescriptorSet(
	ctx context.Context,
	conn *grpc.ClientConn,
	methodPath string,
) (*descriptorpb.FileDescriptorSet, error) {
	stream, err := conn.NewStream(ctx, &grpc.StreamDesc{
		ClientStreams: true,
		ServerStreams: true,
	}, methodPath)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = stream.CloseSend()
	}()

	roundTrip := func(req *grpc_reflection_v1.ServerReflectionRequest) (*grpc_reflection_v1.ServerReflectionResponse, error) {
		// Per grpc.ClientStream.SendMsg docs, io.EOF means the server already
		// closed the stream with a status (e.g. Unimplemented on v1); call
		// RecvMsg to retrieve the real gRPC status code.
		if err := stream.SendMsg(req); err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}

		resp := &grpc_reflection_v1.ServerReflectionResponse{}
		if err := stream.RecvMsg(resp); err != nil {
			return nil, err
		}

		return resp, nil
	}

	listResp, err := roundTrip(&grpc_reflection_v1.ServerReflectionRequest{
		MessageRequest: &grpc_reflection_v1.ServerReflectionRequest_ListServices{ListServices: "*"},
	})
	if err != nil {
		return nil, err
	}

	if errResp := listResp.GetErrorResponse(); errResp != nil {
		return nil, status.Error(grpcErrorCodeFromInt32(errResp.GetErrorCode()), errResp.GetErrorMessage())
	}

	services := listResp.GetListServicesResponse().GetService()
	seenFiles := make(map[string]*descriptorpb.FileDescriptorProto)

	addFDBytes := func(rawFiles [][]byte) error {
		for _, raw := range rawFiles {
			fdp := &descriptorpb.FileDescriptorProto{}
			if err := proto.Unmarshal(raw, fdp); err != nil {
				return err
			}

			if _, exists := seenFiles[fdp.GetName()]; !exists {
				seenFiles[fdp.GetName()] = fdp
			}
		}

		return nil
	}

	for _, svc := range services {
		name := svc.GetName()
		if strings.HasPrefix(name, "grpc.reflection.") {
			continue
		}

		resp, err := roundTrip(&grpc_reflection_v1.ServerReflectionRequest{
			MessageRequest: &grpc_reflection_v1.ServerReflectionRequest_FileContainingSymbol{
				FileContainingSymbol: name,
			},
		})
		if err != nil {
			return nil, err
		}

		if errResp := resp.GetErrorResponse(); errResp != nil {
			return nil, status.Error(grpcErrorCodeFromInt32(errResp.GetErrorCode()), errResp.GetErrorMessage())
		}

		if err := addFDBytes(resp.GetFileDescriptorResponse().GetFileDescriptorProto()); err != nil {
			return nil, err
		}
	}

	// Resolve transitive file dependencies.
	for {
		var missing []string
		for _, fdp := range seenFiles {
			for _, dep := range fdp.GetDependency() {
				if _, ok := seenFiles[dep]; !ok {
					missing = append(missing, dep)
				}
			}
		}

		if len(missing) == 0 {
			break
		}

		slices.Sort(missing)
		missing = slices.Compact(missing)

		for _, dep := range missing {
			resp, err := roundTrip(&grpc_reflection_v1.ServerReflectionRequest{
				MessageRequest: &grpc_reflection_v1.ServerReflectionRequest_FileByFilename{
					FileByFilename: dep,
				},
			})
			if err != nil {
				return nil, err
			}

			if resp.GetErrorResponse() != nil {
				continue
			}

			if err := addFDBytes(resp.GetFileDescriptorResponse().GetFileDescriptorProto()); err != nil {
				return nil, err
			}
		}
	}

	return collectSortedDescriptorSet(seenFiles), nil
}

func collectSortedDescriptorSet(seen map[string]*descriptorpb.FileDescriptorProto) *descriptorpb.FileDescriptorSet {
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}

	slices.Sort(names)

	fds := &descriptorpb.FileDescriptorSet{
		File: make([]*descriptorpb.FileDescriptorProto, 0, len(names)),
	}
	for _, name := range names {
		fds.File = append(fds.File, seen[name])
	}

	return fds
}

func buildServicesFromDescriptorSet(
	fds *descriptorpb.FileDescriptorSet,
) ([]GRPCServiceInfo, *protoregistry.Files, error) {
	reg, err := protodesc.NewFiles(fds)
	if err != nil {
		return nil, nil, fmt.Errorf("build protobuf file registry: %w", err)
	}

	var services []GRPCServiceInfo

	reg.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		svcs := fd.Services()
		for i := range svcs.Len() {
			sd := svcs.Get(i)
			svcName := string(sd.FullName())
			if strings.HasPrefix(svcName, "grpc.reflection.") {
				continue
			}

			info := GRPCServiceInfo{Name: svcName}
			methods := sd.Methods()
			for j := range methods.Len() {
				md := methods.Get(j)
				skeleton, _ := GenerateMessageSkeleton(md.Input())
				info.Methods = append(info.Methods, GRPCMethodInfo{
					Name:            string(md.Name()),
					FullName:        fmt.Sprintf("/%s/%s", svcName, md.Name()),
					InputType:       string(md.Input().FullName()),
					OutputType:      string(md.Output().FullName()),
					ClientStreaming: md.IsStreamingClient(),
					ServerStreaming: md.IsStreamingServer(),
					RequestSkeleton: skeleton,
				})
			}

			services = append(services, info)
		}

		return true
	})

	slices.SortFunc(services, func(a, b GRPCServiceInfo) int {
		return strings.Compare(a.Name, b.Name)
	})

	return services, reg, nil
}

// GenerateMessageSkeleton produces a pretty-printed JSON request payload skeleton
// from a protobuf MessageDescriptor with cycle protection.
func GenerateMessageSkeleton(md protoreflect.MessageDescriptor) (string, error) {
	if md == nil {
		return "{}", nil
	}

	obj := buildSkeletonObject(md, 0, map[protoreflect.FullName]bool{})

	encoded, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal skeleton JSON: %w", err)
	}

	return string(encoded), nil
}

func buildSkeletonObject(
	md protoreflect.MessageDescriptor,
	depth int,
	visited map[protoreflect.FullName]bool,
) any {
	switch md.FullName() {
	case "google.protobuf.Timestamp":
		return "2026-01-01T00:00:00Z"
	case "google.protobuf.Duration":
		return "1s"
	case "google.protobuf.Struct":
		return map[string]any{}
	case "google.protobuf.Empty":
		return map[string]any{}
	}

	if depth > 5 || visited[md.FullName()] {
		return map[string]any{}
	}

	nextVisited := make(map[protoreflect.FullName]bool, len(visited)+1)
	maps.Copy(nextVisited, visited)
	nextVisited[md.FullName()] = true

	fields := md.Fields()
	out := make(map[string]any, fields.Len())

	for i := range fields.Len() {
		fd := fields.Get(i)
		name := fd.JSONName()
		if name == "" {
			name = string(fd.Name())
		}

		if fd.IsMap() {
			keyStr := "key"
			if fd.MapKey().Kind() != protoreflect.StringKind {
				keyStr = "0"
			}

			out[name] = map[string]any{
				keyStr: skeletonFieldScalarOrMessage(fd.MapValue(), depth+1, nextVisited),
			}

			continue
		}

		if fd.IsList() {
			out[name] = []any{skeletonFieldScalarOrMessage(fd, depth+1, nextVisited)}
			continue
		}

		out[name] = skeletonFieldScalarOrMessage(fd, depth+1, nextVisited)
	}

	return out
}

func skeletonFieldScalarOrMessage(
	fd protoreflect.FieldDescriptor,
	depth int,
	visited map[protoreflect.FullName]bool,
) any {
	switch fd.Kind() {
	case protoreflect.BoolKind:
		return false
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind,
		protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return 0
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind,
		protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return "0"
	case protoreflect.FloatKind, protoreflect.DoubleKind:
		return 0.0
	case protoreflect.StringKind:
		return ""
	case protoreflect.BytesKind:
		return ""
	case protoreflect.EnumKind:
		if ed := fd.Enum(); ed != nil && ed.Values().Len() > 0 {
			return string(ed.Values().Get(0).Name())
		}

		return 0
	case protoreflect.MessageKind, protoreflect.GroupKind:
		return buildSkeletonObject(fd.Message(), depth, visited)
	default:
		return nil
	}
}

// --- Lightweight proto3 text parser ---

// ParseProtoSource parses a lightweight proto3 source string into a
// FileDescriptorProto supporting package, imports, enums, messages (nested,
// repeated, optional, map, oneof), and services/RPCs.
func ParseProtoSource(filename, content string) (*descriptorpb.FileDescriptorProto, error) {
	tokens := lexProto(content)
	p := &protoParser{
		tokens: tokens,
		fdp: &descriptorpb.FileDescriptorProto{
			Name:   new(filename),
			Syntax: new("proto3"),
		},
	}

	if err := p.parseFile(); err != nil {
		return nil, err
	}

	return p.fdp, nil
}

type protoParser struct {
	tokens []string
	pos    int
	fdp    *descriptorpb.FileDescriptorProto
}

func (p *protoParser) peek() string {
	if p.pos >= len(p.tokens) {
		return ""
	}

	return p.tokens[p.pos]
}

func (p *protoParser) next() string {
	if p.pos >= len(p.tokens) {
		return ""
	}

	tok := p.tokens[p.pos]
	p.pos++

	return tok
}

func (p *protoParser) expect(want string) error {
	got := p.next()
	if got != want {
		return fmt.Errorf("expected %q, got %q", want, got)
	}

	return nil
}

func (p *protoParser) parseFile() error {
	for p.pos < len(p.tokens) {
		tok := p.peek()
		switch tok {
		case ";":
			p.next()
		case "syntax":
			p.next()
			if err := p.expect("="); err != nil {
				return err
			}

			ver := strings.Trim(p.next(), `"'`)
			p.fdp.Syntax = new(ver)
			p.consumeSemicolon()
		case "package":
			p.next()
			pkg := p.readQualifiedIdent()
			p.fdp.Package = new(pkg)
			p.consumeSemicolon()
		case "import":
			p.next()
			if p.peek() == "public" || p.peek() == "weak" {
				p.next()
			}

			dep := strings.Trim(p.next(), `"'`)
			if dep != "" {
				p.fdp.Dependency = append(p.fdp.Dependency, dep)
			}

			p.consumeSemicolon()
		case "option":
			p.skipStatement()
		case "enum":
			ed, err := p.parseEnum()
			if err != nil {
				return err
			}

			p.fdp.EnumType = append(p.fdp.EnumType, ed)
		case "message":
			md, err := p.parseMessage("")
			if err != nil {
				return err
			}

			p.fdp.MessageType = append(p.fdp.MessageType, md)
		case "service":
			sd, err := p.parseService()
			if err != nil {
				return err
			}

			p.fdp.Service = append(p.fdp.Service, sd)
		default:
			return fmt.Errorf("unexpected top-level proto token %q", tok)
		}
	}

	p.resolveTypeReferences()

	return nil
}

func (p *protoParser) parseEnum() (*descriptorpb.EnumDescriptorProto, error) {
	p.next() // enum
	name := p.next()
	if err := p.expect("{"); err != nil {
		return nil, err
	}

	ed := &descriptorpb.EnumDescriptorProto{Name: new(name)}

	for p.pos < len(p.tokens) && p.peek() != "}" {
		tok := p.peek()
		switch tok {
		case ";":
			p.next()
		case "option", "reserved":
			p.skipStatement()
		default:
			vName := p.next()
			if err := p.expect("="); err != nil {
				return nil, err
			}

			numStr := p.next()
			if numStr == "-" {
				numStr += p.next()
			}

			num, err := strconv.ParseInt(numStr, 10, 32)
			if err != nil {
				return nil, fmt.Errorf("invalid enum number %q: %w", numStr, err)
			}

			p.skipFieldOptions()
			p.consumeSemicolon()

			ed.Value = append(ed.Value, &descriptorpb.EnumValueDescriptorProto{
				Name:   new(vName),
				Number: new(int32(num)),
			})
		}
	}

	if err := p.expect("}"); err != nil {
		return nil, err
	}

	return ed, nil
}

func (p *protoParser) parseMessage(parentScope string) (*descriptorpb.DescriptorProto, error) {
	p.next() // message
	name := p.next()
	if err := p.expect("{"); err != nil {
		return nil, err
	}

	scope := name
	if parentScope != "" {
		scope = parentScope + "." + name
	}

	md := &descriptorpb.DescriptorProto{Name: new(name)}

	for p.pos < len(p.tokens) && p.peek() != "}" {
		tok := p.peek()
		switch tok {
		case ";":
			p.next()
		case "option", "reserved", "extensions":
			p.skipStatement()
		case "enum":
			ed, err := p.parseEnum()
			if err != nil {
				return nil, err
			}

			md.EnumType = append(md.EnumType, ed)
		case "message":
			nested, err := p.parseMessage(scope)
			if err != nil {
				return nil, err
			}

			md.NestedType = append(md.NestedType, nested)
		case "oneof":
			if err := p.parseOneof(md); err != nil {
				return nil, err
			}
		case "map":
			if err := p.parseMapField(md, scope); err != nil {
				return nil, err
			}
		default:
			fd, err := p.parseField(nil)
			if err != nil {
				return nil, err
			}

			md.Field = append(md.Field, fd)
		}
	}

	if err := p.expect("}"); err != nil {
		return nil, err
	}

	return md, nil
}

func (p *protoParser) parseOneof(md *descriptorpb.DescriptorProto) error {
	p.next() // oneof
	name := p.next()
	if err := p.expect("{"); err != nil {
		return err
	}

	n := len(md.OneofDecl)
	if n > math.MaxInt32 {
		return errors.New("too many oneof declarations")
	}

	idx := int32(n)
	md.OneofDecl = append(md.OneofDecl, &descriptorpb.OneofDescriptorProto{Name: new(name)})

	for p.pos < len(p.tokens) && p.peek() != "}" {
		if p.peek() == ";" {
			p.next()
			continue
		}

		if p.peek() == "option" {
			p.skipStatement()
			continue
		}

		fd, err := p.parseField(&idx)
		if err != nil {
			return err
		}

		md.Field = append(md.Field, fd)
	}

	return p.expect("}")
}

func (p *protoParser) parseMapField(md *descriptorpb.DescriptorProto, scope string) error {
	p.next() // map
	if err := p.expect("<"); err != nil {
		return err
	}

	keyType := p.readQualifiedIdent()
	if err := p.expect(","); err != nil {
		return err
	}

	valType := p.readQualifiedIdent()
	if err := p.expect(">"); err != nil {
		return err
	}

	fieldName := p.next()
	if err := p.expect("="); err != nil {
		return err
	}

	numStr := p.next()
	num, err := strconv.ParseInt(numStr, 10, 32)
	if err != nil {
		return fmt.Errorf("invalid map field number %q: %w", numStr, err)
	}

	p.skipFieldOptions()
	p.consumeSemicolon()

	entryName := toPascalCase(fieldName) + "Entry"
	keyField := makeFieldDescriptor("key", keyType, 1, descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL)
	valField := makeFieldDescriptor("value", valType, 2, descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL)

	entryMsg := &descriptorpb.DescriptorProto{
		Name:    new(entryName),
		Field:   []*descriptorpb.FieldDescriptorProto{keyField, valField},
		Options: &descriptorpb.MessageOptions{MapEntry: new(true)},
	}
	md.NestedType = append(md.NestedType, entryMsg)

	fullEntry := scope + "." + entryName
	if pkg := p.fdp.GetPackage(); pkg != "" {
		fullEntry = "." + pkg + "." + fullEntry
	} else {
		fullEntry = "." + fullEntry
	}

	md.Field = append(md.Field, &descriptorpb.FieldDescriptorProto{
		Name:     new(fieldName),
		Number:   new(int32(num)),
		Label:    descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(),
		Type:     descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
		TypeName: new(fullEntry),
		JsonName: new(toCamelCase(fieldName)),
	})

	return nil
}

func (p *protoParser) parseField(oneofIdx *int32) (*descriptorpb.FieldDescriptorProto, error) {
	label := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL
	proto3Optional := false

	switch p.peek() {
	case "repeated":
		p.next()
		label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED
	case "optional":
		p.next()
		proto3Optional = true
	case "required":
		p.next()
		label = descriptorpb.FieldDescriptorProto_LABEL_REQUIRED
	}

	typeName := p.readQualifiedIdent()
	fieldName := p.next()
	if err := p.expect("="); err != nil {
		return nil, err
	}

	numStr := p.next()
	num, err := strconv.ParseInt(numStr, 10, 32)
	if err != nil {
		return nil, fmt.Errorf("invalid field number %q for %s: %w", numStr, fieldName, err)
	}

	p.skipFieldOptions()
	p.consumeSemicolon()

	fd := makeFieldDescriptor(fieldName, typeName, int32(num), label)
	if oneofIdx != nil {
		fd.OneofIndex = new(*oneofIdx)
	}

	if proto3Optional {
		fd.Proto3Optional = new(true)
	}

	return fd, nil
}

func (p *protoParser) parseService() (*descriptorpb.ServiceDescriptorProto, error) {
	p.next() // service
	name := p.next()
	if err := p.expect("{"); err != nil {
		return nil, err
	}

	sd := &descriptorpb.ServiceDescriptorProto{Name: new(name)}

	for p.pos < len(p.tokens) && p.peek() != "}" {
		switch p.peek() {
		case ";":
			p.next()
		case "option":
			p.skipStatement()
		case "rpc":
			p.next()
			methodName := p.next()
			if err := p.expect("("); err != nil {
				return nil, err
			}

			clientStream := false
			if p.peek() == "stream" {
				p.next()
				clientStream = true
			}

			inType := p.readQualifiedIdent()
			if err := p.expect(")"); err != nil {
				return nil, err
			}

			if err := p.expect("returns"); err != nil {
				return nil, err
			}

			if err := p.expect("("); err != nil {
				return nil, err
			}

			serverStream := false
			if p.peek() == "stream" {
				p.next()
				serverStream = true
			}

			outType := p.readQualifiedIdent()
			if err := p.expect(")"); err != nil {
				return nil, err
			}

			if p.peek() == "{" {
				p.skipBlock()
			}

			p.consumeSemicolon()

			sd.Method = append(sd.Method, &descriptorpb.MethodDescriptorProto{
				Name:            new(methodName),
				InputType:       new(p.qualifyTypeName(inType)),
				OutputType:      new(p.qualifyTypeName(outType)),
				ClientStreaming: new(clientStream),
				ServerStreaming: new(serverStream),
			})
		default:
			return nil, fmt.Errorf("unexpected service token %q", p.peek())
		}
	}

	if err := p.expect("}"); err != nil {
		return nil, err
	}

	return sd, nil
}

func (p *protoParser) qualifyTypeName(raw string) string {
	if strings.HasPrefix(raw, ".") {
		return raw
	}

	if strings.Contains(raw, ".") {
		return "." + raw
	}

	if pkg := p.fdp.GetPackage(); pkg != "" {
		return "." + pkg + "." + raw
	}

	return "." + raw
}

func (p *protoParser) resolveTypeReferences() {
	pkg := p.fdp.GetPackage()
	enums := make(map[string]bool)
	messages := make(map[string]bool)

	var collect func(prefix string, msgs []*descriptorpb.DescriptorProto, ens []*descriptorpb.EnumDescriptorProto)
	collect = func(prefix string, msgs []*descriptorpb.DescriptorProto, ens []*descriptorpb.EnumDescriptorProto) {
		for _, e := range ens {
			full := prefix + "." + e.GetName()
			enums[full] = true
		}

		for _, m := range msgs {
			full := prefix + "." + m.GetName()
			messages[full] = true
			collect(full, m.GetNestedType(), m.GetEnumType())
		}
	}

	rootPrefix := ""
	if pkg != "" {
		rootPrefix = "." + pkg
	}

	collect(rootPrefix, p.fdp.GetMessageType(), p.fdp.GetEnumType())

	resolveName := func(scope, raw string) (string, bool) {
		if strings.HasPrefix(raw, ".") {
			return raw, enums[raw]
		}

		// Search enclosing scopes outward.
		cur := scope
		for {
			candidate := cur + "." + raw
			if messages[candidate] {
				return candidate, false
			}

			if enums[candidate] {
				return candidate, true
			}

			if cur == "" {
				break
			}

			lastDot := strings.LastIndex(cur, ".")
			if lastDot <= 0 {
				cur = ""
			} else {
				cur = cur[:lastDot]
			}
		}

		qualified := p.qualifyTypeName(raw)

		return qualified, enums[qualified]
	}

	var fixMessages func(scope string, msgs []*descriptorpb.DescriptorProto)
	fixMessages = func(scope string, msgs []*descriptorpb.DescriptorProto) {
		for _, m := range msgs {
			mScope := scope + "." + m.GetName()
			for _, f := range m.GetField() {
				if f.GetTypeName() == "" {
					continue
				}

				resolved, isEnum := resolveName(mScope, f.GetTypeName())
				f.TypeName = new(resolved)
				if isEnum {
					f.Type = descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum()
				} else {
					f.Type = descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum()
				}
			}

			fixMessages(mScope, m.GetNestedType())
		}
	}

	fixMessages(rootPrefix, p.fdp.GetMessageType())
}

func makeFieldDescriptor(
	name string,
	typeName string,
	num int32,
	label descriptorpb.FieldDescriptorProto_Label,
) *descriptorpb.FieldDescriptorProto {
	fd := &descriptorpb.FieldDescriptorProto{
		Name:     new(name),
		Number:   new(num),
		Label:    label.Enum(),
		JsonName: new(toCamelCase(name)),
	}

	if scalar, ok := protoScalarType(typeName); ok {
		fd.Type = scalar.Enum()
	} else {
		fd.Type = descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum()
		fd.TypeName = new(typeName)
	}

	return fd
}

func protoScalarType(name string) (descriptorpb.FieldDescriptorProto_Type, bool) {
	switch name {
	case "double":
		return descriptorpb.FieldDescriptorProto_TYPE_DOUBLE, true
	case "float":
		return descriptorpb.FieldDescriptorProto_TYPE_FLOAT, true
	case "int64":
		return descriptorpb.FieldDescriptorProto_TYPE_INT64, true
	case "uint64":
		return descriptorpb.FieldDescriptorProto_TYPE_UINT64, true
	case "int32":
		return descriptorpb.FieldDescriptorProto_TYPE_INT32, true
	case "fixed64":
		return descriptorpb.FieldDescriptorProto_TYPE_FIXED64, true
	case "fixed32":
		return descriptorpb.FieldDescriptorProto_TYPE_FIXED32, true
	case "bool":
		return descriptorpb.FieldDescriptorProto_TYPE_BOOL, true
	case "string":
		return descriptorpb.FieldDescriptorProto_TYPE_STRING, true
	case "bytes":
		return descriptorpb.FieldDescriptorProto_TYPE_BYTES, true
	case "uint32":
		return descriptorpb.FieldDescriptorProto_TYPE_UINT32, true
	case "sfixed32":
		return descriptorpb.FieldDescriptorProto_TYPE_SFIXED32, true
	case "sfixed64":
		return descriptorpb.FieldDescriptorProto_TYPE_SFIXED64, true
	case "sint32":
		return descriptorpb.FieldDescriptorProto_TYPE_SINT32, true
	case "sint64":
		return descriptorpb.FieldDescriptorProto_TYPE_SINT64, true
	default:
		return 0, false
	}
}

func (p *protoParser) readQualifiedIdent() string {
	var b strings.Builder
	if p.peek() == "." {
		b.WriteString(p.next())
	}

	if isIdentToken(p.peek()) {
		b.WriteString(p.next())
	}

	for p.peek() == "." {
		b.WriteString(p.next())
		if isIdentToken(p.peek()) {
			b.WriteString(p.next())
		}
	}

	return b.String()
}

func isIdentToken(tok string) bool {
	if tok == "" {
		return false
	}

	for _, r := range tok {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}

	return true
}

func (p *protoParser) consumeSemicolon() {
	if p.peek() == ";" {
		p.next()
	}
}

func (p *protoParser) skipStatement() {
	for p.pos < len(p.tokens) {
		tok := p.next()
		if tok == ";" {
			return
		}

		if tok == "{" {
			p.pos--
			p.skipBlock()
		}
	}
}

func (p *protoParser) skipBlock() {
	if p.peek() != "{" {
		return
	}

	depth := 0
	for p.pos < len(p.tokens) {
		tok := p.next()
		switch tok {
		case "{":
			depth++
		case "}":
			depth--
			if depth <= 0 {
				return
			}
		}
	}
}

func (p *protoParser) skipFieldOptions() {
	if p.peek() != "[" {
		return
	}

	depth := 0
	for p.pos < len(p.tokens) {
		tok := p.next()
		switch tok {
		case "[":
			depth++
		case "]":
			depth--
			if depth <= 0 {
				return
			}
		}
	}
}

func lexProto(src string) []string {
	var tokens []string

	i := 0
	n := len(src)

	for i < n {
		c := src[i]

		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			i++
			continue
		}

		if c == '/' && i+1 < n && src[i+1] == '/' {
			i += 2
			for i < n && src[i] != '\n' {
				i++
			}

			continue
		}

		if c == '/' && i+1 < n && src[i+1] == '*' {
			i += 2
			for i+1 < n && (src[i] != '*' || src[i+1] != '/') {
				i++
			}

			if i+1 < n {
				i += 2
			}

			continue
		}

		if c == '"' || c == '\'' {
			quote := c
			start := i
			i++

			for i < n && src[i] != quote {
				if src[i] == '\\' && i+1 < n {
					i += 2
					continue
				}

				i++
			}

			if i < n {
				i++
			}

			tokens = append(tokens, src[start:i])

			continue
		}

		if strings.ContainsRune("{};=(),<>[]-.", rune(c)) {
			tokens = append(tokens, src[i:i+1])
			i++
			continue
		}

		start := i
		for i < n {
			ch := src[i]
			if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' ||
				strings.ContainsRune("{};=(),<>[]-.\"'/", rune(ch)) {
				break
			}

			i++
		}

		tokens = append(tokens, src[start:i])
	}

	return tokens
}

func toCamelCase(s string) string {
	parts := strings.Split(s, "_")
	if len(parts) <= 1 {
		return s
	}

	var b strings.Builder
	b.WriteString(parts[0])

	for _, part := range parts[1:] {
		if part == "" {
			continue
		}

		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}

	return b.String()
}

func toPascalCase(s string) string {
	camel := toCamelCase(s)
	if camel == "" {
		return ""
	}

	return strings.ToUpper(camel[:1]) + camel[1:]
}
