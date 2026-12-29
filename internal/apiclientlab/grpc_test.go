package apiclientlab

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/reflection/grpc_reflection_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

const testEchoProto = `
syntax = "proto3";
package demo.v1;

// Status enum for test messages.
enum Mode {
  MODE_UNSPECIFIED = 0;
  MODE_UPPER = 1;
}

message EchoRequest {
  string message = 1;
  int32 count = 2;
  Mode mode = 3;
  repeated string tags = 4;
  map<string, string> labels = 5;
  Nested nested = 6;
  oneof choice {
    string note = 7;
    int32 code = 8;
  }

  message Nested {
    string detail = 1;
  }
}

message EchoReply {
  string message = 1;
  int32 seq = 2;
  string received_auth = 3;
}

service EchoService {
  rpc Echo(EchoRequest) returns (EchoReply);
  rpc StreamEcho(EchoRequest) returns (stream EchoReply);
  rpc SecretMethod(EchoRequest) returns (EchoReply);
}
`

func startTestGRPCServer(t *testing.T, v1AlphaOnly bool) (string, *descriptorpb.FileDescriptorSet) {
	t.Helper()

	fdp, err := ParseProtoSource("demo.proto", testEchoProto)
	if err != nil {
		t.Fatalf("ParseProtoSource failed: %v", err)
	}

	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{fdp}}
	_, files, err := buildServicesFromDescriptorSet(fds)
	if err != nil {
		t.Fatalf("buildServicesFromDescriptorSet failed: %v", err)
	}

	reqDescAny, err := files.FindDescriptorByName("demo.v1.EchoRequest")
	if err != nil {
		t.Fatalf("find EchoRequest: %v", err)
	}

	replyDescAny, err := files.FindDescriptorByName("demo.v1.EchoReply")
	if err != nil {
		t.Fatalf("find EchoReply: %v", err)
	}

	reqDesc := reqDescAny.(protoreflect.MessageDescriptor)
	replyDesc := replyDescAny.(protoreflect.MessageDescriptor)

	srv := grpc.NewServer()

	// Register dynamic demo.v1.EchoService handlers.
	svcDesc := &grpc.ServiceDesc{
		ServiceName: "demo.v1.EchoService",
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{
			{
				MethodName: "Echo",
				Handler: func(_ any, ctx context.Context, dec func(any) error, _ grpc.UnaryServerInterceptor) (any, error) {
					in := dynamicpb.NewMessage(reqDesc)
					if err := dec(in); err != nil {
						return nil, err
					}

					md, _ := metadata.FromIncomingContext(ctx)
					authVals := md.Get("authorization")
					authStr := ""
					if len(authVals) > 0 {
						authStr = authVals[0]
					}

					_ = grpc.SetHeader(ctx, metadata.Pairs("x-resp-header", "hdr-val"))
					_ = grpc.SetTrailer(ctx, metadata.Pairs("x-resp-trailer", "trl-val"))

					msg := in.Get(reqDesc.Fields().ByName("message")).String()
					out := dynamicpb.NewMessage(replyDesc)
					out.Set(replyDesc.Fields().ByName("message"), protoreflect.ValueOfString("echo:"+msg))
					out.Set(replyDesc.Fields().ByName("seq"), protoreflect.ValueOfInt32(1))
					out.Set(replyDesc.Fields().ByName("received_auth"), protoreflect.ValueOfString(authStr))

					return out, nil
				},
			},
			{
				MethodName: "SecretMethod",
				Handler: func(_ any, ctx context.Context, dec func(any) error, _ grpc.UnaryServerInterceptor) (any, error) {
					in := dynamicpb.NewMessage(reqDesc)
					_ = dec(in)
					_ = grpc.SetTrailer(ctx, metadata.Pairs("x-err-reason", "missing-token"))
					return nil, status.Error(codes.Unauthenticated, "token required")
				},
			},
		},
		Streams: []grpc.StreamDesc{
			{
				StreamName:    "StreamEcho",
				ServerStreams: true,
				Handler: func(_ any, stream grpc.ServerStream) error {
					in := dynamicpb.NewMessage(reqDesc)
					if err := stream.RecvMsg(in); err != nil {
						return err
					}

					_ = stream.SetHeader(metadata.Pairs("x-stream-hdr", "ok"))
					stream.SetTrailer(metadata.Pairs("x-stream-trl", "done"))

					msg := in.Get(reqDesc.Fields().ByName("message")).String()
					count := int(in.Get(reqDesc.Fields().ByName("count")).Int())
					if count <= 0 {
						count = 3
					}

					for i := range count {
						out := dynamicpb.NewMessage(replyDesc)
						out.Set(replyDesc.Fields().ByName("message"), protoreflect.ValueOfString(msg))
						out.Set(replyDesc.Fields().ByName("seq"), protoreflect.ValueOfInt32(int32(i+1)))
						if err := stream.SendMsg(out); err != nil {
							return err
						}
					}

					return nil
				},
			},
		},
		Metadata: "demo.proto",
	}

	var impl any = struct{}{}
	srv.RegisterService(svcDesc, &impl)

	refSrv := reflection.NewServerV1(reflection.ServerOptions{
		Services:           srv,
		DescriptorResolver: files,
	})

	if v1AlphaOnly {
		// Register only the v1alpha reflection service path using the wire-compatible v1 handler.
		alphaDesc := grpc_reflection_v1.ServerReflection_ServiceDesc
		alphaDesc.ServiceName = "grpc.reflection.v1alpha.ServerReflection"
		srv.RegisterService(&alphaDesc, refSrv)
	} else {
		grpc_reflection_v1.RegisterServerReflectionServer(srv, refSrv)
	}

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tcp: %v", err)
	}

	go func() {
		_ = srv.Serve(lis)
	}()

	t.Cleanup(func() {
		srv.Stop()
		_ = lis.Close()
	})

	return lis.Addr().String(), fds
}

