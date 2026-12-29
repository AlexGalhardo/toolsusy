// Package apiclientlab provides a UI-free API client engine for REST, GraphQL,
// JSON-RPC 2.0, gRPC, WebSocket, and Server-Sent Events (SSE), along with cURL,
// Postman Collection v2.1, and OpenAPI 3.x import/export helpers.
package apiclientlab

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"
)

// Default limits applied when a Limits field is left at its zero value.
const (
	// DefaultMaxResponseBytes is the default maximum response payload size (10 MiB).
	DefaultMaxResponseBytes int64 = 10 << 20
	// DefaultTimeout is the default request execution timeout.
	DefaultTimeout = 30 * time.Second
	// DefaultMaxRedirects is the default maximum HTTP redirects to follow.
	DefaultMaxRedirects = 10
	// DefaultRingBufferSize is the default event/message ring buffer capacity for streaming clients.
	DefaultRingBufferSize = 2000
)

// Sentinel errors returned by apiclientlab operations.
var (
	// ErrInvalidRequest indicates a malformed or incomplete API request.
	ErrInvalidRequest = errors.New("invalid request")
	// ErrInvalidURL indicates a missing, malformed, or unsupported URL scheme.
	ErrInvalidURL = errors.New("invalid URL")
	// ErrInvalidJSON indicates a JSON payload failed syntax or structure validation.
	ErrInvalidJSON = errors.New("invalid JSON")
	// ErrInsecureTLSDisallowed indicates TLS verification skipping is forbidden by policy.
	ErrInsecureTLSDisallowed = errors.New("insecure TLS is disallowed by policy")
	// ErrTooManyRedirects indicates the HTTP redirect limit was exceeded.
	ErrTooManyRedirects = errors.New("too many redirects")
	// ErrResponseTooLarge indicates a stream frame or payload exceeded the configured byte cap.
	ErrResponseTooLarge = errors.New("response exceeds size limit")
	// ErrUnsupportedProtocol indicates an unknown or unsupported protocol value.
	ErrUnsupportedProtocol = errors.New("unsupported protocol")
	// ErrClosed indicates an operation was attempted on a closed streaming client.
	ErrClosed = errors.New("client closed")
)

// Protocol identifies the transport or API protocol of a request.
type Protocol string

// Supported API client protocols.
const (
	// ProtocolREST represents standard HTTP/REST requests.
	ProtocolREST Protocol = "rest"
	// ProtocolGraphQL represents GraphQL over HTTP requests.
	ProtocolGraphQL Protocol = "graphql"
	// ProtocolJSONRPC represents JSON-RPC 2.0 over HTTP requests.
	ProtocolJSONRPC Protocol = "jsonrpc"
	// ProtocolGRPC represents dynamic gRPC requests.
	ProtocolGRPC Protocol = "grpc"
	// ProtocolWebSocket represents RFC 6455 WebSocket connections.
	ProtocolWebSocket Protocol = "websocket"
	// ProtocolSSE represents Server-Sent Events streams.
	ProtocolSSE Protocol = "sse"
)

// IsValid reports whether p is one of the supported Protocol values.
func (p Protocol) IsValid() bool {
	switch p {
	case ProtocolREST, ProtocolGraphQL, ProtocolJSONRPC, ProtocolGRPC, ProtocolWebSocket, ProtocolSSE:
		return true
	default:
		return false
	}
}

// KeyValue represents a toggleable key-value pair used for headers, query params,
// form fields, and gRPC metadata.
type KeyValue struct {
	Key     string `json:"key"`
	Value   string `json:"value"`
	Enabled bool   `json:"enabled"`
	Secret  bool   `json:"secret,omitempty"`
}

// AuthType selects the authentication strategy applied to a request.
type AuthType string

// Supported authentication strategies.
const (
	// AuthNone sends no automatic authentication credentials.
	AuthNone AuthType = "none"
	// AuthBearer sends an Authorization: Bearer <token> header.
	AuthBearer AuthType = "bearer"
	// AuthBasic sends HTTP Basic authentication credentials.
	AuthBasic AuthType = "basic"
	// AuthAPIKey sends an API key in a header or query parameter.
	AuthAPIKey AuthType = "apikey"
)

