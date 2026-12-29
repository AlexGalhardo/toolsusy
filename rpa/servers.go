package main

import (
	"bufio"
	"context"
	"crypto/sha1" //nolint:gosec // RFC 6455 Sec-WebSocket-Accept mandates SHA-1.
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/reflection/grpc_reflection_v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/AlexGalhardo/toolsusy/internal/apiclientlab"
)

const rpaEchoProto = `
syntax = "proto3";
package demo.v1;

message EchoRequest {
  string message = 1;
}

message EchoReply {
  string message = 1;
  int32 seq = 2;
}

service EchoService {
  rpc Echo(EchoRequest) returns (EchoReply);
}
`

type mockServers struct {
	httpSrv  *httptest.Server
	grpcSrv  *grpc.Server
	grpcAddr string
}

func startMockServers() (*mockServers, error) {
	mux := http.NewServeMux()
	mux.HandleFunc("/rest/", handleMockREST)
	mux.HandleFunc("/ping", handleMockREST)
	mux.HandleFunc("/graphql", handleMockGraphQL)
	mux.HandleFunc("/rpc", handleMockJSONRPC)
	mux.HandleFunc("/ws", handleMockWS)
	mux.HandleFunc("/sse", handleMockSSE)

	httpSrv := httptest.NewServer(mux)

	grpcSrv, grpcAddr, err := startMockGRPC()
	if err != nil {
		httpSrv.Close()
		return nil, err
	}

	return &mockServers{
		httpSrv:  httpSrv,
		grpcSrv:  grpcSrv,
		grpcAddr: grpcAddr,
	}, nil
}

func (m *mockServers) Close() {
	if m.grpcSrv != nil {
		m.grpcSrv.Stop()
	}

	if m.httpSrv != nil {
		m.httpSrv.Close()
	}
}

func (m *mockServers) HTTPURL() string { return m.httpSrv.URL }

func (m *mockServers) WSURL() string {
	return "ws" + strings.TrimPrefix(m.httpSrv.URL, "http") + "/ws"
}

func (m *mockServers) GRPCAddr() string { return m.grpcAddr }

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func handleMockREST(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	w.Header().Set("X-Toolsusy-RPA", "ok")
	writeJSON(w, map[string]any{
		"ok":     true,
		"app":    "toolsusy-rpa",
		"method": r.Method,
		"path":   r.URL.Path,
		"query":  r.URL.RawQuery,
		"auth":   r.Header.Get("Authorization"),
		"body":   string(body),
	})
}