func TestGRPCDiscoveryReflectionUnaryStreamAndErrors(t *testing.T) {
	t.Parallel()

	target, _ := startTestGRPCServer(t, false)

	// 1. Server Reflection discovery (v1).
	services, files, err := DiscoverGRPCServices(t.Context(), target, true, false, nil, Limits{})
	if err != nil {
		t.Fatalf("DiscoverGRPCServices v1 failed: %v", err)
	}

	if len(services) != 1 || services[0].Name != "demo.v1.EchoService" || len(services[0].Methods) != 3 {
		t.Fatalf("unexpected discovered services: %+v", services)
	}

	// Verify skeleton JSON is valid and contains expected fields.
	var skel map[string]any
	if err := json.Unmarshal([]byte(services[0].Methods[0].RequestSkeleton), &skel); err != nil {
		t.Fatalf("invalid request skeleton JSON: %v\n%s", err, services[0].Methods[0].RequestSkeleton)
	}

	if _, ok := skel["message"]; !ok {
		t.Fatalf("skeleton missing message field: %+v", skel)
	}

	// 2. Unary RPC with metadata, Bearer auth, headers & trailers.
	unaryResp, err := InvokeGRPC(t.Context(), GRPCInvokeRequest{
		Target:    target,
		Service:   "demo.v1.EchoService",
		Method:    "Echo",
		Payload:   `{"message":"hello-grpc","mode":"MODE_UPPER","tags":["a"],"labels":{"k":"v"}}`,
		Metadata:  []KeyValue{{Key: "x-trace", Value: "t-1", Enabled: true}},
		Auth:      AuthConfig{Type: AuthBearer, Token: "grpc-tok"},
		Plaintext: true,
	}, files, Limits{})
	if err != nil {
		t.Fatalf("InvokeGRPC unary failed: %v", err)
	}

	if unaryResp.StatusCode != "OK" || len(unaryResp.Messages) != 1 {
		t.Fatalf("unexpected unary response: %+v", unaryResp)
	}

	if !strings.Contains(unaryResp.Messages[0], `"echo:hello-grpc"`) ||
		!strings.Contains(unaryResp.Messages[0], `"Bearer grpc-tok"`) {
		t.Fatalf("unexpected unary message: %s", unaryResp.Messages[0])
	}

	if len(unaryResp.Headers["x-resp-header"]) != 1 || unaryResp.Headers["x-resp-header"][0] != "hdr-val" {
		t.Fatalf("missing response header: %+v", unaryResp.Headers)
	}

	if len(unaryResp.Trailers["x-resp-trailer"]) != 1 || unaryResp.Trailers["x-resp-trailer"][0] != "trl-val" {
		t.Fatalf("missing response trailer: %+v", unaryResp.Trailers)
	}

	// 3. Server-Streaming RPC (passing files=nil to exercise automatic reflection lookup).
	streamResp, err := InvokeGRPC(t.Context(), GRPCInvokeRequest{
		Target:    target,
		Method:    "/demo.v1.EchoService/StreamEcho",
		Payload:   `{"message":"tick","count":3}`,
		Plaintext: true,
	}, nil, Limits{})
	if err != nil {
		t.Fatalf("InvokeGRPC server-streaming failed: %v", err)
	}

	if streamResp.StatusCode != "OK" || len(streamResp.Messages) != 3 {
		t.Fatalf("unexpected stream response: status=%s count=%d", streamResp.StatusCode, len(streamResp.Messages))
	}

	if len(streamResp.Headers["x-stream-hdr"]) != 1 || len(streamResp.Trailers["x-stream-trl"]) != 1 {
		t.Fatalf("missing stream headers/trailers: hdr=%+v trl=%+v", streamResp.Headers, streamResp.Trailers)
	}

	// 4. Structured gRPC error status.
	errResp, err := InvokeGRPC(t.Context(), GRPCInvokeRequest{
		Target:    target,
		Service:   "demo.v1.EchoService",
		Method:    "SecretMethod",
		Payload:   `{}`,
		Plaintext: true,
	}, files, Limits{})
	if err != nil {
		t.Fatalf("InvokeGRPC SecretMethod unexpected transport err: %v", err)
	}

	if errResp.StatusCode != "Unauthenticated" || errResp.StatusMessage != "token required" {
		t.Fatalf("unexpected error status response: %+v", errResp)
	}

	if len(errResp.Trailers["x-err-reason"]) != 1 || errResp.Trailers["x-err-reason"][0] != "missing-token" {
		t.Fatalf("missing error trailer: %+v", errResp.Trailers)
	}
}

