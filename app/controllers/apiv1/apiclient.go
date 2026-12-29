package apiv1

import (
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/AlexGalhardo/vukem/auth"
	"github.com/AlexGalhardo/vukem/errs"
	"github.com/AlexGalhardo/vukem/web"

	"github.com/AlexGalhardo/toolsusy/app/abilities"
	"github.com/AlexGalhardo/toolsusy/internal/apiclientlab"
	"github.com/AlexGalhardo/toolsusy/internal/apiclientstore"
)

const (
	// RelayMaxResponseBytes caps server-relayed response bodies at 10 MiB.
	RelayMaxResponseBytes int64 = 10 << 20
	// RelayTimeout caps server-relayed request duration at 30 seconds.
	RelayTimeout = 30 * time.Second
	// RelayMaxRedirects caps HTTP redirect hops followed by the server relay.
	RelayMaxRedirects = 5
	// maxRelayBodyBytes caps incoming JSON request payloads to API Client endpoints.
	maxRelayBodyBytes int64 = 4 << 20
)

// Sentinel errors returned by SSRF validation and relay gating.
var (
	// ErrSSRFBlocked indicates a relay target resolved to a forbidden address or host.
	ErrSSRFBlocked = errors.New("relay target address is blocked by SSRF policy")
	// ErrInvalidRelayURL indicates a relay target URL is malformed or uses a disallowed scheme.
	ErrInvalidRelayURL = errors.New("relay target URL must use http or https")
)

var (
	prefixCGNAT     = netip.MustParsePrefix("100.64.0.0/10")
	prefixThisNet   = netip.MustParsePrefix("0.0.0.0/8")
	prefixBenchmark = netip.MustParsePrefix("198.18.0.0/15")
	prefixReserved4 = netip.MustParsePrefix("240.0.0.0/4")
	prefixBroadcast = netip.MustParsePrefix("255.255.255.255/32")
	prefixNAT64     = netip.MustParsePrefix("64:ff9b::/96")
	prefixDiscard6  = netip.MustParsePrefix("100::/64")
)

// ValidateRelayIP enforces the server relay SSRF IP boundary.
//
// It unmaps IPv4-mapped IPv6 addresses and unconditionally rejects loopback,
// private RFC1918, IPv6 ULA, link-local / cloud metadata, CGNAT, multicast,
// unspecified, broadcast, NAT64, and reserved address blocks.
func ValidateRelayIP(addr netip.Addr) error {
	if !addr.IsValid() {
		return fmt.Errorf("%w: invalid IP address", ErrSSRFBlocked)
	}

	ip := addr.WithZone("").Unmap()

	if ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified() ||
		!ip.IsGlobalUnicast() {
		return fmt.Errorf("%w: address %s is not a public routable IP", ErrSSRFBlocked, ip.String())
	}

	if ip.Is4() {
		if prefixCGNAT.Contains(ip) ||
			prefixThisNet.Contains(ip) ||
			prefixBenchmark.Contains(ip) ||
			prefixReserved4.Contains(ip) ||
			prefixBroadcast.Contains(ip) {
			return fmt.Errorf("%w: address %s is in a blocked IPv4 range", ErrSSRFBlocked, ip.String())
		}

		return nil
	}

	if prefixNAT64.Contains(ip) || prefixDiscard6.Contains(ip) {
		return fmt.Errorf("%w: address %s is in a blocked IPv6 range", ErrSSRFBlocked, ip.String())
	}

	return nil
}

// ValidateRelayURL validates that rawURL uses http or https, names a non-empty
// public host, and does not target localhost or a forbidden literal IP.
func ValidateRelayURL(rawURL string) (*url.URL, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: empty URL", ErrInvalidRelayURL)
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidRelayURL, err)
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("%w: scheme %q is not allowed", ErrInvalidRelayURL, parsed.Scheme)
	}

	host := strings.TrimSpace(parsed.Hostname())
	if host == "" {
		return nil, fmt.Errorf("%w: missing host", ErrInvalidRelayURL)
	}

	lowerHost := strings.TrimSuffix(strings.ToLower(host), ".")
	if lowerHost == "localhost" ||
		strings.HasSuffix(lowerHost, ".localhost") ||
		lowerHost == "localhost.localdomain" ||
		lowerHost == "metadata.google.internal" {
		return nil, fmt.Errorf("%w: host %q is blocked", ErrSSRFBlocked, host)
	}

	if addr, parseErr := netip.ParseAddr(host); parseErr == nil {
		if ipErr := ValidateRelayIP(addr); ipErr != nil {
			return nil, ipErr
		}
	}

	return parsed, nil
}