// APIKeyPlacement specifies where an API key credential is attached.
type APIKeyPlacement string

// Supported API key placements.
const (
	// APIKeyInHeader sends the API key as an HTTP header or gRPC metadata key.
	APIKeyInHeader APIKeyPlacement = "header"
	// APIKeyInQuery sends the API key as a URL query parameter.
	APIKeyInQuery APIKeyPlacement = "query"
)

// AuthConfig configures authentication credentials for an API request.
type AuthConfig struct {
	Type        AuthType        `json:"type"`
	Token       string          `json:"token,omitempty"`
	Username    string          `json:"username,omitempty"`
	Password    string          `json:"password,omitempty"`
	APIKeyName  string          `json:"api_key_name,omitempty"`
	APIKeyValue string          `json:"api_key_value,omitempty"`
	APIKeyIn    APIKeyPlacement `json:"api_key_in,omitempty"`
}

// BodyMode selects how an HTTP request body is encoded.
type BodyMode string

// Supported HTTP body encoding modes.
const (
	// BodyNone sends no request body.
	BodyNone BodyMode = "none"
	// BodyJSON sends a JSON string with application/json Content-Type.
	BodyJSON BodyMode = "json"
	// BodyText sends plain text with text/plain Content-Type.
	BodyText BodyMode = "text"
	// BodyForm sends application/x-www-form-urlencoded key-value fields.
	BodyForm BodyMode = "form"
	// BodyMultipart sends multipart/form-data fields and optional file uploads.
	BodyMultipart BodyMode = "multipart"
	// BodyRaw sends raw string content with an optional custom Content-Type.
	BodyRaw BodyMode = "raw"
)