func TestGRPCReflectionV1AlphaFallbackAndDescriptorLoaders(t *testing.T) {
	t.Parallel()

	target, fds := startTestGRPCServer(t, true)

	// Reflection falls back to v1alpha automatically.
	services, _, err := DiscoverGRPCServices(t.Context(), target, true, false, nil, Limits{})
	if err != nil {
		t.Fatalf("DiscoverGRPCServices v1alpha fallback failed: %v", err)
	}

	if len(services) != 1 || services[0].Name != "demo.v1.EchoService" {
		t.Fatalf("unexpected v1alpha discovered services: %+v", services)
	}

	// Load from compiled .pb FileDescriptorSet file.
	pbBytes, err := proto.Marshal(fds)
	if err != nil {
		t.Fatalf("marshal FileDescriptorSet: %v", err)
	}

	pbPath := filepath.Join(t.TempDir(), "echo.pb")
	if err := os.WriteFile(pbPath, pbBytes, 0o600); err != nil {
		t.Fatalf("write .pb file: %v", err)
	}

	pbServices, _, err := LoadGRPCDescriptorSetFile(pbPath)
	if err != nil {
		t.Fatalf("LoadGRPCDescriptorSetFile failed: %v", err)
	}

	if len(pbServices) != 1 || len(pbServices[0].Methods) != 3 {
		t.Fatalf("unexpected .pb services: %+v", pbServices)
	}

	// Load from .proto file on disk.
	protoPath := filepath.Join(t.TempDir(), "echo.proto")
	if err := os.WriteFile(protoPath, []byte(testEchoProto), 0o600); err != nil {
		t.Fatalf("write .proto file: %v", err)
	}

	protoServices, _, err := LoadGRPCProtoFiles([]string{protoPath})
	if err != nil {
		t.Fatalf("LoadGRPCProtoFiles failed: %v", err)
	}

	if len(protoServices) != 1 || protoServices[0].Name != "demo.v1.EchoService" {
		t.Fatalf("unexpected .proto services: %+v", protoServices)
	}

	// Policy check for DisallowInsecureTLS.
	if _, err := InvokeGRPC(t.Context(), GRPCInvokeRequest{
		Target:      target,
		Service:     "demo.v1.EchoService",
		Method:      "Echo",
		TLSInsecure: true,
	}, nil, Limits{DisallowInsecureTLS: true}); !errors.Is(err, ErrInsecureTLSDisallowed) {
		t.Fatalf("expected ErrInsecureTLSDisallowed, got %v", err)
	}
}