// NewSSRFSafeDialer returns a net.Dialer whose Control callback validates the
// resolved socket peer IP immediately before connect(2), defeating DNS rebinding.
func NewSSRFSafeDialer(timeout time.Duration) *net.Dialer {
	if timeout <= 0 || timeout > RelayTimeout {
		timeout = RelayTimeout
	}

	return &net.Dialer{
		Timeout:   min(timeout, 15*time.Second),
		KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return fmt.Errorf("%w: invalid peer address", ErrSSRFBlocked)
			}

			addr, err := netip.ParseAddr(host)
			if err != nil {
				return fmt.Errorf("%w: invalid peer IP", ErrSSRFBlocked)
			}

			return ValidateRelayIP(addr)
		},
	}
}

// ValidateRelayRedirect validates every redirect hop against the SSRF URL and
// redirect-count policy.
func ValidateRelayRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > RelayMaxRedirects {
		return fmt.Errorf("%w: exceeded max %d redirects", apiclientlab.ErrTooManyRedirects, RelayMaxRedirects)
	}

	if req == nil || req.URL == nil {
		return fmt.Errorf("%w: missing redirect target", ErrInvalidRelayURL)
	}

	_, err := ValidateRelayURL(req.URL.String())

	return err
}

// NewSSRFSafeHTTPClient builds an http.Client with proxy disabled, TLS >= 1.2,
// SSRF-hardened dialer, and redirect validation.
func NewSSRFSafeHTTPClient(timeout time.Duration, dialer *net.Dialer) *http.Client {
	if timeout <= 0 || timeout > RelayTimeout {
		timeout = RelayTimeout
	}

	if dialer == nil {
		dialer = NewSSRFSafeDialer(timeout)
	}

	tr := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   min(timeout, 15*time.Second),
		ExpectContinueTimeout: time.Second,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
	}

	return &http.Client{
		Transport:     tr,
		Timeout:       timeout,
		CheckRedirect: ValidateRelayRedirect,
	}
}

// RelayLimits returns strict apiclientlab.Limits enforcing the SSRF boundary.
func RelayLimits(baseClient *http.Client) apiclientlab.Limits {
	client := baseClient
	if client == nil {
		client = NewSSRFSafeHTTPClient(RelayTimeout, nil)
	}

	return apiclientlab.Limits{
		MaxResponseBytes:    RelayMaxResponseBytes,
		Timeout:             RelayTimeout,
		MaxRedirects:        RelayMaxRedirects,
		DisallowInsecureTLS: true,
		HTTPClient:          client,
		CheckRedirect:       ValidateRelayRedirect,
	}
}

// APIClientRelayEnabled reports whether APICLIENT_RELAY explicitly enables the
// server relay. Defaults to false (fail closed).
func APIClientRelayEnabled(raw string) bool {
	v := strings.TrimSpace(raw)

	return strings.EqualFold(v, "on") || strings.EqualFold(v, "true") || v == "1"
}

// APIClient serves the SSRF-hardened relay and per-user API Client CRUD routes.
type APIClient struct {
	store          *apiclientstore.Store
	relayEnabled   bool
	baseHTTPClient *http.Client
}

// NewAPIClient constructs an APIClient controller.
func NewAPIClient(store *apiclientstore.Store, relayEnabled bool, baseHTTPClient *http.Client) *APIClient {
	return &APIClient{
		store:          store,
		relayEnabled:   relayEnabled,
		baseHTTPClient: baseHTTPClient,
	}
}

// relaySendInput is the JSON body of POST /api/v1/apiclient/send.
type relaySendInput struct {
	Request      apiclientlab.Request `json:"request"`
	UseActiveEnv bool                 `json:"use_active_env"`
}

