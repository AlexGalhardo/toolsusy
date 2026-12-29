package desktopui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/reflect/protoregistry"

	"github.com/AlexGalhardo/toolsusy/internal/apiclientlab"
	"github.com/AlexGalhardo/toolsusy/internal/devtools/dataconvert"
)

const (
	apiClientStateFile = "apiclient_state.json"
	maxAPIHistoryItems = 50
	maxStreamLogItems  = 500
)

// Protocol tab indices in the API Client workbench.
const (
	apiProtoREST    = 0
	apiProtoGraphQL = 1
	apiProtoJSONRPC = 2
	apiProtoGRPC    = 3
	apiProtoStream  = 4
)

var apiHTTPMethods = []string{
	http.MethodGet,
	http.MethodPost,
	http.MethodPut,
	http.MethodPatch,
	http.MethodDelete,
	http.MethodHead,
	http.MethodOptions,
}

// apiHistoryEntry records a local API Client request run for quick re-loading.
type apiHistoryEntry struct {
	ID         string                `json:"id"`
	Name       string                `json:"name"`
	Protocol   apiclientlab.Protocol `json:"protocol"`
	Method     string                `json:"method"`
	URL        string                `json:"url"`
	StatusCode int                   `json:"status_code"`
	StatusText string                `json:"status_text"`
	ElapsedMS  float64               `json:"elapsed_ms"`
	SizeBytes  int64                 `json:"size_bytes"`
	Success    bool                  `json:"success"`
	At         time.Time             `json:"at"`
	Request    apiclientlab.Request  `json:"request"`
}