func handleMockGraphQL(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Query         string         `json:"query"`
		OperationName string         `json:"operationName"`
		Variables     map[string]any `json:"variables"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	if strings.Contains(req.Query, "__schema") {
		writeJSON(w, map[string]any{
			"data": map[string]any{
				"__schema": map[string]any{
					"queryType":    map[string]any{"name": "Query"},
					"mutationType": map[string]any{"name": "Mutation"},
					"types": []map[string]any{
						{
							"kind": "OBJECT",
							"name": "Query",
							"fields": []map[string]any{
								{
									"name": "viewer",
									"args": []any{},
									"type": map[string]any{"kind": "SCALAR", "name": "String"},
								},
							},
						},
						{
							"kind": "OBJECT",
							"name": "Mutation",
							"fields": []map[string]any{
								{
									"name": "updateProfile",
									"args": []any{},
									"type": map[string]any{"kind": "SCALAR", "name": "Boolean"},
								},
							},
						},
						{
							"kind": "SCALAR",
							"name": "String",
						},
					},
				},
			},
		})
		return
	}

	writeJSON(w, map[string]any{
		"data": map[string]any{
			"viewer":    "toolsusy-rpa-user",
			"variables": req.Variables,
		},
	})
}

func handleMockJSONRPC(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	trimmed := strings.TrimSpace(string(raw))

	if strings.HasPrefix(trimmed, "[") {
		var batch []map[string]any
		_ = json.Unmarshal([]byte(trimmed), &batch)
		out := make([]map[string]any, 0, len(batch))
		for _, item := range batch {
			out = append(out, map[string]any{
				"jsonrpc": "2.0",
				"id":      item["id"],
				"result":  map[string]any{"method": item["method"], "ok": true},
			})
		}
		writeJSON(w, out)
		return
	}

	var single map[string]any
	_ = json.Unmarshal([]byte(trimmed), &single)
	writeJSON(w, map[string]any{
		"jsonrpc": "2.0",
		"id":      single["id"],
		"result":  map[string]any{"method": single["method"], "ok": true, "rpa": "jsonrpc"},
	})
}

func handleMockSSE(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher, _ := w.(http.Flusher)

	_, _ = fmt.Fprint(w, "id: 1\nevent: status\ndata: rpa-sse-event\n\n")
	if flusher != nil {
		flusher.Flush()
	}

	<-r.Context().Done()
}

func handleMockWS(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		http.Error(w, "missing Sec-WebSocket-Key", http.StatusBadRequest)
		return
	}

	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "hijack unsupported", http.StatusInternalServerError)
		return
	}

	conn, rw, err := hj.Hijack()
	if err != nil {
		return
	}
	defer conn.Close()

	//nolint:gosec // RFC 6455 mandates SHA-1 for Sec-WebSocket-Accept.
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	accept := base64.StdEncoding.EncodeToString(sum[:])

	resp := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"
	if _, err := rw.WriteString(resp); err != nil {
		return
	}

	if err := rw.Flush(); err != nil {
		return
	}

	for {
		opcode, payload, err := readWSFrame(rw.Reader)
		if err != nil {
			return
		}

		switch opcode {
		case 0x1: // text
			_ = writeWSFrame(rw.Writer, 0x1, []byte("echo:"+string(payload)))
			_ = rw.Flush()
		case 0x9: // ping -> pong
			_ = writeWSFrame(rw.Writer, 0xA, payload)
			_ = rw.Flush()
		case 0x8: // close
			_ = writeWSFrame(rw.Writer, 0x8, payload)
			_ = rw.Flush()
			return
		}
	}
}

func readWSFrame(r *bufio.Reader) (byte, []byte, error) {
	hdr := make([]byte, 2)
	if _, err := io.ReadFull(r, hdr); err != nil {
		return 0, nil, err
	}

	opcode := hdr[0] & 0x0F
	masked := hdr[1]&0x80 != 0
	length := uint64(hdr[1] & 0x7F)

	switch length {
	case 126:
		ext := make([]byte, 2)
		if _, err := io.ReadFull(r, ext); err != nil {
			return 0, nil, err
		}

		length = uint64(binary.BigEndian.Uint16(ext))
	case 127:
		ext := make([]byte, 8)
		if _, err := io.ReadFull(r, ext); err != nil {
			return 0, nil, err
		}

		length = binary.BigEndian.Uint64(ext)
	}

	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(r, mask[:]); err != nil {
			return 0, nil, err
		}
	}

	payload := make([]byte, length)
	if _, err := io.ReadFull(r, payload); err != nil {
		return 0, nil, err
	}

	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}

	return opcode, payload, nil
}

func writeWSFrame(w *bufio.Writer, opcode byte, payload []byte) error {
	if err := w.WriteByte(0x80 | opcode); err != nil {
		return err
	}

	n := len(payload)
	switch {
	case n < 126:
		if err := w.WriteByte(byte(n)); err != nil {
			return err
		}
	case n <= 65535:
		if err := w.WriteByte(126); err != nil {
			return err
		}

		var ext [2]byte
		binary.BigEndian.PutUint16(ext[:], uint16(n))
		if _, err := w.Write(ext[:]); err != nil {
			return err
		}
	default:
		if err := w.WriteByte(127); err != nil {
			return err
		}

		var ext [8]byte
		binary.BigEndian.PutUint64(ext[:], uint64(n))
		if _, err := w.Write(ext[:]); err != nil {
			return err
		}
	}

	_, err := w.Write(payload)

	return err
}

func startMockGRPC() (*grpc.Server, string, error) {
	fdp, err := apiclientlab.ParseProtoSource("demo.proto", rpaEchoProto)
	if err != nil {
		return nil, "", fmt.Errorf("parse mock proto: %w", err)
	}

	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{fdp}}
	files, err := protodesc.NewFiles(fds)
	if err != nil {
		return nil, "", fmt.Errorf("build mock descriptors: %w", err)
	}

	reqDescAny, err := files.FindDescriptorByName("demo.v1.EchoRequest")
	if err != nil {
		return nil, "", err
	}

	replyDescAny, err := files.FindDescriptorByName("demo.v1.EchoReply")
	if err != nil {
		return nil, "", err
	}

	reqDesc, ok := reqDescAny.(protoreflect.MessageDescriptor)
	if !ok {
		return nil, "", errors.New("unexpected descriptor type for EchoRequest")
	}

	replyDesc, ok := replyDescAny.(protoreflect.MessageDescriptor)
	if !ok {
		return nil, "", errors.New("unexpected descriptor type for EchoReply")
	}

	srv := grpc.NewServer()
	svcDesc := &grpc.ServiceDesc{
		ServiceName: "demo.v1.EchoService",
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{
			{
				MethodName: "Echo",
				Handler: func(
					_ any,
					ctx context.Context,
					dec func(any) error,
					_ grpc.UnaryServerInterceptor,
				) (any, error) {
					in := dynamicpb.NewMessage(reqDesc)
					if err := dec(in); err != nil {
						return nil, err
					}

					_ = grpc.SetHeader(ctx, metadata.Pairs("x-rpa-grpc-header", "yes"))
					_ = grpc.SetTrailer(ctx, metadata.Pairs("x-rpa-grpc-trailer", "done"))

					msg := in.Get(reqDesc.Fields().ByName("message")).String()
					out := dynamicpb.NewMessage(replyDesc)
					out.Set(replyDesc.Fields().ByName("message"), protoreflect.ValueOfString("echo:"+msg))
					out.Set(replyDesc.Fields().ByName("seq"), protoreflect.ValueOfInt32(1))

					return out, nil
				},
			},
		},
	}

	srv.RegisterService(svcDesc, new(any))

	reflSrv := reflection.NewServerV1(reflection.ServerOptions{
		Services:           srv,
		DescriptorResolver: files,
		ExtensionResolver:  protoregistry.GlobalTypes,
	})
	grpc_reflection_v1.RegisterServerReflectionServer(srv, reflSrv)

	lis, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, "", err
	}

	// Ensure proto package is linked cleanly for dynamicpb.
	_ = proto.Marshal

	go func() {
		_ = srv.Serve(lis)
	}()

	return srv, lis.Addr().String(), nil
}