// relayResponseView is the normalized HTTP response returned by POST /api/v1/apiclient/send.
type relayResponseView struct {
	StatusCode    int                 `json:"status_code"`
	Status        string              `json:"status"`
	Proto         string              `json:"proto"`
	Headers       map[string][]string `json:"headers"`
	Body          string              `json:"body"`
	BodyBase64    string              `json:"body_base64,omitempty"`
	IsBinary      bool                `json:"is_binary"`
	ContentType   string              `json:"content_type"`
	SizeBytes     int64               `json:"size_bytes"`
	Truncated     bool                `json:"truncated"`
	FinalURL      string              `json:"final_url"`
	RedirectCount int                 `json:"redirect_count"`
	Timing        apiclientlab.Timing `json:"timing"`
	Unresolved    []string            `json:"unresolved_vars,omitempty"`
}

// Send executes an outbound REST, GraphQL, or JSON-RPC 2.0 request via the
// SSRF-hardened server relay: POST /api/v1/apiclient/send.
func (h *APIClient) Send(c *web.Ctx) error {
	if err := h.requireRelayAllowed(c); err != nil {
		return err
	}

	userID, err := callerID(c)
	if err != nil {
		return err
	}

	var in relaySendInput
	if err := decodeJSONBody(c, &in); err != nil {
		return err
	}

	req := in.Request
	if req.TLSInsecure {
		return errs.NewKey(http.StatusUnprocessableEntity, "apiclient.insecure_tls",
			"Insecure TLS overrides are not permitted on the server relay.", nil)
	}

	if err := rejectServerFilePaths(req); err != nil {
		return err
	}

	var (
		secretValues []string
		unresolved   []string
	)

	if in.UseActiveEnv && h.store != nil {
		vars, secrets, envErr := h.activeEnvVars(c, userID)
		if envErr != nil {
			return envErr
		}

		secretValues = secrets
		if len(vars) > 0 {
			req, unresolved = apiclientlab.ResolveRequestMap(req, vars)
		}
	}

	if _, err := ValidateRelayURL(req.URL); err != nil {
		return relayValidationError(err)
	}

	if req.Timeout <= 0 || req.Timeout > RelayTimeout {
		req.Timeout = RelayTimeout
	}

	resp, err := apiclientlab.Execute(c.Context(), req, RelayLimits(h.baseHTTPClient))
	if err != nil {
		return relayExecutionError(err)
	}

	h.recordRelayHistory(c, userID, req, resp, secretValues)

	view := relayResponseView{
		StatusCode:    resp.StatusCode,
		Status:        resp.Status,
		Proto:         resp.Proto,
		Headers:       resp.Headers,
		ContentType:   resp.ContentType,
		SizeBytes:     resp.SizeBytes,
		Truncated:     resp.Truncated,
		FinalURL:      resp.FinalURL,
		RedirectCount: resp.RedirectCount,
		Timing:        resp.Timing,
		Unresolved:    unresolved,
	}

	if utf8.Valid(resp.Body) {
		view.Body = string(resp.Body)
	} else {
		view.IsBinary = true
		view.BodyBase64 = base64.StdEncoding.EncodeToString(resp.Body)
	}

	return c.JSON(http.StatusOK, view)
}

type graphqlIntrospectInput struct {
	URL          string                  `json:"url"`
	Headers      []apiclientlab.KeyValue `json:"headers"`
	Auth         apiclientlab.AuthConfig `json:"auth"`
	UseActiveEnv bool                    `json:"use_active_env"`
}