// apiStreamEntry represents one message or event in the live WS/SSE/gRPC stream log.
type apiStreamEntry struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`      // "ws", "sse", "grpc", "system"
	Direction string    `json:"direction"` // "in", "out", "sys"
	Event     string    `json:"event"`
	Payload   string    `json:"payload"`
	At        time.Time `json:"at"`
}

// apiResponseView holds the formatted, UI-ready response state.
type apiResponseView struct {
	Ready          bool
	Protocol       apiclientlab.Protocol
	StatusCode     int
	StatusText     string
	Proto          string
	ElapsedMS      float64
	SizeBytes      int64
	Truncated      bool
	ContentType    string
	RawBody        string
	PrettyBody     string
	Headers        map[string][]string
	Trailers       map[string][]string
	Timing         apiclientlab.Timing
	UnresolvedVars []string
	Success        bool
}

type apiClientUserStore struct {
	Collections  []apiclientlab.Collection  `json:"collections,omitempty"`
	Environments []apiclientlab.Environment `json:"environments,omitempty"`
	ActiveEnvIdx int                        `json:"active_env_idx,omitempty"`
	History      []apiHistoryEntry          `json:"history,omitempty"`
}

type apiClientStoreFile struct {
	Users map[string]apiClientUserStore `json:"users,omitempty"`
}

// apiClientState owns the Plan 017 native MyGo API Client workbench signals,
// off-thread cancellable tasks, live WS/SSE client handles, and descriptor cache.
type apiClientState struct {
	apiMu        sync.Mutex
	reqCancel    context.CancelFunc
	metaCancel   context.CancelFunc
	streamCancel context.CancelFunc
	wsClient     *apiclientlab.WSClient
	grpcFiles    *protoregistry.Files
	apiLimits    apiclientlab.Limits

	// Protocol & Layout
	APIProtocol      *ui.Signal[int]
	APILeftCollapsed *ui.Signal[bool]
	APILeftTab       *ui.Signal[int]

	// Collections, History, Environments & Import
	APICollections   *ui.Signal[[]apiclientlab.Collection]
	APIActiveColIdx  *ui.Signal[int]
	APIHistory       *ui.Signal[[]apiHistoryEntry]
	APIEnvironments  *ui.Signal[[]apiclientlab.Environment]
	APIActiveEnvIdx  *ui.Signal[int]
	APIShowEnvEditor *ui.Signal[bool]
	APIEnvNewName    *ui.Signal[string]
	APIEnvVarKey     *ui.Signal[string]
	APIEnvVarVal     *ui.Signal[string]
	APIEnvVarSecret  *ui.Signal[bool]
	APIShowImport    *ui.Signal[bool]
	APIImportMode    *ui.Signal[int]
	APIImportDraft   *ui.Signal[string]
	APIImportError   *ui.Signal[string]
	APISaveName      *ui.Signal[string]

	// Request Composer (shared + REST)
	APIMethod      *ui.Signal[string]
	APIURL         *ui.Signal[string]
	APIComposerTab *ui.Signal[int]
	APIParams      *ui.Signal[[]apiclientlab.KeyValue]
	APIParamKey    *ui.Signal[string]
	APIParamVal    *ui.Signal[string]
	APIHeaders     *ui.Signal[[]apiclientlab.KeyValue]
	APIHeaderKey   *ui.Signal[string]
	APIHeaderVal   *ui.Signal[string]
	APIHeaderSec   *ui.Signal[bool]
	APIAuthType    *ui.Signal[int]
	APIAuthToken   *ui.Signal[string]
	APIAuthUser    *ui.Signal[string]
	APIAuthPass    *ui.Signal[string]
	APIAuthKeyName *ui.Signal[string]
	APIAuthKeyVal  *ui.Signal[string]
	APIAuthKeyIn   *ui.Signal[int]
	APIBodyMode    *ui.Signal[int]
	APIBodyRaw     *ui.Signal[string]
	APIBodyForm    *ui.Signal[[]apiclientlab.KeyValue]
	APIFormKey     *ui.Signal[string]
	APIFormVal     *ui.Signal[string]

	// GraphQL
	APIGQLTab        *ui.Signal[int]
	APIGQLQuery      *ui.Signal[string]
	APIGQLOperation  *ui.Signal[string]
	APIGQLVariables  *ui.Signal[string]
	APIGQLSchema     *ui.Signal[*apiclientlab.GraphQLSchema]
	APIGQLSchemaBusy *ui.Signal[bool]
	APIGQLSchemaErr  *ui.Signal[string]

	// JSON-RPC
	APIRPCMode         *ui.Signal[int]
	APIRPCMethod       *ui.Signal[string]
	APIRPCParams       *ui.Signal[string]
	APIRPCID           *ui.Signal[string]
	APIRPCNotification *ui.Signal[bool]
	APIRPCBatch        *ui.Signal[string]

	// gRPC
	APIGRPCTarget       *ui.Signal[string]
	APIGRPCPlaintext    *ui.Signal[bool]
	APIGRPCTLSInsecure  *ui.Signal[bool]
	APIGRPCService      *ui.Signal[string]
	APIGRPCMethod       *ui.Signal[string]
	APIGRPCPayload      *ui.Signal[string]
	APIGRPCMetadata     *ui.Signal[[]apiclientlab.KeyValue]
	APIGRPCMetaKey      *ui.Signal[string]
	APIGRPCMetaVal      *ui.Signal[string]
	APIGRPCServices     *ui.Signal[[]apiclientlab.GRPCServiceInfo]
	APIGRPCDiscoverBusy *ui.Signal[bool]
	APIGRPCDiscoverErr  *ui.Signal[string]
	APIGRPCTab          *ui.Signal[int]

	// WebSocket / SSE Streaming
	APIStreamKind      *ui.Signal[int]
	APIStreamConnected *ui.Signal[bool]
	APIStreamBusy      *ui.Signal[bool]
	APIStreamStatus    *ui.Signal[string]
	APIStreamDraft     *ui.Signal[string]
	APIStreamPaused    *ui.Signal[bool]
	APIStreamFilter    *ui.Signal[string]
	APIStreamLog       *ui.Signal[[]apiStreamEntry]

	// Execution & Response Inspector
	APIBusy    *ui.Signal[bool]
	APINotice  *ui.Signal[string]
	APIError   *ui.Signal[string]
	APIRespTab *ui.Signal[int]
	APIResp    *ui.Signal[apiResponseView]
}

func newAPIClientState() *apiClientState {
	return &apiClientState{
		APIProtocol:      ui.NewSignal(apiProtoREST),
		APILeftCollapsed: ui.NewSignal(false),
		APILeftTab:       ui.NewSignal(0),

		APICollections:   ui.NewSignalFunc([]apiclientlab.Collection(nil), nil),
		APIActiveColIdx:  ui.NewSignal(0),
		APIHistory:       ui.NewSignalFunc([]apiHistoryEntry(nil), nil),
		APIEnvironments:  ui.NewSignalFunc([]apiclientlab.Environment(nil), nil),
		APIActiveEnvIdx:  ui.NewSignal(0),
		APIShowEnvEditor: ui.NewSignal(false),
		APIEnvNewName:    ui.NewSignal(""),
		APIEnvVarKey:     ui.NewSignal(""),
		APIEnvVarVal:     ui.NewSignal(""),
		APIEnvVarSecret:  ui.NewSignal(false),
		APIShowImport:    ui.NewSignal(false),
		APIImportMode:    ui.NewSignal(0),
		APIImportDraft:   ui.NewSignal(""),
		APIImportError:   ui.NewSignal(""),
		APISaveName:      ui.NewSignal(""),

		APIMethod:      ui.NewSignal(http.MethodGet),
		APIURL:         ui.NewSignal(""),
		APIComposerTab: ui.NewSignal(0),
		APIParams:      ui.NewSignalFunc([]apiclientlab.KeyValue(nil), nil),
		APIParamKey:    ui.NewSignal(""),
		APIParamVal:    ui.NewSignal(""),
		APIHeaders:     ui.NewSignalFunc([]apiclientlab.KeyValue(nil), nil),
		APIHeaderKey:   ui.NewSignal(""),
		APIHeaderVal:   ui.NewSignal(""),
		APIHeaderSec:   ui.NewSignal(false),
		APIAuthType:    ui.NewSignal(0),
		APIAuthToken:   ui.NewSignal(""),
		APIAuthUser:    ui.NewSignal(""),
		APIAuthPass:    ui.NewSignal(""),
		APIAuthKeyName: ui.NewSignal("X-API-Key"),
		APIAuthKeyVal:  ui.NewSignal(""),
		APIAuthKeyIn:   ui.NewSignal(0),
		APIBodyMode:    ui.NewSignal(0),
		APIBodyRaw:     ui.NewSignal(""),
		APIBodyForm:    ui.NewSignalFunc([]apiclientlab.KeyValue(nil), nil),
		APIFormKey:     ui.NewSignal(""),
		APIFormVal:     ui.NewSignal(""),

		APIGQLTab:        ui.NewSignal(0),
		APIGQLQuery:      ui.NewSignal("query {\n  __typename\n}"),
		APIGQLOperation:  ui.NewSignal(""),
		APIGQLVariables:  ui.NewSignal("{}"),
		APIGQLSchema:     ui.NewSignalFunc[*apiclientlab.GraphQLSchema](nil, nil),
		APIGQLSchemaBusy: ui.NewSignal(false),
		APIGQLSchemaErr:  ui.NewSignal(""),

		APIRPCMode:         ui.NewSignal(0),
		APIRPCMethod:       ui.NewSignal("initialize"),
		APIRPCParams:       ui.NewSignal("{}"),
		APIRPCID:           ui.NewSignal("1"),
		APIRPCNotification: ui.NewSignal(false),
		APIRPCBatch:        ui.NewSignal("[\n  {\"method\": \"ping\", \"params\": \"{}\", \"id\": \"1\"}\n]"),

		APIGRPCTarget:       ui.NewSignal("127.0.0.1:50051"),
		APIGRPCPlaintext:    ui.NewSignal(true),
		APIGRPCTLSInsecure:  ui.NewSignal(false),
		APIGRPCService:      ui.NewSignal(""),
		APIGRPCMethod:       ui.NewSignal(""),
		APIGRPCPayload:      ui.NewSignal("{}"),
		APIGRPCMetadata:     ui.NewSignalFunc([]apiclientlab.KeyValue(nil), nil),
		APIGRPCMetaKey:      ui.NewSignal(""),
		APIGRPCMetaVal:      ui.NewSignal(""),
		APIGRPCServices:     ui.NewSignalFunc([]apiclientlab.GRPCServiceInfo(nil), nil),
		APIGRPCDiscoverBusy: ui.NewSignal(false),
		APIGRPCDiscoverErr:  ui.NewSignal(""),
		APIGRPCTab:          ui.NewSignal(0),

		APIStreamKind:      ui.NewSignal(0),
		APIStreamConnected: ui.NewSignal(false),
		APIStreamBusy:      ui.NewSignal(false),
		APIStreamStatus:    ui.NewSignal(""),
		APIStreamDraft:     ui.NewSignal(""),
		APIStreamPaused:    ui.NewSignal(false),
		APIStreamFilter:    ui.NewSignal(""),
		APIStreamLog:       ui.NewSignalFunc([]apiStreamEntry(nil), nil),

		APIBusy:    ui.NewSignal(false),
		APINotice:  ui.NewSignal(""),
		APIError:   ui.NewSignal(""),
		APIRespTab: ui.NewSignal(0),
		APIResp:    ui.NewSignalFunc(apiResponseView{}, nil),
	}
}

func defaultAPICollections() []apiclientlab.Collection {
	return []apiclientlab.Collection{
		{
			Name:        "Starter",
			Description: "Built-in starter requests and MCP presets",
			Items:       apiclientlab.MCPPresets("http://localhost:8080/mcp"),
		},
	}
}

func defaultAPIEnvironments() []apiclientlab.Environment {
	return []apiclientlab.Environment{
		{
			Name: "Local",
			Variables: []apiclientlab.EnvVar{
				{Key: "base_url", Value: "http://127.0.0.1:8080", Enabled: true},
			},
		},
		{Name: "Staging"},
		{Name: "Prod"},
	}
}

func (s *apiClientState) cancelActive() {
	if s == nil {
		return
	}
	s.apiMu.Lock()
	reqCancel := s.reqCancel
	s.reqCancel = nil
	metaCancel := s.metaCancel
	s.metaCancel = nil
	streamCancel := s.streamCancel
	s.streamCancel = nil
	ws := s.wsClient
	s.wsClient = nil
	s.apiMu.Unlock()

	if reqCancel != nil {
		reqCancel()
	}
	if metaCancel != nil {
		metaCancel()
	}
	if streamCancel != nil {
		streamCancel()
	}
	if ws != nil {
		go func() {
			_ = ws.Close(apiclientlab.WSCloseNormalClosure, "session ended")
		}()
	}
}

func (s *apiClientState) reset() {
	if s == nil {
		return
	}
	s.cancelActive()
	s.apiMu.Lock()
	s.grpcFiles = nil
	s.apiMu.Unlock()

	s.APIProtocol.Set(apiProtoREST)
	s.APILeftCollapsed.Set(false)
	s.APILeftTab.Set(0)
	s.APICollections.Set(defaultAPICollections())
	s.APIActiveColIdx.Set(0)
	s.APIHistory.Set(nil)
	s.APIEnvironments.Set(defaultAPIEnvironments())
	s.APIActiveEnvIdx.Set(0)
	s.APIShowEnvEditor.Set(false)
	s.APIEnvNewName.Set("")
	s.APIEnvVarKey.Set("")
	s.APIEnvVarVal.Set("")
	s.APIEnvVarSecret.Set(false)
	s.APIShowImport.Set(false)
	s.APIImportMode.Set(0)
	s.APIImportDraft.Set("")
	s.APIImportError.Set("")
	s.APISaveName.Set("")

	s.APIMethod.Set(http.MethodGet)
	s.APIURL.Set("")
	s.APIComposerTab.Set(0)
	s.APIParams.Set(nil)
	s.APIParamKey.Set("")
	s.APIParamVal.Set("")
	s.APIHeaders.Set(nil)
	s.APIHeaderKey.Set("")
	s.APIHeaderVal.Set("")
	s.APIHeaderSec.Set(false)
	s.APIAuthType.Set(0)
	s.APIAuthToken.Set("")
	s.APIAuthUser.Set("")
	s.APIAuthPass.Set("")
	s.APIAuthKeyName.Set("X-API-Key")
	s.APIAuthKeyVal.Set("")
	s.APIAuthKeyIn.Set(0)
	s.APIBodyMode.Set(0)
	s.APIBodyRaw.Set("")
	s.APIBodyForm.Set(nil)
	s.APIFormKey.Set("")
	s.APIFormVal.Set("")

	s.APIGQLTab.Set(0)
	s.APIGQLQuery.Set("query {\n  __typename\n}")
	s.APIGQLOperation.Set("")
	s.APIGQLVariables.Set("{}")
	s.APIGQLSchema.Set(nil)
	s.APIGQLSchemaBusy.Set(false)
	s.APIGQLSchemaErr.Set("")

	s.APIRPCMode.Set(0)
	s.APIRPCMethod.Set("initialize")
	s.APIRPCParams.Set("{}")
	s.APIRPCID.Set("1")
	s.APIRPCNotification.Set(false)
	s.APIRPCBatch.Set("[\n  {\"method\": \"ping\", \"params\": \"{}\", \"id\": \"1\"}\n]")

	s.APIGRPCTarget.Set("127.0.0.1:50051")
	s.APIGRPCPlaintext.Set(true)
	s.APIGRPCTLSInsecure.Set(false)
	s.APIGRPCService.Set("")
	s.APIGRPCMethod.Set("")
	s.APIGRPCPayload.Set("{}")
	s.APIGRPCMetadata.Set(nil)
	s.APIGRPCMetaKey.Set("")
	s.APIGRPCMetaVal.Set("")
	s.APIGRPCServices.Set(nil)
	s.APIGRPCDiscoverBusy.Set(false)
	s.APIGRPCDiscoverErr.Set("")
	s.APIGRPCTab.Set(0)

	s.APIStreamKind.Set(0)
	s.APIStreamConnected.Set(false)
	s.APIStreamBusy.Set(false)
	s.APIStreamStatus.Set("")
	s.APIStreamDraft.Set("")
	s.APIStreamPaused.Set(false)
	s.APIStreamFilter.Set("")
	s.APIStreamLog.Set(nil)

	s.APIBusy.Set(false)
	s.APINotice.Set("")
	s.APIError.Set("")
	s.APIRespTab.Set(0)
	s.APIResp.Set(apiResponseView{})
}

// loadAPIClientStore loads the signed-in account's saved API collections,
// environments, and history from DataDir/apiclient_state.json.
func (a *App) loadAPIClientStore() {
	uid := a.backend.signedInID()
	if uid == "" || a.backend.DataDir() == "" {
		return
	}

	raw, err := os.ReadFile(filepath.Join(a.backend.DataDir(), apiClientStateFile))
	if err != nil {
		return
	}

	var sf apiClientStoreFile
	if err := json.Unmarshal(raw, &sf); err != nil {
		return
	}

	us, ok := sf.Users[uid]
	if !ok {
		return
	}

	if len(us.Collections) > 0 {
		a.APICollections.Set(us.Collections)
	}
	if len(us.Environments) > 0 {
		a.APIEnvironments.Set(us.Environments)
	}
	if us.ActiveEnvIdx >= 0 && us.ActiveEnvIdx <= len(us.Environments) {
		a.APIActiveEnvIdx.Set(us.ActiveEnvIdx)
	}
	if len(us.History) > 0 {
		a.APIHistory.Set(us.History)
	}
}

func (a *App) saveAPIClientStore() {
	uid := a.backend.signedInID()
	dir := a.backend.DataDir()
	if uid == "" || dir == "" {
		return
	}

	target := filepath.Join(dir, apiClientStateFile)
	sf := apiClientStoreFile{Users: map[string]apiClientUserStore{}}
	if raw, err := os.ReadFile(target); err == nil {
		var existing apiClientStoreFile
		if json.Unmarshal(raw, &existing) == nil && existing.Users != nil {
			sf.Users = existing.Users
		}
	}

	sf.Users[uid] = apiClientUserStore{
		Collections:  a.APICollections.Peek(),
		Environments: a.APIEnvironments.Peek(),
		ActiveEnvIdx: a.APIActiveEnvIdx.Peek(),
		History:      a.APIHistory.Peek(),
	}

	encoded, err := json.MarshalIndent(sf, "", "  ")
	if err != nil {
		return
	}

	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, encoded, 0o600); err != nil {
		return
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
	}
}

// activeEnvVars returns the enabled variables of the active environment (index
// 0 means "No Env").
func (a *App) activeEnvVarsPeek() []apiclientlab.EnvVar {
	idx := a.APIActiveEnvIdx.Peek()
	envs := a.APIEnvironments.Peek()
	if idx <= 0 || idx > len(envs) {
		return nil
	}
	return slices.Clone(envs[idx-1].Variables)
}

func (a *App) currentAuthConfigPeek() apiclientlab.AuthConfig {
	switch a.APIAuthType.Peek() {
	case 1:
		return apiclientlab.AuthConfig{
			Type:  apiclientlab.AuthBearer,
			Token: a.APIAuthToken.Peek(),
		}
	case 2:
		return apiclientlab.AuthConfig{
			Type:     apiclientlab.AuthBasic,
			Username: a.APIAuthUser.Peek(),
			Password: a.APIAuthPass.Peek(),
		}
	case 3:
		placement := apiclientlab.APIKeyInHeader
		if a.APIAuthKeyIn.Peek() == 1 {
			placement = apiclientlab.APIKeyInQuery
		}
		return apiclientlab.AuthConfig{
			Type:        apiclientlab.AuthAPIKey,
			APIKeyName:  strings.TrimSpace(a.APIAuthKeyName.Peek()),
			APIKeyValue: a.APIAuthKeyVal.Peek(),
			APIKeyIn:    placement,
		}
	default:
		return apiclientlab.AuthConfig{Type: apiclientlab.AuthNone}
	}
}

func (a *App) currentBodyConfigPeek() apiclientlab.BodyConfig {
	switch a.APIBodyMode.Peek() {
	case 1:
		return apiclientlab.BodyConfig{
			Mode:        apiclientlab.BodyJSON,
			Raw:         a.APIBodyRaw.Peek(),
			ContentType: "application/json",
		}
	case 2:
		return apiclientlab.BodyConfig{
			Mode:        apiclientlab.BodyText,
			Raw:         a.APIBodyRaw.Peek(),
			ContentType: "text/plain",
		}
	case 3:
		return apiclientlab.BodyConfig{
			Mode: apiclientlab.BodyForm,
			Form: slices.Clone(a.APIBodyForm.Peek()),
		}
	case 4:
		return apiclientlab.BodyConfig{
			Mode: apiclientlab.BodyRaw,
			Raw:  a.APIBodyRaw.Peek(),
		}
	default:
		return apiclientlab.BodyConfig{Mode: apiclientlab.BodyNone}
	}
}

func (a *App) buildCurrentAPIRequestPeek() (apiclientlab.Request, error) {
	req := apiclientlab.Request{
		Method:      a.APIMethod.Peek(),
		URL:         strings.TrimSpace(a.APIURL.Peek()),
		Headers:     slices.Clone(a.APIHeaders.Peek()),
		QueryParams: slices.Clone(a.APIParams.Peek()),
		Auth:        a.currentAuthConfigPeek(),
		Body:        a.currentBodyConfigPeek(),
	}

	switch a.APIProtocol.Peek() {
	case apiProtoREST:
		req.Protocol = apiclientlab.ProtocolREST
	case apiProtoGraphQL:
		req.Protocol = apiclientlab.ProtocolGraphQL
		req.Method = http.MethodPost
		req.GraphQL = &apiclientlab.GraphQLConfig{
			Query:         a.APIGQLQuery.Peek(),
			OperationName: strings.TrimSpace(a.APIGQLOperation.Peek()),
			Variables:     strings.TrimSpace(a.APIGQLVariables.Peek()),
		}
	case apiProtoJSONRPC:
		req.Protocol = apiclientlab.ProtocolJSONRPC
		req.Method = http.MethodPost
		cfg := &apiclientlab.JSONRPCConfig{
			Version: apiclientlab.JSONRPCVersion,
		}
		if a.APIRPCMode.Peek() == 1 {
			var batch []apiclientlab.JSONRPCRequestItem
			if err := json.Unmarshal([]byte(a.APIRPCBatch.Peek()), &batch); err != nil {
				return apiclientlab.Request{}, fmt.Errorf("JSON-RPC batch must be a JSON array: %w", err)
			}
			cfg.Batch = batch
		} else {
			cfg.Method = strings.TrimSpace(a.APIRPCMethod.Peek())
			cfg.Params = strings.TrimSpace(a.APIRPCParams.Peek())
			cfg.ID = strings.TrimSpace(a.APIRPCID.Peek())
			cfg.Notification = a.APIRPCNotification.Peek()
		}
		req.JSONRPC = cfg
	case apiProtoGRPC:
		req.Protocol = apiclientlab.ProtocolGRPC
		req.URL = strings.TrimSpace(a.APIGRPCTarget.Peek())
		req.TLSInsecure = a.APIGRPCTLSInsecure.Peek()
		req.GRPC = &apiclientlab.GRPCConfig{
			Service:   strings.TrimSpace(a.APIGRPCService.Peek()),
			Method:    strings.TrimSpace(a.APIGRPCMethod.Peek()),
			Payload:   a.APIGRPCPayload.Peek(),
			Metadata:  slices.Clone(a.APIGRPCMetadata.Peek()),
			Plaintext: a.APIGRPCPlaintext.Peek(),
		}
	case apiProtoStream:
		if a.APIStreamKind.Peek() == 1 {
			req.Protocol = apiclientlab.ProtocolSSE
		} else {
			req.Protocol = apiclientlab.ProtocolWebSocket
		}
	}

	return req, nil
}

// LoadAPIRequest populates the Request Composer signals from a saved or
// imported apiclientlab.Request.
func (a *App) LoadAPIRequest(req apiclientlab.Request) {
	a.APIError.Set("")
	a.APINotice.Set("")

	switch req.Protocol {
	case apiclientlab.ProtocolGraphQL:
		a.APIProtocol.Set(apiProtoGraphQL)
		a.APIURL.Set(req.URL)
		if req.GraphQL != nil {
			a.APIGQLQuery.Set(req.GraphQL.Query)
			a.APIGQLOperation.Set(req.GraphQL.OperationName)
			a.APIGQLVariables.Set(req.GraphQL.Variables)
		}
	case apiclientlab.ProtocolJSONRPC:
		a.APIProtocol.Set(apiProtoJSONRPC)
		a.APIURL.Set(req.URL)
		if req.JSONRPC != nil {
			if len(req.JSONRPC.Batch) > 0 {
				a.APIRPCMode.Set(1)
				if b, err := json.MarshalIndent(req.JSONRPC.Batch, "", "  "); err == nil {
					a.APIRPCBatch.Set(string(b))
				}
			} else {
				a.APIRPCMode.Set(0)
				a.APIRPCMethod.Set(req.JSONRPC.Method)
				a.APIRPCParams.Set(req.JSONRPC.Params)
				a.APIRPCID.Set(req.JSONRPC.ID)
				a.APIRPCNotification.Set(req.JSONRPC.Notification)
			}
		}
	case apiclientlab.ProtocolGRPC:
		a.APIProtocol.Set(apiProtoGRPC)
		a.APIGRPCTarget.Set(req.URL)
		a.APIGRPCTLSInsecure.Set(req.TLSInsecure)
		if req.GRPC != nil {
			a.APIGRPCService.Set(req.GRPC.Service)
			a.APIGRPCMethod.Set(req.GRPC.Method)
			a.APIGRPCPayload.Set(req.GRPC.Payload)
			a.APIGRPCMetadata.Set(slices.Clone(req.GRPC.Metadata))
			a.APIGRPCPlaintext.Set(req.GRPC.Plaintext)
		}
	case apiclientlab.ProtocolWebSocket:
		a.APIProtocol.Set(apiProtoStream)
		a.APIStreamKind.Set(0)
		a.APIURL.Set(req.URL)
	case apiclientlab.ProtocolSSE:
		a.APIProtocol.Set(apiProtoStream)
		a.APIStreamKind.Set(1)
		a.APIURL.Set(req.URL)
	default:
		a.APIProtocol.Set(apiProtoREST)
		method := strings.ToUpper(strings.TrimSpace(req.Method))
		if method == "" {
			method = http.MethodGet
		}
		a.APIMethod.Set(method)
		a.APIURL.Set(req.URL)
	}

	a.APIHeaders.Set(slices.Clone(req.Headers))
	a.APIParams.Set(slices.Clone(req.QueryParams))

	switch req.Auth.Type {
	case apiclientlab.AuthBearer:
		a.APIAuthType.Set(1)
		a.APIAuthToken.Set(req.Auth.Token)
	case apiclientlab.AuthBasic:
		a.APIAuthType.Set(2)
		a.APIAuthUser.Set(req.Auth.Username)
		a.APIAuthPass.Set(req.Auth.Password)
	case apiclientlab.AuthAPIKey:
		a.APIAuthType.Set(3)
		a.APIAuthKeyName.Set(req.Auth.APIKeyName)
		a.APIAuthKeyVal.Set(req.Auth.APIKeyValue)
		if req.Auth.APIKeyIn == apiclientlab.APIKeyInQuery {
			a.APIAuthKeyIn.Set(1)
		} else {
			a.APIAuthKeyIn.Set(0)
		}
	default:
		a.APIAuthType.Set(0)
		a.APIAuthToken.Set("")
		a.APIAuthUser.Set("")
		a.APIAuthPass.Set("")
		a.APIAuthKeyVal.Set("")
	}

	switch req.Body.Mode {
	case apiclientlab.BodyJSON:
		a.APIBodyMode.Set(1)
		a.APIBodyRaw.Set(req.Body.Raw)
	case apiclientlab.BodyText:
		a.APIBodyMode.Set(2)
		a.APIBodyRaw.Set(req.Body.Raw)
	case apiclientlab.BodyForm:
		a.APIBodyMode.Set(3)
		a.APIBodyForm.Set(slices.Clone(req.Body.Form))
	case apiclientlab.BodyRaw:
		a.APIBodyMode.Set(4)
		a.APIBodyRaw.Set(req.Body.Raw)
	default:
		a.APIBodyMode.Set(0)
		a.APIBodyRaw.Set("")
	}
}

// SendAPIRequest resolves active environment variables and executes the current
// REST, GraphQL, JSON-RPC, or gRPC request off the UI thread.
func (a *App) SendAPIRequest() {
	if a.APIBusy.Peek() {
		return
	}

	if a.APIProtocol.Peek() == apiProtoStream {
		if a.APIStreamConnected.Peek() {
			a.DisconnectAPIStream()
		} else {
			a.ConnectAPIStream()
		}
		return
	}

	rawReq, err := a.buildCurrentAPIRequestPeek()
	if err != nil {
		a.APIError.Set(err.Error())
		return
	}

	envVars := a.activeEnvVarsPeek()
	resolvedReq, unresolved := apiclientlab.ResolveRequest(rawReq, envVars)

	a.CancelAPIRequest()
	ctx, cancel := context.WithCancel(context.Background())

	a.apiMu.Lock()
	a.reqCancel = cancel
	limits := a.apiLimits
	grpcFiles := a.grpcFiles
	a.apiMu.Unlock()

	a.APIBusy.Set(true)
	a.APIError.Set("")
	a.APINotice.Set("")

	post := a.sessionPost()
	a.run(func() {
		defer cancel()

		var (
			view    apiResponseView
			execErr error
		)

		if resolvedReq.Protocol == apiclientlab.ProtocolGRPC {
			view, execErr = executeGRPCForUI(ctx, resolvedReq, grpcFiles, limits)
		} else {
			view, execErr = executeHTTPForUI(ctx, resolvedReq, limits)
		}
		view.UnresolvedVars = unresolved

		cancelled := errors.Is(ctx.Err(), context.Canceled)

		post(func() {
			a.apiMu.Lock()
			a.reqCancel = nil
			a.apiMu.Unlock()
			a.APIBusy.Set(false)

			if cancelled {
				a.APINotice.Set(a.t("api.cancelled"))
				return
			}

			if execErr != nil {
				a.APIError.Set(execErr.Error())
				a.recordAPIHistory(rawReq, resolvedReq, apiResponseView{
					Ready:      true,
					Protocol:   resolvedReq.Protocol,
					StatusText: "Error",
					Success:    false,
				}, execErr.Error())
				return
			}

			a.APIResp.Set(view)
			if resolvedReq.Protocol == apiclientlab.ProtocolGRPC && view.RawBody != "" {
				a.appendAPIStreamLog(apiStreamEntry{
					ID:        fmt.Sprintf("grpc-%d", time.Now().UnixNano()),
					Kind:      "grpc",
					Direction: "in",
					Event:     resolvedReq.GRPC.Service + "/" + resolvedReq.GRPC.Method,
					Payload:   view.RawBody,
					At:        time.Now(),
				})
			}

			a.recordAPIHistory(rawReq, resolvedReq, view, "")
		})
	})
}

func executeHTTPForUI(
	ctx context.Context,
	req apiclientlab.Request,
	limits apiclientlab.Limits,
) (apiResponseView, error) {
	resp, err := apiclientlab.Execute(ctx, req, limits)
	if err != nil {
		return apiResponseView{}, err
	}

	rawBody := string(resp.Body)
	pretty := formatAPIBodyOffThread(rawBody, resp.ContentType)

	return apiResponseView{
		Ready:       true,
		Protocol:    req.Protocol,
		StatusCode:  resp.StatusCode,
		StatusText:  resp.Status,
		Proto:       resp.Proto,
		ElapsedMS:   resp.Timing.TotalMS,
		SizeBytes:   resp.SizeBytes,
		Truncated:   resp.Truncated,
		ContentType: resp.ContentType,
		RawBody:     rawBody,
		PrettyBody:  pretty,
		Headers:     resp.Headers,
		Timing:      resp.Timing,
		Success:     resp.StatusCode >= 200 && resp.StatusCode < 400,
	}, nil
}

func executeGRPCForUI(
	ctx context.Context,
	req apiclientlab.Request,
	files *protoregistry.Files,
	limits apiclientlab.Limits,
) (apiResponseView, error) {
	if req.GRPC == nil {
		return apiResponseView{}, errors.New("missing gRPC configuration")
	}

	invokeReq := apiclientlab.GRPCInvokeRequest{
		Target:      req.URL,
		Service:     req.GRPC.Service,
		Method:      req.GRPC.Method,
		Payload:     req.GRPC.Payload,
		Metadata:    req.GRPC.Metadata,
		Auth:        req.Auth,
		Plaintext:   req.GRPC.Plaintext,
		TLSInsecure: req.TLSInsecure,
		Timeout:     req.Timeout,
	}

	resp, err := apiclientlab.InvokeGRPC(ctx, invokeReq, files, limits)
	if err != nil {
		return apiResponseView{}, err
	}

	joined := strings.Join(resp.Messages, "\n---\n")
	pretty := joined
	if len(resp.Messages) == 1 {
		pretty = formatAPIBodyOffThread(resp.Messages[0], "application/json")
	}
	statusText := resp.StatusCode
	if resp.StatusMessage != "" {
		statusText += ": " + resp.StatusMessage
	}

	return apiResponseView{
		Ready:       true,
		Protocol:    apiclientlab.ProtocolGRPC,
		StatusCode:  resp.StatusCodeNum,
		StatusText:  statusText,
		Proto:       "gRPC",
		ElapsedMS:   resp.ElapsedMS,
		SizeBytes:   int64(len(joined)),
		ContentType: "application/json",
		RawBody:     joined,
		PrettyBody:  pretty,
		Headers:     resp.Headers,
		Trailers:    resp.Trailers,
		Timing:      apiclientlab.Timing{TotalMS: resp.ElapsedMS},
		Success:     resp.StatusCodeNum == 0,
	}, nil
}

func formatAPIBodyOffThread(raw, contentType string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}

	ct := strings.ToLower(contentType)
	opts := dataOptions{Indent: Indent2Spaces}

	if strings.Contains(ct, "json") || strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		res := dataconvert.TransformWithOptions(trimmed, DataJSON, DataJSON, opts)
		if res.Valid && res.Output != "" {
			return res.Output
		}
	}

	if strings.Contains(ct, "xml") || strings.HasPrefix(trimmed, "<") {
		res := dataconvert.TransformWithOptions(trimmed, DataXML, DataXML, opts)
		if res.Valid && res.Output != "" {
			return res.Output
		}
	}

	return raw
}

// CancelAPIRequest cancels any in-flight REST/GraphQL/JSON-RPC/gRPC request.
func (a *App) CancelAPIRequest() {
	a.apiMu.Lock()
	cancel := a.reqCancel
	a.reqCancel = nil
	a.apiMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *App) recordAPIHistory(
	rawReq, resolvedReq apiclientlab.Request,
	view apiResponseView,
	errMsg string,
) {
	now := time.Now()
	method := strings.ToUpper(strings.TrimSpace(resolvedReq.Method))
	if resolvedReq.Protocol == apiclientlab.ProtocolGRPC && resolvedReq.GRPC != nil {
		method = "gRPC"
	} else if method == "" {
		method = http.MethodGet
	}

	name := method + " " + resolvedReq.URL
	if resolvedReq.Protocol == apiclientlab.ProtocolGRPC && resolvedReq.GRPC != nil {
		name = "gRPC " + resolvedReq.GRPC.Service + "/" + resolvedReq.GRPC.Method
	}

	entry := apiHistoryEntry{
		ID:         fmt.Sprintf("api-%d", now.UnixNano()),
		Name:       name,
		Protocol:   resolvedReq.Protocol,
		Method:     method,
		URL:        resolvedReq.URL,
		StatusCode: view.StatusCode,
		StatusText: view.StatusText,
		ElapsedMS:  view.ElapsedMS,
		SizeBytes:  view.SizeBytes,
		Success:    view.Success && errMsg == "",
		At:         now,
		Request:    apiclientlab.RedactRequest(rawReq),
	}

	hist := append([]apiHistoryEntry{entry}, a.APIHistory.Peek()...)
	if len(hist) > maxAPIHistoryItems {
		hist = hist[:maxAPIHistoryItems]
	}
	a.APIHistory.Set(hist)
	a.saveAPIClientStore()

	// Also persist to Toolsusy's unified History ledger (Plan 020).
	dst := view.StatusText
	if view.StatusCode > 0 && resolvedReq.Protocol != apiclientlab.ProtocolGRPC {
		dst = strconv.Itoa(view.StatusCode)
	}
	detail := fmt.Sprintf("%.0f ms · %s", view.ElapsedMS, FormatBytes(view.SizeBytes))
	if errMsg != "" {
		detail = errMsg
		dst = "ERR"
	}

	sourceURL := ""
	if IsSafeHTTPURL(resolvedReq.URL) {
		sourceURL = resolvedReq.URL
	}

	if runs, err := a.backend.RecordRun(RecentRun{
		ID:         entry.ID,
		Name:       name,
		Tool:       a.t("api.title"),
		ToolName:   "api-client",
		RouteSrc:   method,
		RouteDst:   dst,
		Detail:     detail,
		Success:    entry.Success,
		At:         now,
		SourceURL:  sourceURL,
		DurationMS: int64(view.ElapsedMS),
		BytesOut:   view.SizeBytes,
	}); err == nil {
		a.RecentRuns.Set(runs)
	}
}

// IntrospectGraphQL fetches the GraphQL __schema off the UI thread.
func (a *App) IntrospectGraphQL() {
	if a.APIGQLSchemaBusy.Peek() {
		return
	}

	rawReq, err := a.buildCurrentAPIRequestPeek()
	if err != nil {
		a.APIGQLSchemaErr.Set(err.Error())
		return
	}
	resolved, _ := apiclientlab.ResolveRequest(rawReq, a.activeEnvVarsPeek())

	a.cancelAPIMeta()
	ctx, cancel := context.WithCancel(context.Background())
	a.apiMu.Lock()
	a.metaCancel = cancel
	limits := a.apiLimits
	a.apiMu.Unlock()

	a.APIGQLSchemaBusy.Set(true)
	a.APIGQLSchemaErr.Set("")

	post := a.sessionPost()
	a.run(func() {
		defer cancel()
		schema, introErr := apiclientlab.Introspect(ctx, resolved.URL, resolved.Headers, resolved.Auth, limits)
		cancelled := errors.Is(ctx.Err(), context.Canceled)

		post(func() {
			a.apiMu.Lock()
			a.metaCancel = nil
			a.apiMu.Unlock()
			a.APIGQLSchemaBusy.Set(false)

			if cancelled {
				return
			}
			if introErr != nil {
				a.APIGQLSchemaErr.Set(introErr.Error())
				return
			}
			a.APIGQLSchema.Set(schema)
			a.APIGQLTab.Set(2) // switch to Schema tab
		})
	})
}

// DiscoverGRPCServices queries a gRPC server via Server Reflection off-thread.
func (a *App) DiscoverGRPCServices() {
	if a.APIGRPCDiscoverBusy.Peek() {
		return
	}

	rawReq, err := a.buildCurrentAPIRequestPeek()
	if err != nil {
		a.APIGRPCDiscoverErr.Set(err.Error())
		return
	}
	resolved, _ := apiclientlab.ResolveRequest(rawReq, a.activeEnvVarsPeek())

	a.cancelAPIMeta()
	ctx, cancel := context.WithCancel(context.Background())
	a.apiMu.Lock()
	a.metaCancel = cancel
	limits := a.apiLimits
	a.apiMu.Unlock()

	a.APIGRPCDiscoverBusy.Set(true)
	a.APIGRPCDiscoverErr.Set("")

	post := a.sessionPost()
	a.run(func() {
		defer cancel()
		services, reg, discErr := apiclientlab.DiscoverGRPCServices(
			ctx,
			resolved.URL,
			resolved.GRPC.Plaintext,
			resolved.TLSInsecure,
			resolved.GRPC.Metadata,
			limits,
		)
		cancelled := errors.Is(ctx.Err(), context.Canceled)

		post(func() {
			a.apiMu.Lock()
			a.metaCancel = nil
			if discErr == nil && !cancelled {
				a.grpcFiles = reg
			}
			a.apiMu.Unlock()
			a.APIGRPCDiscoverBusy.Set(false)

			if cancelled {
				return
			}
			if discErr != nil {
				a.APIGRPCDiscoverErr.Set(discErr.Error())
				return
			}
			a.applyDiscoveredGRPCServices(services)
		})
	})
}

// LoadGRPCProtoFilesAsync opens a file picker for .proto / .pb files and parses
// descriptors off the UI thread.
func (a *App) LoadGRPCProtoFilesAsync() {
	post := a.sessionPost()
	a.run(func() {
		paths, err := a.host.PickFiles(a.t("api.grpc_load_proto"), []string{"proto", "pb"}, true)
		if err != nil || len(paths) == 0 {
			return
		}

		var (
			services []apiclientlab.GRPCServiceInfo
			reg      *protoregistry.Files
			loadErr  error
		)
		if len(paths) == 1 && strings.EqualFold(filepath.Ext(paths[0]), ".pb") {
			services, reg, loadErr = apiclientlab.LoadGRPCDescriptorSetFile(paths[0])
		} else {
			services, reg, loadErr = apiclientlab.LoadGRPCProtoFiles(paths)
		}

		post(func() {
			if loadErr != nil {
				a.APIGRPCDiscoverErr.Set(loadErr.Error())
				return
			}
			a.apiMu.Lock()
			a.grpcFiles = reg
			a.apiMu.Unlock()
			a.APIGRPCDiscoverErr.Set("")
			a.applyDiscoveredGRPCServices(services)
		})
	})
}

func (a *App) applyDiscoveredGRPCServices(services []apiclientlab.GRPCServiceInfo) {
	a.APIGRPCServices.Set(services)
	if len(services) > 0 && a.APIGRPCService.Peek() == "" {
		a.APIGRPCService.Set(services[0].Name)
		if len(services[0].Methods) > 0 {
			m := services[0].Methods[0]
			a.APIGRPCMethod.Set(m.Name)
			if m.RequestSkeleton != "" {
				a.APIGRPCPayload.Set(m.RequestSkeleton)
			}
		}
	}
}

// SelectGRPCMethod sets the active gRPC service, method, and skeleton payload.
func (a *App) SelectGRPCMethod(serviceName string, method apiclientlab.GRPCMethodInfo) {
	a.APIGRPCService.Set(serviceName)
	a.APIGRPCMethod.Set(method.Name)
	if method.RequestSkeleton != "" {
		a.APIGRPCPayload.Set(method.RequestSkeleton)
	}
	a.APIGRPCTab.Set(0)
}

func (a *App) cancelAPIMeta() {
	a.apiMu.Lock()
	cancel := a.metaCancel
	a.metaCancel = nil
	a.apiMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// ConnectAPIStream connects a live WebSocket or SSE stream off the UI thread.
func (a *App) ConnectAPIStream() {
	if a.APIStreamBusy.Peek() || a.APIStreamConnected.Peek() {
		return
	}

	rawReq, err := a.buildCurrentAPIRequestPeek()
	if err != nil {
		a.APIError.Set(err.Error())
		return
	}
	resolved, _ := apiclientlab.ResolveRequest(rawReq, a.activeEnvVarsPeek())

	a.DisconnectAPIStream()
	ctx, cancel := context.WithCancel(context.Background())

	a.apiMu.Lock()
	a.streamCancel = cancel
	limits := a.apiLimits
	a.apiMu.Unlock()

	a.APIStreamBusy.Set(true)
	a.APIError.Set("")
	a.APIStreamStatus.Set(a.t("api.stream_connecting"))

	isSSE := a.APIStreamKind.Peek() == 1
	post := a.sessionPost()

	a.run(func() {
		if isSSE {
			a.runSSEStream(ctx, cancel, resolved, limits, post)
			return
		}
		a.runWSStream(ctx, cancel, resolved, limits, post)
	})
}

func (a *App) runSSEStream(
	ctx context.Context,
	cancel context.CancelFunc,
	req apiclientlab.Request,
	limits apiclientlab.Limits,
	post func(func()),
) {
	defer cancel()

	client := apiclientlab.NewSSEClient(apiclientlab.SSEOptions{
		Limits: limits,
		OnEvent: func(ev apiclientlab.SSEEvent) {
			post(func() {
				if a.APIStreamPaused.Peek() {
					return
				}
				a.appendAPIStreamLog(apiStreamEntry{
					ID:        fmt.Sprintf("sse-%d", time.Now().UnixNano()),
					Kind:      "sse",
					Direction: "in",
					Event:     ev.Event,
					Payload:   ev.Data,
					At:        ev.ReceivedAt,
				})
			})
		},
	})

	post(func() {
		a.APIStreamBusy.Set(false)
		a.APIStreamConnected.Set(true)
		a.APIStreamStatus.Set(a.t("api.stream_connected"))
	})

	err := client.Connect(ctx, req)
	cancelled := errors.Is(ctx.Err(), context.Canceled)

	post(func() {
		a.apiMu.Lock()
		a.streamCancel = nil
		a.apiMu.Unlock()
		a.APIStreamBusy.Set(false)
		a.APIStreamConnected.Set(false)
		if err != nil && !cancelled {
			a.APIError.Set(err.Error())
			a.APIStreamStatus.Set(a.t("api.stream_disconnected"))
		} else {
			a.APIStreamStatus.Set(a.t("api.stream_disconnected"))
		}
	})
}

func (a *App) runWSStream(
	ctx context.Context,
	cancel context.CancelFunc,
	req apiclientlab.Request,
	limits apiclientlab.Limits,
	post func(func()),
) {
	defer cancel()

	ws, err := apiclientlab.DialWS(ctx, req, apiclientlab.WSOptions{
		Limits: limits,
		OnMessage: func(msg apiclientlab.WSMessage) {
			post(func() {
				if a.APIStreamPaused.Peek() {
					return
				}
				payload := msg.Text
				if payload == "" && len(msg.Data) > 0 {
					payload = fmt.Sprintf("<%d bytes binary>", len(msg.Data))
				}
				a.appendAPIStreamLog(apiStreamEntry{
					ID:        fmt.Sprintf("ws-%d", time.Now().UnixNano()),
					Kind:      "ws",
					Direction: string(msg.Direction),
					Event:     string(msg.Type),
					Payload:   payload,
					At:        msg.Timestamp,
				})
			})
		},
	})
	if err != nil {
		cancelled := errors.Is(ctx.Err(), context.Canceled)
		post(func() {
			a.apiMu.Lock()
			a.streamCancel = nil
			a.apiMu.Unlock()
			a.APIStreamBusy.Set(false)
			a.APIStreamConnected.Set(false)
			a.APIStreamStatus.Set(a.t("api.stream_disconnected"))
			if !cancelled {
				a.APIError.Set(err.Error())
			}
		})
		return
	}

	a.apiMu.Lock()
	a.wsClient = ws
	a.apiMu.Unlock()

	post(func() {
		a.APIStreamBusy.Set(false)
		a.APIStreamConnected.Set(true)
		a.APIStreamStatus.Set(a.t("api.stream_connected"))
	})

	select {
	case <-ws.Done():
	case <-ctx.Done():
		_ = ws.Close(apiclientlab.WSCloseNormalClosure, "disconnected")
	}

	_, _, closeErr := ws.CloseInfo()
	cancelled := errors.Is(ctx.Err(), context.Canceled)

	post(func() {
		a.apiMu.Lock()
		if a.wsClient == ws {
			a.wsClient = nil
		}
		a.streamCancel = nil
		a.apiMu.Unlock()
		a.APIStreamConnected.Set(false)
		a.APIStreamStatus.Set(a.t("api.stream_disconnected"))
		if closeErr != nil && !cancelled {
			a.APIError.Set(closeErr.Error())
		}
	})
}

// DisconnectAPIStream closes any active WebSocket or SSE stream.
func (a *App) DisconnectAPIStream() {
	a.apiMu.Lock()
	cancel := a.streamCancel
	a.streamCancel = nil
	ws := a.wsClient
	a.wsClient = nil
	a.apiMu.Unlock()

	if cancel != nil {
		cancel()
	}
	if ws != nil {
		a.run(func() {
			_ = ws.Close(apiclientlab.WSCloseNormalClosure, "client disconnect")
		})
	}
	a.APIStreamConnected.Set(false)
	a.APIStreamBusy.Set(false)
}

// SendWSMessage sends a text message over the active WebSocket connection.
func (a *App) SendWSMessage() {
	msg := a.APIStreamDraft.Peek()
	if msg == "" {
		return
	}

	a.apiMu.Lock()
	ws := a.wsClient
	a.apiMu.Unlock()
	if ws == nil {
		return
	}

	a.APIStreamDraft.Set("")
	post := a.sessionPost()
	a.run(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := ws.SendText(ctx, msg); err != nil {
			post(func() { a.APIError.Set(err.Error()) })
		}
	})
}

// SendWSPing sends a WebSocket ping control frame.
func (a *App) SendWSPing() {
	a.apiMu.Lock()
	ws := a.wsClient
	a.apiMu.Unlock()
	if ws == nil {
		return
	}

	post := a.sessionPost()
	a.run(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := ws.Ping(ctx, []byte("ping")); err != nil {
			post(func() { a.APIError.Set(err.Error()) })
		}
	})
}

func (a *App) appendAPIStreamLog(entry apiStreamEntry) {
	cur := slices.Clone(a.APIStreamLog.Peek())
	cur = append(cur, entry)
	if len(cur) > maxStreamLogItems {
		cur = cur[len(cur)-maxStreamLogItems:]
	}
	a.APIStreamLog.Set(cur)
}

// CopyAPIAsCURL formats the current request as a secret-masked cURL command and
// copies it to the clipboard.
func (a *App) CopyAPIAsCURL() {
	rawReq, err := a.buildCurrentAPIRequestPeek()
	if err != nil {
		a.APIError.Set(err.Error())
		return
	}
	resolved, _ := apiclientlab.ResolveRequest(rawReq, a.activeEnvVarsPeek())
	cmd, err := apiclientlab.FormatCURL(resolved, apiclientlab.CURLFormatOptions{
		Shell:       apiclientlab.CURLShellPOSIX,
		MaskSecrets: true,
		Multiline:   true,
	})
	if err != nil {
		a.APIError.Set(err.Error())
		return
	}
	if c := a.currentUIContext(); c != nil {
		c.WriteClipboard(cmd)
	}
	a.APIError.Set("")
	a.APINotice.Set(a.t("api.curl_copied"))
}

// CopyAPIResponseBody copies the full response body (untruncated) to clipboard.
func (a *App) CopyAPIResponseBody() {
	resp := a.APIResp.Peek()
	if !resp.Ready {
		return
	}
	text := resp.RawBody
	if a.APIRespTab.Peek() == 0 && resp.PrettyBody != "" {
		text = resp.PrettyBody
	}
	if c := a.currentUIContext(); c != nil {
		c.WriteClipboard(text)
	}
	a.APINotice.Set(a.t("api.response_copied"))
}

// SaveAPIResponseBodyAsync saves the full response body to disk off-thread.
func (a *App) SaveAPIResponseBodyAsync() {
	resp := a.APIResp.Peek()
	if !resp.Ready || resp.RawBody == "" {
		return
	}
	ext := "txt"
	ct := strings.ToLower(resp.ContentType)
	switch {
	case strings.Contains(ct, "json"):
		ext = "json"
	case strings.Contains(ct, "xml"):
		ext = "xml"
	case strings.Contains(ct, "html"):
		ext = "html"
	}
	a.saveText(resp.RawBody, "response."+ext, func(said string, failed bool) {
		if failed {
			a.APIError.Set(said)
			return
		}
		a.APINotice.Set(said)
	})
}

// SaveCurrentAPIRequestToCollection saves the active request into the selected
// collection and persists to disk.
func (a *App) SaveCurrentAPIRequestToCollection() {
	rawReq, err := a.buildCurrentAPIRequestPeek()
	if err != nil {
		a.APIError.Set(err.Error())
		return
	}

	name := strings.TrimSpace(a.APISaveName.Peek())
	if name == "" {
		name = strings.ToUpper(rawReq.Method) + " " + rawReq.URL
		if rawReq.Protocol == apiclientlab.ProtocolGRPC && rawReq.GRPC != nil {
			name = "gRPC " + rawReq.GRPC.Service + "/" + rawReq.GRPC.Method
		}
	}

	cols := slices.Clone(a.APICollections.Peek())
	if len(cols) == 0 {
		cols = defaultAPICollections()
	}
	idx := a.APIActiveColIdx.Peek()
	if idx < 0 || idx >= len(cols) {
		idx = 0
	}

	col := cols[idx]
	col.Items = append(slices.Clone(col.Items), apiclientlab.CollectionItem{
		ID:      fmt.Sprintf("req-%d", time.Now().UnixNano()),
		Name:    name,
		Request: rawReq,
	})
	cols[idx] = col

	a.APICollections.Set(cols)
	a.APISaveName.Set("")
	a.saveAPIClientStore()
	a.APINotice.Set(a.t("api.saved_to_collection", name))
}

// DeleteCollectionItem removes an item from collection colIdx.
func (a *App) DeleteCollectionItem(colIdx, itemIdx int) {
	cols := slices.Clone(a.APICollections.Peek())
	if colIdx < 0 || colIdx >= len(cols) {
		return
	}
	col := cols[colIdx]
	if itemIdx < 0 || itemIdx >= len(col.Items) {
		return
	}
	col.Items = slices.Delete(slices.Clone(col.Items), itemIdx, itemIdx+1)
	cols[colIdx] = col
	a.APICollections.Set(cols)
	a.saveAPIClientStore()
}

// AddAPIEnvVar appends a variable to the currently active environment.
func (a *App) AddAPIEnvVar() {
	key := strings.TrimSpace(a.APIEnvVarKey.Peek())
	if key == "" {
		return
	}
	val := a.APIEnvVarVal.Peek()
	secret := a.APIEnvVarSecret.Peek()

	envs := slices.Clone(a.APIEnvironments.Peek())
	idx := a.APIActiveEnvIdx.Peek()
	if idx <= 0 || idx > len(envs) {
		if len(envs) == 0 {
			envs = defaultAPIEnvironments()
		}
		idx = 1
		a.APIActiveEnvIdx.Set(idx)
	}

	env := envs[idx-1]
	vars := slices.Clone(env.Variables)
	updated := false
	for i := range vars {
		if vars[i].Key != key {
			continue
		}
		vars[i].Value = val
		vars[i].Secret = secret
		vars[i].Enabled = true
		updated = true
		break
	}
	if !updated {
		vars = append(vars, apiclientlab.EnvVar{
			Key:     key,
			Value:   val,
			Enabled: true,
			Secret:  secret,
		})
	}
	env.Variables = vars
	envs[idx-1] = env

	a.APIEnvironments.Set(envs)
	a.APIEnvVarKey.Set("")
	a.APIEnvVarVal.Set("")
	a.APIEnvVarSecret.Set(false)
	a.saveAPIClientStore()
}

// ToggleAPIEnvVar enables or disables variable varIdx in the active environment.
func (a *App) ToggleAPIEnvVar(varIdx int) {
	envs := slices.Clone(a.APIEnvironments.Peek())
	idx := a.APIActiveEnvIdx.Peek()
	if idx <= 0 || idx > len(envs) {
		return
	}
	env := envs[idx-1]
	if varIdx < 0 || varIdx >= len(env.Variables) {
		return
	}
	vars := slices.Clone(env.Variables)
	vars[varIdx].Enabled = !vars[varIdx].Enabled
	env.Variables = vars
	envs[idx-1] = env
	a.APIEnvironments.Set(envs)
	a.saveAPIClientStore()
}

// RemoveAPIEnvVar removes variable varIdx from the active environment.
func (a *App) RemoveAPIEnvVar(varIdx int) {
	envs := slices.Clone(a.APIEnvironments.Peek())
	idx := a.APIActiveEnvIdx.Peek()
	if idx <= 0 || idx > len(envs) {
		return
	}
	env := envs[idx-1]
	if varIdx < 0 || varIdx >= len(env.Variables) {
		return
	}
	env.Variables = slices.Delete(slices.Clone(env.Variables), varIdx, varIdx+1)
	envs[idx-1] = env
	a.APIEnvironments.Set(envs)
	a.saveAPIClientStore()
}

// CreateAPIEnvironment adds a new named environment and selects it.
func (a *App) CreateAPIEnvironment() {
	name := strings.TrimSpace(a.APIEnvNewName.Peek())
	if name == "" {
		return
	}
	envs := append(slices.Clone(a.APIEnvironments.Peek()), apiclientlab.Environment{Name: name})
	a.APIEnvironments.Set(envs)
	a.APIActiveEnvIdx.Set(len(envs))
	a.APIEnvNewName.Set("")
	a.saveAPIClientStore()
}

// ImportAPIDraft parses a cURL command, Postman Collection v2.1 JSON, or OpenAPI
// 3.x spec off the UI thread and loads or appends the result.
func (a *App) ImportAPIDraft() {
	raw := strings.TrimSpace(a.APIImportDraft.Peek())
	if raw == "" {
		a.APIImportError.Set(a.t("api.import_empty"))
		return
	}
	mode := a.APIImportMode.Peek()
	a.APIImportError.Set("")

	post := a.sessionPost()
	a.run(func() {
		switch mode {
		case 0: // cURL
			req, err := apiclientlab.ParseCURL(raw)
			post(func() {
				if err != nil {
					a.APIImportError.Set(err.Error())
					return
				}
				a.LoadAPIRequest(req)
				a.APIImportDraft.Set("")
				a.APIShowImport.Set(false)
				a.APINotice.Set(a.t("api.import_curl_done"))
			})
		case 1: // Postman
			col, err := apiclientlab.ImportPostmanCollection([]byte(raw))
			post(func() {
				if err != nil {
					a.APIImportError.Set(err.Error())
					return
				}
				a.appendImportedCollection(*col)
			})
		default: // OpenAPI
			col, err := apiclientlab.ImportOpenAPI([]byte(raw))
			post(func() {
				if err != nil {
					a.APIImportError.Set(err.Error())
					return
				}
				a.appendImportedCollection(*col)
			})
		}
	})
}

func (a *App) appendImportedCollection(col apiclientlab.Collection) {
	cols := append(slices.Clone(a.APICollections.Peek()), col)
	a.APICollections.Set(cols)
	a.APIActiveColIdx.Set(len(cols) - 1)
	if len(col.Items) > 0 {
		a.LoadAPIRequest(col.Items[0].Request)
	}
	a.APIImportDraft.Set("")
	a.APIShowImport.Set(false)
	a.saveAPIClientStore()
	a.APINotice.Set(a.t("api.import_col_done", col.Name, len(col.Items)))
}

// KeyValue list mutation helpers for Params, Headers, Form, and gRPC Metadata.
func addKVRow(list *ui.Signal[[]apiclientlab.KeyValue], keySig, valSig *ui.Signal[string], secSig *ui.Signal[bool]) {
	k := strings.TrimSpace(keySig.Peek())
	if k == "" {
		return
	}
	secret := false
	if secSig != nil {
		secret = secSig.Peek()
		secSig.Set(false)
	}
	cur := append(slices.Clone(list.Peek()), apiclientlab.KeyValue{
		Key:     k,
		Value:   valSig.Peek(),
		Enabled: true,
		Secret:  secret,
	})
	list.Set(cur)
	keySig.Set("")
	valSig.Set("")
}

func toggleKVRow(list *ui.Signal[[]apiclientlab.KeyValue], idx int) {
	cur := slices.Clone(list.Peek())
	if idx < 0 || idx >= len(cur) {
		return
	}
	cur[idx].Enabled = !cur[idx].Enabled
	list.Set(cur)
}

func removeKVRow(list *ui.Signal[[]apiclientlab.KeyValue], idx int) {
	cur := slices.Clone(list.Peek())
	if idx < 0 || idx >= len(cur) {
		return
	}
	list.Set(slices.Delete(cur, idx, idx+1))
}