// MultipartField represents a text or file part in a multipart/form-data body.
type MultipartField struct {
	Key         string `json:"key"`
	Value       string `json:"value,omitempty"`
	FilePath    string `json:"file_path,omitempty"`
	FileName    string `json:"file_name,omitempty"`
	FileBytes   []byte `json:"file_bytes,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	IsFile      bool   `json:"is_file,omitempty"`
	Enabled     bool   `json:"enabled"`
}

// BodyConfig configures the body of an HTTP request.
type BodyConfig struct {
	Mode        BodyMode         `json:"mode"`
	Raw         string           `json:"raw,omitempty"`
	ContentType string           `json:"content_type,omitempty"`
	Form        []KeyValue       `json:"form,omitempty"`
	Multipart   []MultipartField `json:"multipart,omitempty"`
}

// GraphQLConfig holds GraphQL-specific request parameters.
type GraphQLConfig struct {
	Query         string `json:"query"`
	OperationName string `json:"operation_name,omitempty"`
	Variables     string `json:"variables,omitempty"`
}

// JSONRPCRequestItem represents one JSON-RPC 2.0 call in a single or batch request.
type JSONRPCRequestItem struct {
	Method       string `json:"method"`
	Params       string `json:"params,omitempty"`
	ID           string `json:"id,omitempty"`
	Notification bool   `json:"notification,omitempty"`
}

// JSONRPCConfig holds JSON-RPC 2.0 request parameters for single or batch execution.
type JSONRPCConfig struct {
	Version      string               `json:"version,omitempty"`
	Method       string               `json:"method,omitempty"`
	Params       string               `json:"params,omitempty"`
	ID           string               `json:"id,omitempty"`
	Notification bool                 `json:"notification,omitempty"`
	Batch        []JSONRPCRequestItem `json:"batch,omitempty"`
}

// GRPCConfig holds gRPC-specific request parameters.
type GRPCConfig struct {
	Service    string     `json:"service"`
	Method     string     `json:"method"`
	Payload    string     `json:"payload,omitempty"`
	Metadata   []KeyValue `json:"metadata,omitempty"`
	Plaintext  bool       `json:"plaintext,omitempty"`
	ProtoFiles []string   `json:"proto_files,omitempty"`
}

// Request describes an API request across supported protocols.
type Request struct {
	Protocol        Protocol       `json:"protocol"`
	Method          string         `json:"method"`
	URL             string         `json:"url"`
	Headers         []KeyValue     `json:"headers,omitempty"`
	QueryParams     []KeyValue     `json:"query_params,omitempty"`
	Auth            AuthConfig     `json:"auth,omitzero"`
	Body            BodyConfig     `json:"body,omitzero"`
	GraphQL         *GraphQLConfig `json:"graphql,omitempty"`
	JSONRPC         *JSONRPCConfig `json:"jsonrpc,omitempty"`
	GRPC            *GRPCConfig    `json:"grpc,omitempty"`
	Subprotocols    []string       `json:"subprotocols,omitempty"`
	FollowRedirects *bool          `json:"follow_redirects,omitempty"`
	UseCookieJar    bool           `json:"use_cookie_jar,omitempty"`
	TLSInsecure     bool           `json:"tls_insecure,omitempty"`
	Timeout         time.Duration  `json:"timeout_ns,omitempty"`
}

// Timing captures HTTP request lifecycle durations in milliseconds.
type Timing struct {
	DNSMS   float64 `json:"dns_ms"`
	TCPMS   float64 `json:"tcp_ms"`
	TLSMS   float64 `json:"tls_ms"`
	TTFBMS  float64 `json:"ttfb_ms"`
	TotalMS float64 `json:"total_ms"`
}

// Response holds the result of an executed HTTP-based API request.
type Response struct {
	StatusCode    int                 `json:"status_code"`
	Status        string              `json:"status"`
	Proto         string              `json:"proto"`
	Headers       map[string][]string `json:"headers"`
	Body          []byte              `json:"body"`
	ContentType   string              `json:"content_type"`
	SizeBytes     int64               `json:"size_bytes"`
	Truncated     bool                `json:"truncated"`
	FinalURL      string              `json:"final_url"`
	RedirectCount int                 `json:"redirect_count"`
	Timing        Timing              `json:"timing"`
}

// Limits configures execution bounds, security policies, and transport hooks.
type Limits struct {
	MaxResponseBytes    int64
	Timeout             time.Duration
	MaxRedirects        int
	DisallowInsecureTLS bool
	DialContext         func(ctx context.Context, network, addr string) (net.Conn, error)
	HTTPClient          *http.Client
	CheckRedirect       func(req *http.Request, via []*http.Request) error
}

// Effective returns a copy of Limits with default values filled in for zero bounds.
func (l Limits) Effective() Limits {
	if l.MaxResponseBytes <= 0 {
		l.MaxResponseBytes = DefaultMaxResponseBytes
	}

	if l.Timeout <= 0 {
		l.Timeout = DefaultTimeout
	}

	if l.MaxRedirects <= 0 {
		l.MaxRedirects = DefaultMaxRedirects
	}

	return l
}

// EnvVar represents a named environment or collection variable.
type EnvVar struct {
	Key     string `json:"key"`
	Value   string `json:"value"`
	Enabled bool   `json:"enabled"`
	Secret  bool   `json:"secret,omitempty"`
}

// Environment represents a named set of variables for request templating.
type Environment struct {
	Name      string   `json:"name"`
	IsActive  bool     `json:"is_active,omitempty"`
	Variables []EnvVar `json:"variables,omitempty"`
}

// CollectionItem represents a saved request inside a collection folder.
type CollectionItem struct {
	ID          string  `json:"id,omitempty"`
	Name        string  `json:"name"`
	FolderPath  string  `json:"folder_path,omitempty"`
	Description string  `json:"description,omitempty"`
	Request     Request `json:"request"`
}

// Collection represents an organized group of API requests and shared variables.
type Collection struct {
	Name        string           `json:"name"`
	Description string           `json:"description,omitempty"`
	Items       []CollectionItem `json:"items,omitempty"`
	Variables   []EnvVar         `json:"variables,omitempty"`
}