// GraphQLIntrospect runs GraphQL __schema introspection through the
// SSRF-hardened server relay: POST /api/v1/apiclient/graphql/introspect.
func (h *APIClient) GraphQLIntrospect(c *web.Ctx) error {
	if err := h.requireRelayAllowed(c); err != nil {
		return err
	}

	userID, err := callerID(c)
	if err != nil {
		return err
	}

	var in graphqlIntrospectInput
	if err := decodeJSONBody(c, &in); err != nil {
		return err
	}

	req := apiclientlab.Request{
		Protocol: apiclientlab.ProtocolGraphQL,
		Method:   http.MethodPost,
		URL:      in.URL,
		Headers:  in.Headers,
		Auth:     in.Auth,
	}

	if in.UseActiveEnv && h.store != nil {
		vars, _, envErr := h.activeEnvVars(c, userID)
		if envErr != nil {
			return envErr
		}

		if len(vars) > 0 {
			req, _ = apiclientlab.ResolveRequestMap(req, vars)
		}
	}

	if _, err := ValidateRelayURL(req.URL); err != nil {
		return relayValidationError(err)
	}

	schema, err := apiclientlab.Introspect(
		c.Context(),
		req.URL,
		req.Headers,
		req.Auth,
		RelayLimits(h.baseHTTPClient),
	)
	if err != nil {
		return relayExecutionError(err)
	}

	return c.JSON(http.StatusOK, map[string]any{"schema": schema})
}

func (h *APIClient) requireRelayAllowed(c *web.Ctx) error {
	if err := requireAbility(c, abilities.APIClientSend); err != nil {
		return err
	}

	if !h.relayEnabled {
		return errs.NewKey(http.StatusForbidden, "apiclient.relay_disabled",
			"Server relay is disabled on this deployment. Enable APICLIENT_RELAY=on or use Direct Browser mode.",
			nil)
	}

	return nil
}

func rejectServerFilePaths(req apiclientlab.Request) error {
	for _, f := range req.Body.Multipart {
		if strings.TrimSpace(f.FilePath) != "" {
			return errs.NewKey(http.StatusUnprocessableEntity, "apiclient.filepath_disallowed",
				"Server filesystem paths are not allowed in multipart relay requests.", nil)
		}
	}

	return nil
}

func relayValidationError(err error) error {
	if errors.Is(err, ErrSSRFBlocked) {
		return errs.NewKey(http.StatusForbidden, "apiclient.ssrf_blocked",
			"Request target is blocked by the server SSRF policy.", nil)
	}

	return errs.NewKey(http.StatusUnprocessableEntity, "apiclient.invalid_url",
		"Request target URL must be a valid public http or https URL.", nil)
}

func relayExecutionError(err error) error {
	switch {
	case errors.Is(err, ErrSSRFBlocked):
		return errs.NewKey(http.StatusForbidden, "apiclient.ssrf_blocked",
			"Request target is blocked by the server SSRF policy.", nil)
	case errors.Is(err, ErrInvalidRelayURL),
		errors.Is(err, apiclientlab.ErrInvalidURL),
		errors.Is(err, apiclientlab.ErrInvalidRequest),
		errors.Is(err, apiclientlab.ErrInvalidJSON),
		errors.Is(err, apiclientlab.ErrUnsupportedProtocol),
		errors.Is(err, apiclientlab.ErrInsecureTLSDisallowed):
		return errs.NewKey(http.StatusUnprocessableEntity, "apiclient.invalid_request",
			err.Error(), nil)
	case errors.Is(err, apiclientlab.ErrTooManyRedirects):
		return errs.NewKey(http.StatusBadGateway, "apiclient.too_many_redirects",
			"Upstream exceeded the maximum redirect limit.", nil)
	default:
		return errs.NewKey(http.StatusBadGateway, "apiclient.upstream_failed",
			"Upstream request failed.", nil)
	}
}

func (h *APIClient) activeEnvVars(c *web.Ctx, userID string) (map[string]string, []string, error) {
	envs, err := h.store.ListEnvironments(c.Context(), userID)
	if err != nil {
		return nil, nil, err
	}

	vars := make(map[string]string)

	var secrets []string

	for i := range envs {
		if !envs[i].IsActive {
			continue
		}

		for _, v := range envs[i].Vars {
			if !v.Enabled || strings.TrimSpace(v.Key) == "" {
				continue
			}

			vars[v.Key] = v.Value
			if v.Secret && v.Value != "" {
				secrets = append(secrets, v.Value)
			}
		}

		break
	}

	return vars, secrets, nil
}

func (h *APIClient) recordRelayHistory(
	c *web.Ctx,
	userID string,
	req apiclientlab.Request,
	resp *apiclientlab.Response,
	secrets []string,
) {
	if h.store == nil {
		return
	}

	actorKind, actorLabel := resolveActor(c)
	redacted := apiclientlab.RedactRequest(req)

	snap, err := json.Marshal(redacted)
	if err != nil {
		snap = json.RawMessage("{}")
	}

	proto := string(req.Protocol)
	if proto == "" {
		proto = string(apiclientlab.ProtocolREST)
	}

	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodGet
	}

	_, _ = h.store.RecordHistory(c.Context(), apiclientstore.HistoryEntry{
		UserID:          userID,
		Protocol:        proto,
		Method:          method,
		URL:             req.URL,
		ActorKind:       actorKind,
		ActorLabel:      actorLabel,
		StatusCode:      resp.StatusCode,
		DurationMS:      int64(resp.Timing.TotalMS),
		BytesOut:        resp.SizeBytes,
		RequestSnapshot: snap,
	}, secrets)
}

func resolveActor(c *web.Ctx) (kind, label string) {
	if tok, ok := auth.CurrentToken(c, "api"); ok {
		headerActor := strings.ToLower(strings.TrimSpace(c.Request().Header.Get("X-Toolsusy-Actor")))
		switch headerActor {
		case "cli", "rpa", "bot", "agent", "human":
			return headerActor, tok.Name
		default:
			return "agent", tok.Name
		}
	}

	return "human", "Web"
}

// --- Collections CRUD ---

type collectionInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	SortOrder   int    `json:"sort_order"`
}

// ListCollections returns the caller's collections: GET /api/v1/apiclient/collections.
func (h *APIClient) ListCollections(c *web.Ctx) error {
	userID, err := callerID(c)
	if err != nil {
		return err
	}

	rows, err := h.store.ListCollections(c.Context(), userID)
	if err != nil {
		return err
	}

	if rows == nil {
		rows = []apiclientstore.Collection{}
	}

	return c.JSON(http.StatusOK, map[string]any{"data": rows})
}

// CreateCollection creates a collection for the caller: POST /api/v1/apiclient/collections.
func (h *APIClient) CreateCollection(c *web.Ctx) error {
	userID, err := callerID(c)
	if err != nil {
		return err
	}

	var in collectionInput
	if err := decodeJSONBody(c, &in); err != nil {
		return err
	}

	if strings.TrimSpace(in.Name) == "" {
		return errs.NewKey(http.StatusUnprocessableEntity, "apiclient.name_required",
			"Collection name is required.", nil)
	}

	created, err := h.store.CreateCollection(c.Context(), userID, in.Name, in.Description, in.SortOrder)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusCreated, created)
}

// UpdateCollection updates a caller-owned collection: PUT /api/v1/apiclient/collections/{id}.
func (h *APIClient) UpdateCollection(c *web.Ctx) error {
	userID, err := callerID(c)
	if err != nil {
		return err
	}

	var in collectionInput
	if err := decodeJSONBody(c, &in); err != nil {
		return err
	}

	if strings.TrimSpace(in.Name) == "" {
		return errs.NewKey(http.StatusUnprocessableEntity, "apiclient.name_required",
			"Collection name is required.", nil)
	}

	updated, err := h.store.UpdateCollection(
		c.Context(), userID, c.Param("id"), in.Name, in.Description, in.SortOrder,
	)
	if err != nil {
		if errors.Is(err, apiclientstore.ErrNotFound) {
			return errs.New(http.StatusNotFound, "Collection not found.")
		}

		return err
	}

	return c.JSON(http.StatusOK, updated)
}

// DeleteCollection deletes a caller-owned collection: DELETE /api/v1/apiclient/collections/{id}.
func (h *APIClient) DeleteCollection(c *web.Ctx) error {
	userID, err := callerID(c)
	if err != nil {
		return err
	}

	if err := h.store.DeleteCollection(c.Context(), userID, c.Param("id")); err != nil {
		if errors.Is(err, apiclientstore.ErrNotFound) {
			return errs.New(http.StatusNotFound, "Collection not found.")
		}

		return err
	}

	return c.NoContent()
}

// --- Saved Requests CRUD ---

type savedRequestInput struct {
	ID           string          `json:"id"`
	CollectionID string          `json:"collection_id"`
	FolderPath   string          `json:"folder_path"`
	Name         string          `json:"name"`
	Protocol     string          `json:"protocol"`
	Method       string          `json:"method"`
	URL          string          `json:"url"`
	Config       json.RawMessage `json:"config"`
	SortOrder    int             `json:"sort_order"`
}

// ListRequests lists the caller's saved requests: GET /api/v1/apiclient/requests.
func (h *APIClient) ListRequests(c *web.Ctx) error {
	userID, err := callerID(c)
	if err != nil {
		return err
	}

	collectionID := strings.TrimSpace(c.Request().URL.Query().Get("collection_id"))

	rows, err := h.store.ListRequests(c.Context(), userID, collectionID)
	if err != nil {
		return err
	}

	if rows == nil {
		rows = []apiclientstore.SavedRequest{}
	}

	return c.JSON(http.StatusOK, map[string]any{"data": rows})
}

// SaveRequest creates or updates a saved request: POST /api/v1/apiclient/requests.
func (h *APIClient) SaveRequest(c *web.Ctx) error {
	userID, err := callerID(c)
	if err != nil {
		return err
	}

	var in savedRequestInput
	if err := decodeJSONBody(c, &in); err != nil {
		return err
	}

	if strings.TrimSpace(in.CollectionID) == "" || strings.TrimSpace(in.Name) == "" {
		return errs.NewKey(http.StatusUnprocessableEntity, "apiclient.request_invalid",
			"collection_id and name are required.", nil)
	}

	creating := strings.TrimSpace(in.ID) == ""

	saved, err := h.store.SaveRequest(c.Context(), apiclientstore.SavedRequest{
		ID:           strings.TrimSpace(in.ID),
		UserID:       userID,
		CollectionID: strings.TrimSpace(in.CollectionID),
		FolderPath:   strings.TrimSpace(in.FolderPath),
		Name:         in.Name,
		Protocol:     strings.TrimSpace(in.Protocol),
		Method:       strings.TrimSpace(in.Method),
		URL:          strings.TrimSpace(in.URL),
		Config:       in.Config,
		SortOrder:    in.SortOrder,
	})
	if err != nil {
		if errors.Is(err, apiclientstore.ErrNotFound) {
			return errs.New(http.StatusNotFound, "Request not found.")
		}

		return err
	}

	status := http.StatusOK
	if creating {
		status = http.StatusCreated
	}

	return c.JSON(status, saved)
}

// DeleteRequest removes a caller-owned saved request: DELETE /api/v1/apiclient/requests/{id}.
func (h *APIClient) DeleteRequest(c *web.Ctx) error {
	userID, err := callerID(c)
	if err != nil {
		return err
	}

	if err := h.store.DeleteRequest(c.Context(), userID, c.Param("id")); err != nil {
		if errors.Is(err, apiclientstore.ErrNotFound) {
			return errs.New(http.StatusNotFound, "Request not found.")
		}

		return err
	}

	return c.NoContent()
}

// --- Environments CRUD ---

type envVarInput struct {
	Key     string `json:"key"`
	Value   string `json:"value"`
	Secret  bool   `json:"secret"`
	Enabled bool   `json:"enabled"`
}

type environmentInput struct {
	ID       string        `json:"id"`
	Name     string        `json:"name"`
	IsActive bool          `json:"is_active"`
	Vars     []envVarInput `json:"vars"`
}

type maskedEnvVarView struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	Secret   bool   `json:"secret"`
	Enabled  bool   `json:"enabled"`
	HasValue bool   `json:"has_value"`
}

type maskedEnvironmentView struct {
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	IsActive  bool               `json:"is_active"`
	Vars      []maskedEnvVarView `json:"vars"`
	CreatedAt time.Time          `json:"created_at"`
	UpdatedAt time.Time          `json:"updated_at"`
}

func maskEnvironmentView(env apiclientstore.Environment) maskedEnvironmentView {
	masked := apiclientstore.MaskEnvVars(env.Vars)
	vars := make([]maskedEnvVarView, 0, len(masked))

	for i, mv := range masked {
		hasVal := mv.Value != ""
		if mv.Secret && i < len(env.Vars) && env.Vars[i].Value != "" {
			hasVal = true
		}

		vars = append(vars, maskedEnvVarView{
			Key:      mv.Key,
			Value:    mv.Value,
			Secret:   mv.Secret,
			Enabled:  mv.Enabled,
			HasValue: hasVal,
		})
	}

	return maskedEnvironmentView{
		ID:        env.ID,
		Name:      env.Name,
		IsActive:  env.IsActive,
		Vars:      vars,
		CreatedAt: env.CreatedAt,
		UpdatedAt: env.UpdatedAt,
	}
}

// ListEnvironments returns the caller's environments with all secret variable
// values masked: GET /api/v1/apiclient/environments.
func (h *APIClient) ListEnvironments(c *web.Ctx) error {
	userID, err := callerID(c)
	if err != nil {
		return err
	}

	rows, err := h.store.ListEnvironments(c.Context(), userID)
	if err != nil {
		return err
	}

	out := make([]maskedEnvironmentView, 0, len(rows))
	for i := range rows {
		out = append(out, maskEnvironmentView(rows[i]))
	}

	return c.JSON(http.StatusOK, map[string]any{"data": out})
}

// SaveEnvironment creates or updates an environment, sealing secret variables
// at rest and returning the masked representation: POST /api/v1/apiclient/environments.
func (h *APIClient) SaveEnvironment(c *web.Ctx) error {
	userID, err := callerID(c)
	if err != nil {
		return err
	}

	var in environmentInput
	if err := decodeJSONBody(c, &in); err != nil {
		return err
	}

	if strings.TrimSpace(in.Name) == "" {
		return errs.NewKey(http.StatusUnprocessableEntity, "apiclient.env_name_required",
			"Environment name is required.", nil)
	}

	envID := strings.TrimSpace(in.ID)
	creating := envID == ""

	// Preserve existing secret values when updating an environment and the
	// client submits a masked (empty) value for an existing secret key.
	existingSecrets := map[string]string{}
	if !creating {
		if existing, listErr := h.store.ListEnvironments(c.Context(), userID); listErr == nil {
			for i := range existing {
				if existing[i].ID != envID {
					continue
				}

				for _, v := range existing[i].Vars {
					if v.Secret && v.Value != "" {
						existingSecrets[v.Key] = v.Value
					}
				}

				break
			}
		}
	}

	vars := make([]apiclientstore.EnvVar, 0, len(in.Vars))
	for _, v := range in.Vars {
		key := strings.TrimSpace(v.Key)
		if key == "" {
			continue
		}

		val := v.Value
		if v.Secret && val == "" {
			if prev, ok := existingSecrets[key]; ok {
				val = prev
			}
		}

		vars = append(vars, apiclientstore.EnvVar{
			Key:     key,
			Value:   val,
			Secret:  v.Secret,
			Enabled: v.Enabled,
		})
	}

	saved, err := h.store.SaveEnvironment(c.Context(), apiclientstore.Environment{
		ID:       envID,
		UserID:   userID,
		Name:     in.Name,
		IsActive: in.IsActive,
		Vars:     vars,
	})
	if err != nil {
		if errors.Is(err, apiclientstore.ErrNotFound) {
			return errs.New(http.StatusNotFound, "Environment not found.")
		}

		return err
	}

	status := http.StatusOK
	if creating {
		status = http.StatusCreated
	}

	return c.JSON(status, maskEnvironmentView(saved))
}

// SetActiveEnvironment activates one environment for the caller:
// PUT /api/v1/apiclient/environments/{id}/active.
func (h *APIClient) SetActiveEnvironment(c *web.Ctx) error {
	userID, err := callerID(c)
	if err != nil {
		return err
	}

	if err := h.store.SetActiveEnvironment(c.Context(), userID, c.Param("id")); err != nil {
		if errors.Is(err, apiclientstore.ErrNotFound) {
			return errs.New(http.StatusNotFound, "Environment not found.")
		}

		return err
	}

	return c.JSON(http.StatusOK, map[string]any{"active_id": c.Param("id")})
}

// DeleteEnvironment deletes a caller-owned environment:
// DELETE /api/v1/apiclient/environments/{id}.
func (h *APIClient) DeleteEnvironment(c *web.Ctx) error {
	userID, err := callerID(c)
	if err != nil {
		return err
	}

	if err := h.store.DeleteEnvironment(c.Context(), userID, c.Param("id")); err != nil {
		if errors.Is(err, apiclientstore.ErrNotFound) {
			return errs.New(http.StatusNotFound, "Environment not found.")
		}

		return err
	}

	return c.NoContent()
}

// --- History ---

type recordHistoryInput struct {
	Protocol        string          `json:"protocol"`
	Method          string          `json:"method"`
	URL             string          `json:"url"`
	StatusCode      int             `json:"status_code"`
	DurationMS      int64           `json:"duration_ms"`
	BytesOut        int64           `json:"bytes_out"`
	RequestSnapshot json.RawMessage `json:"request_snapshot"`
}

// ListHistory returns the caller's scrubbed API Client execution history:
// GET /api/v1/apiclient/history.
func (h *APIClient) ListHistory(c *web.Ctx) error {
	userID, err := callerID(c)
	if err != nil {
		return err
	}

	limit := 50
	if raw := strings.TrimSpace(c.Request().URL.Query().Get("limit")); raw != "" {
		if parsed, parseErr := strconv.Atoi(raw); parseErr == nil && parsed > 0 {
			limit = min(parsed, apiclientstore.DefaultHistoryLimit)
		}
	}

	rows, err := h.store.ListHistory(c.Context(), userID, limit)
	if err != nil {
		return err
	}

	if rows == nil {
		rows = []apiclientstore.HistoryEntry{}
	}

	return c.JSON(http.StatusOK, map[string]any{"data": rows})
}

// RecordHistory appends a scrubbed direct-browser execution entry to the
// caller's history: POST /api/v1/apiclient/history.
func (h *APIClient) RecordHistory(c *web.Ctx) error {
	userID, err := callerID(c)
	if err != nil {
		return err
	}

	var in recordHistoryInput
	if err := decodeJSONBody(c, &in); err != nil {
		return err
	}

	actorKind, actorLabel := resolveActor(c)

	entry, err := h.store.RecordHistory(c.Context(), apiclientstore.HistoryEntry{
		UserID:          userID,
		Protocol:        strings.TrimSpace(in.Protocol),
		Method:          strings.ToUpper(strings.TrimSpace(in.Method)),
		URL:             strings.TrimSpace(in.URL),
		ActorKind:       actorKind,
		ActorLabel:      actorLabel,
		StatusCode:      in.StatusCode,
		DurationMS:      max(0, in.DurationMS),
		BytesOut:        max(0, in.BytesOut),
		RequestSnapshot: in.RequestSnapshot,
	}, nil)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusCreated, entry)
}

// ClearHistory deletes all API Client history entries for the caller:
// DELETE /api/v1/apiclient/history.
func (h *APIClient) ClearHistory(c *web.Ctx) error {
	userID, err := callerID(c)
	if err != nil {
		return err
	}

	if err := h.store.ClearHistory(c.Context(), userID); err != nil {
		return err
	}

	return c.NoContent()
}

func decodeJSONBody(c *web.Ctx, dst any) error {
	r := c.Request()
	if r.Body == nil {
		return errs.NewKey(http.StatusUnprocessableEntity, "json.empty",
			"Request body is required.", nil)
	}

	raw, err := io.ReadAll(io.LimitReader(r.Body, maxRelayBodyBytes+1))
	if err != nil {
		return errs.NewKey(http.StatusBadRequest, "json.read_failed",
			"Could not read request body.", nil)
	}

	if int64(len(raw)) > maxRelayBodyBytes {
		return errs.NewKey(http.StatusRequestEntityTooLarge, "json.too_large",
			"Request body exceeds the maximum allowed size.", nil)
	}

	if err := json.Unmarshal(raw, dst); err != nil {
		return errs.NewKey(http.StatusUnprocessableEntity, "json.invalid",
			"Request body must be valid JSON.", nil)
	}

	return nil
}
