package apiclientlab

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	toolsusyCollectionFormat  = "toolsusy-collection"
	toolsusyCollectionVersion = "1"
	postmanV21Schema          = "https://schema.getpostman.com/json/collection/v2.1.0/collection.json"
)

// ExportOptions controls how collections are serialized for export.
// By default (zero value), IncludeSecrets is false and all secret credentials
// and secret variables are blanked.
type ExportOptions struct {
	IncludeSecrets bool
}

type toolsusyCollectionEnvelope struct {
	Format     string     `json:"format"`
	Version    string     `json:"version"`
	Collection Collection `json:"collection"`
}

// ExportToolsusyCollection serializes col to Toolsusy Collection JSON.
// Unless opts.IncludeSecrets is true, secret environment variables, auth secrets,
// and sensitive headers are blanked.
func ExportToolsusyCollection(col Collection, opts ExportOptions) ([]byte, error) {
	cleaned := prepareCollectionForExport(col, opts.IncludeSecrets)
	env := toolsusyCollectionEnvelope{
		Format:     toolsusyCollectionFormat,
		Version:    toolsusyCollectionVersion,
		Collection: cleaned,
	}

	out, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal toolsusy collection: %w", err)
	}

	return out, nil
}

// ImportToolsusyCollection decodes a Toolsusy Collection JSON export.
func ImportToolsusyCollection(data []byte) (*Collection, error) {
	var env toolsusyCollectionEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("%w: parse toolsusy collection: %w", ErrInvalidJSON, err)
	}

	if env.Format != toolsusyCollectionFormat {
		return nil, fmt.Errorf("%w: unexpected collection format %q", ErrInvalidRequest, env.Format)
	}

	return &env.Collection, nil
}

func prepareCollectionForExport(col Collection, includeSecrets bool) Collection {
	out := Collection{
		Name:        col.Name,
		Description: col.Description,
	}

	if len(col.Variables) > 0 {
		out.Variables = make([]EnvVar, len(col.Variables))
		for i, v := range col.Variables {
			if !includeSecrets && v.Secret {
				v.Value = ""
			}

			out.Variables[i] = v
		}
	}

	if len(col.Items) > 0 {
		out.Items = make([]CollectionItem, len(col.Items))
		for i := range col.Items {
			item := col.Items[i]
			if !includeSecrets {
				item.Request = blankRequestSecrets(item.Request)
			} else {
				item.Request = cloneRequest(item.Request)
			}

			out.Items[i] = item
		}
	}

	return out
}

// ImportCURLItem parses a single cURL command into a CollectionItem.
func ImportCURLItem(command, name string) (CollectionItem, error) {
	req, err := ParseCURL(command)
	if err != nil {
		return CollectionItem{}, err
	}

	itemName := strings.TrimSpace(name)
	if itemName == "" {
		itemName = defaultItemName(req.Method, req.URL)
	}

	return CollectionItem{
		Name:    itemName,
		Request: req,
	}, nil
}

func defaultItemName(method, rawURL string) string {
	m := strings.ToUpper(strings.TrimSpace(method))
	if m == "" {
		m = http.MethodGet
	}

	if parsed, err := url.Parse(rawURL); err == nil {
		path := parsed.Path
		if path == "" {
			path = "/"
		}

		return m + " " + path
	}

	return m + " " + rawURL
}

// --- Postman Collection v2.1 ---

type postmanCollection struct {
	Info     postmanInfo   `json:"info"`
	Item     []postmanItem `json:"item"`
	Variable []postmanKV   `json:"variable,omitempty"`
	Auth     *postmanAuth  `json:"auth,omitempty"`
}

type postmanInfo struct {
	Name        string          `json:"name"`
	Description json.RawMessage `json:"description,omitempty"`
	Schema      string          `json:"schema"`
}

type postmanItem struct {
	Name        string          `json:"name"`
	Description json.RawMessage `json:"description,omitempty"`
	Item        []postmanItem   `json:"item,omitempty"`
	Request     *postmanRequest `json:"request,omitempty"`
	Auth        *postmanAuth    `json:"auth,omitempty"`
}

type postmanRequest struct {
	Method      string          `json:"method"`
	Header      []postmanKV     `json:"header,omitempty"`
	Body        *postmanBody    `json:"body,omitempty"`
	URL         json.RawMessage `json:"url"`
	Auth        *postmanAuth    `json:"auth,omitempty"`
	Description json.RawMessage `json:"description,omitempty"`
}

type postmanURL struct {
	Raw      string      `json:"raw,omitempty"`
	Protocol string      `json:"protocol,omitempty"`
	Host     any         `json:"host,omitempty"`
	Port     string      `json:"port,omitempty"`
	Path     any         `json:"path,omitempty"`
	Query    []postmanKV `json:"query,omitempty"`
}

type postmanKV struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	Type     string `json:"type,omitempty"`
	Src      any    `json:"src,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}

type postmanAuth struct {
	Type   string      `json:"type"`
	Bearer []postmanKV `json:"bearer,omitempty"`
	Basic  []postmanKV `json:"basic,omitempty"`
	APIKey []postmanKV `json:"apikey,omitempty"`
}

type postmanBody struct {
	Mode       string              `json:"mode"`
	Raw        string              `json:"raw,omitempty"`
	URLEncoded []postmanKV         `json:"urlencoded,omitempty"`
	FormData   []postmanKV         `json:"formdata,omitempty"`
	GraphQL    *postmanGraphQLBody `json:"graphql,omitempty"`
	Options    *postmanBodyOptions `json:"options,omitempty"`
}

type postmanGraphQLBody struct {
	Query     string `json:"query"`
	Variables string `json:"variables,omitempty"`
}

type postmanBodyOptions struct {
	Raw *struct {
		Language string `json:"language,omitempty"`
	} `json:"raw,omitempty"`
}

// ImportPostmanCollection parses a Postman Collection v2.1 JSON document into a Collection.
func ImportPostmanCollection(data []byte) (*Collection, error) {
	var pm postmanCollection
	if err := json.Unmarshal(data, &pm); err != nil {
		return nil, fmt.Errorf("%w: parse postman collection: %w", ErrInvalidJSON, err)
	}

	if strings.TrimSpace(pm.Info.Name) == "" && len(pm.Item) == 0 {
		return nil, fmt.Errorf("%w: empty postman collection", ErrInvalidRequest)
	}

	col := &Collection{
		Name:        pm.Info.Name,
		Description: extractPostmanDescription(pm.Info.Description),
	}

	for _, v := range pm.Variable {
		if v.Key == "" {
			continue
		}

		col.Variables = append(col.Variables, EnvVar{
			Key:     v.Key,
			Value:   v.Value,
			Enabled: !v.Disabled,
			Secret:  v.Type == "secret",
		})
	}

	rootAuth := convertPostmanAuth(pm.Auth)
	walkPostmanItems(pm.Item, "", rootAuth, &col.Items)

	return col, nil
}

func walkPostmanItems(items []postmanItem, folderPath string, inheritedAuth AuthConfig, out *[]CollectionItem) {
	for _, it := range items {
		currentAuth := inheritedAuth
		if it.Auth != nil {
			currentAuth = convertPostmanAuth(it.Auth)
		}

		if len(it.Item) > 0 && it.Request == nil {
			nextFolder := it.Name
			if folderPath != "" {
				nextFolder = folderPath + "/" + it.Name
			}

			walkPostmanItems(it.Item, nextFolder, currentAuth, out)
			continue
		}

		if it.Request == nil {
			continue
		}

		req := convertPostmanRequest(it.Request, currentAuth)
		desc := extractPostmanDescription(it.Description)
		if desc == "" {
			desc = extractPostmanDescription(it.Request.Description)
		}

		*out = append(*out, CollectionItem{
			Name:        it.Name,
			FolderPath:  folderPath,
			Description: desc,
			Request:     req,
		})
	}
}

func convertPostmanRequest(pr *postmanRequest, inheritedAuth AuthConfig) Request {
	req := Request{
		Protocol: ProtocolREST,
		Method:   strings.ToUpper(strings.TrimSpace(pr.Method)),
		Auth:     inheritedAuth,
		Body:     BodyConfig{Mode: BodyNone},
	}
	if req.Method == "" {
		req.Method = http.MethodGet
	}

	if pr.Auth != nil {
		req.Auth = convertPostmanAuth(pr.Auth)
	}

	for _, h := range pr.Header {
		if h.Key == "" {
			continue
		}

		req.Headers = append(req.Headers, KeyValue{
			Key:     h.Key,
			Value:   h.Value,
			Enabled: !h.Disabled,
			Secret:  isSensitiveHeaderName(h.Key),
		})
	}

	req.URL, req.QueryParams = parsePostmanURL(pr.URL)

	if pr.Body != nil {
		switch strings.ToLower(pr.Body.Mode) {
		case "raw":
			lang := ""
			if pr.Body.Options != nil && pr.Body.Options.Raw != nil {
				lang = strings.ToLower(pr.Body.Options.Raw.Language)
			}

			ct := headerContentType(req.Headers)
			switch {
			case lang == "json" || strings.Contains(ct, "json"):
				req.Body = BodyConfig{Mode: BodyJSON, Raw: pr.Body.Raw, ContentType: "application/json"}
			case lang == "text" || strings.Contains(ct, "text/plain"):
				req.Body = BodyConfig{Mode: BodyText, Raw: pr.Body.Raw, ContentType: "text/plain"}
			default:
				req.Body = BodyConfig{Mode: BodyRaw, Raw: pr.Body.Raw}
			}
		case "urlencoded":
			var form []KeyValue
			for _, kv := range pr.Body.URLEncoded {
				form = append(form, KeyValue{Key: kv.Key, Value: kv.Value, Enabled: !kv.Disabled})
			}

			req.Body = BodyConfig{Mode: BodyForm, Form: form}
		case "formdata":
			var fields []MultipartField
			for _, kv := range pr.Body.FormData {
				f := MultipartField{
					Key:     kv.Key,
					Value:   kv.Value,
					Enabled: !kv.Disabled,
				}
				if strings.EqualFold(kv.Type, "file") {
					f.IsFile = true
					f.FilePath = stringifyPostmanSrc(kv.Src)
				}

				fields = append(fields, f)
			}

			req.Body = BodyConfig{Mode: BodyMultipart, Multipart: fields}
		case "graphql":
			req.Protocol = ProtocolGraphQL
			if pr.Body.GraphQL != nil {
				req.GraphQL = &GraphQLConfig{
					Query:     pr.Body.GraphQL.Query,
					Variables: pr.Body.GraphQL.Variables,
				}
			}
		}
	}

	return req
}

func stringifyPostmanSrc(src any) string {
	switch v := src.(type) {
	case string:
		return v
	case []any:
		if len(v) > 0 {
			if s, ok := v[0].(string); ok {
				return s
			}
		}
	}

	return ""
}

func parsePostmanURL(raw json.RawMessage) (string, []KeyValue) {
	if len(raw) == 0 {
		return "", nil
	}

	var strURL string
	if err := json.Unmarshal(raw, &strURL); err == nil {
		return splitURLAndQuery(strURL)
	}

	var obj postmanURL
	if err := json.Unmarshal(raw, &obj); err != nil {
		return "", nil
	}

	var base string
	if obj.Raw != "" {
		base, _ = splitURLAndQuery(obj.Raw)
	} else {
		base = assemblePostmanURL(obj)
	}

	var params []KeyValue
	for _, q := range obj.Query {
		if q.Key == "" {
			continue
		}

		params = append(params, KeyValue{
			Key:     q.Key,
			Value:   q.Value,
			Enabled: !q.Disabled,
		})
	}

	if len(params) == 0 && obj.Raw != "" {
		_, params = splitURLAndQuery(obj.Raw)
	}

	return base, params
}

func assemblePostmanURL(obj postmanURL) string {
	proto := obj.Protocol
	if proto == "" {
		proto = "https"
	}

	host := joinStringOrSlice(obj.Host, ".")
	if obj.Port != "" {
		host += ":" + obj.Port
	}

	path := joinStringOrSlice(obj.Path, "/")
	if path != "" && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	return proto + "://" + host + path
}

func joinStringOrSlice(v any, sep string) string {
	switch val := v.(type) {
	case string:
		return val
	case []any:
		parts := make([]string, 0, len(val))
		for _, p := range val {
			if s, ok := p.(string); ok {
				parts = append(parts, s)
			}
		}

		return strings.Join(parts, sep)
	default:
		return ""
	}
}

func splitURLAndQuery(rawURL string) (string, []KeyValue) {
	base, rawQuery, hasQuery := strings.Cut(rawURL, "?")
	if !hasQuery || rawQuery == "" {
		return base, nil
	}

	// Preserve {{variable}} placeholders without failing url.Parse on braces.
	var params []KeyValue
	for pair := range strings.SplitSeq(rawQuery, "&") {
		if pair == "" {
			continue
		}

		k, v, _ := strings.Cut(pair, "=")
		dk, err := url.QueryUnescape(k)
		if err != nil {
			dk = k
		}

		dv, err := url.QueryUnescape(v)
		if err != nil {
			dv = v
		}

		params = append(params, KeyValue{Key: dk, Value: dv, Enabled: true})
	}

	return base, params
}

func convertPostmanAuth(pa *postmanAuth) AuthConfig {
	if pa == nil {
		return AuthConfig{Type: AuthNone}
	}

	kvMap := func(list []postmanKV) map[string]string {
		m := make(map[string]string, len(list))
		for _, item := range list {
			m[item.Key] = item.Value
		}

		return m
	}

	switch strings.ToLower(pa.Type) {
	case "bearer":
		m := kvMap(pa.Bearer)
		return AuthConfig{Type: AuthBearer, Token: m["token"]}
	case "basic":
		m := kvMap(pa.Basic)
		return AuthConfig{Type: AuthBasic, Username: m["username"], Password: m["password"]}
	case "apikey":
		m := kvMap(pa.APIKey)
		in := APIKeyInHeader
		if strings.EqualFold(m["in"], "query") {
			in = APIKeyInQuery
		}

		return AuthConfig{
			Type:        AuthAPIKey,
			APIKeyName:  m["key"],
			APIKeyValue: m["value"],
			APIKeyIn:    in,
		}
	default:
		return AuthConfig{Type: AuthNone}
	}
}

func extractPostmanDescription(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}

	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}

	var obj struct {
		Content string `json:"content"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		return obj.Content
	}

	return ""
}

// ExportPostmanCollection exports col as a Postman Collection v2.1 JSON document.
// Unless opts.IncludeSecrets is true, secret values are blanked.
func ExportPostmanCollection(col Collection, opts ExportOptions) ([]byte, error) {
	cleaned := prepareCollectionForExport(col, opts.IncludeSecrets)

	type folderNode struct {
		name     string
		children []*folderNode
		items    []postmanItem
	}

	root := &folderNode{}

	findOrCreateFolder := func(path string) *folderNode {
		if strings.TrimSpace(path) == "" {
			return root
		}

		cur := root
		for seg := range strings.SplitSeq(path, "/") {
			seg = strings.TrimSpace(seg)
			if seg == "" {
				continue
			}

			var found *folderNode
			for _, child := range cur.children {
				if child.name == seg {
					found = child
					break
				}
			}

			if found == nil {
				found = &folderNode{name: seg}
				cur.children = append(cur.children, found)
			}

			cur = found
		}

		return cur
	}

	for i := range cleaned.Items {
		item := cleaned.Items[i]
		node := findOrCreateFolder(item.FolderPath)
		node.items = append(node.items, toPostmanItem(item))
	}

	var buildItems func(n *folderNode) []postmanItem
	buildItems = func(n *folderNode) []postmanItem {
		out := make([]postmanItem, 0, len(n.children)+len(n.items))
		for _, child := range n.children {
			out = append(out, postmanItem{
				Name: child.name,
				Item: buildItems(child),
			})
		}

		out = append(out, n.items...)

		return out
	}

	var descRaw json.RawMessage
	if cleaned.Description != "" {
		var err error
		descRaw, err = json.Marshal(cleaned.Description)
		if err != nil {
			return nil, fmt.Errorf("encode collection description: %w", err)
		}
	}

	pm := postmanCollection{
		Info: postmanInfo{
			Name:        cleaned.Name,
			Description: descRaw,
			Schema:      postmanV21Schema,
		},
		Item: buildItems(root),
	}

	for _, v := range cleaned.Variables {
		pv := postmanKV{
			Key:      v.Key,
			Value:    v.Value,
			Disabled: !v.Enabled,
		}
		if v.Secret {
			pv.Type = "secret"
		}

		pm.Variable = append(pm.Variable, pv)
	}

	out, err := json.MarshalIndent(pm, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal postman collection: %w", err)
	}

	return out, nil
}

func toPostmanItem(item CollectionItem) postmanItem {
	req := item.Request

	if req.Protocol == ProtocolJSONRPC && req.JSONRPC != nil {
		if built, err := BuildJSONRPCRequest(req); err == nil {
			req = built
		}
	}

	pmReq := &postmanRequest{
		Method: req.Method,
	}
	if pmReq.Method == "" {
		pmReq.Method = http.MethodGet
	}

	for _, h := range req.Headers {
		pmReq.Header = append(pmReq.Header, postmanKV{
			Key:      h.Key,
			Value:    h.Value,
			Disabled: !h.Enabled,
		})
	}

	pmReq.Auth = toPostmanAuth(req.Auth)

	fullRawURL := req.URL
	var pmQueries []postmanKV
	if len(req.QueryParams) > 0 {
		var pairs []string
		for _, q := range req.QueryParams {
			pmQueries = append(pmQueries, postmanKV{
				Key:      q.Key,
				Value:    q.Value,
				Disabled: !q.Enabled,
			})
			if q.Enabled && q.Key != "" {
				pairs = append(pairs, q.Key+"="+q.Value)
			}
		}

		if len(pairs) > 0 {
			sep := "?"
			if strings.Contains(fullRawURL, "?") {
				sep = "&"
			}

			fullRawURL += sep + strings.Join(pairs, "&")
		}
	}

	pmURL := postmanURL{
		Raw:   fullRawURL,
		Query: pmQueries,
	}
	if parsed, err := url.Parse(req.URL); err == nil && parsed.Host != "" {
		pmURL.Protocol = parsed.Scheme
		pmURL.Host = strings.Split(parsed.Hostname(), ".")
		pmURL.Port = parsed.Port()
		trimmedPath := strings.TrimPrefix(parsed.Path, "/")
		if trimmedPath != "" {
			pmURL.Path = strings.Split(trimmedPath, "/")
		}
	}

	if urlBytes, err := json.Marshal(pmURL); err == nil {
		pmReq.URL = urlBytes
	}

	if req.Protocol == ProtocolGraphQL && req.GraphQL != nil {
		pmReq.Method = http.MethodPost
		pmReq.Body = &postmanBody{
			Mode: "graphql",
			GraphQL: &postmanGraphQLBody{
				Query:     req.GraphQL.Query,
				Variables: req.GraphQL.Variables,
			},
		}
	} else {
		pmReq.Body = toPostmanBody(req.Body)
	}

	var descRaw json.RawMessage
	if item.Description != "" {
		if b, err := json.Marshal(item.Description); err == nil {
			descRaw = b
		}
	}

	return postmanItem{
		Name:        item.Name,
		Description: descRaw,
		Request:     pmReq,
	}
}

func toPostmanAuth(auth AuthConfig) *postmanAuth {
	switch auth.Type {
	case "", AuthNone:
		return nil
	case AuthBearer:
		return &postmanAuth{
			Type:   "bearer",
			Bearer: []postmanKV{{Key: "token", Value: auth.Token, Type: "string"}},
		}
	case AuthBasic:
		return &postmanAuth{
			Type: "basic",
			Basic: []postmanKV{
				{Key: "username", Value: auth.Username, Type: "string"},
				{Key: "password", Value: auth.Password, Type: "string"},
			},
		}
	case AuthAPIKey:
		in := "header"
		if auth.APIKeyIn == APIKeyInQuery {
			in = "query"
		}

		return &postmanAuth{
			Type: "apikey",
			APIKey: []postmanKV{
				{Key: "key", Value: auth.APIKeyName, Type: "string"},
				{Key: "value", Value: auth.APIKeyValue, Type: "string"},
				{Key: "in", Value: in, Type: "string"},
			},
		}
	default:
		return nil
	}
}

func toPostmanBody(body BodyConfig) *postmanBody {
	switch body.Mode {
	case "", BodyNone:
		return nil
	case BodyJSON:
		return &postmanBody{
			Mode: "raw",
			Raw:  body.Raw,
			Options: &postmanBodyOptions{
				Raw: &struct {
					Language string `json:"language,omitempty"`
				}{Language: "json"},
			},
		}
	case BodyText:
		return &postmanBody{
			Mode: "raw",
			Raw:  body.Raw,
			Options: &postmanBodyOptions{
				Raw: &struct {
					Language string `json:"language,omitempty"`
				}{Language: "text"},
			},
		}
	case BodyRaw:
		return &postmanBody{
			Mode: "raw",
			Raw:  body.Raw,
		}
	case BodyForm:
		list := make([]postmanKV, 0, len(body.Form))
		for _, f := range body.Form {
			list = append(list, postmanKV{Key: f.Key, Value: f.Value, Disabled: !f.Enabled})
		}

		return &postmanBody{Mode: "urlencoded", URLEncoded: list}
	case BodyMultipart:
		list := make([]postmanKV, 0, len(body.Multipart))
		for _, f := range body.Multipart {
			kv := postmanKV{Key: f.Key, Value: f.Value, Disabled: !f.Enabled, Type: "text"}
			if f.IsFile || f.FilePath != "" {
				kv.Type = "file"
				kv.Src = f.FilePath
			}

			list = append(list, kv)
		}

		return &postmanBody{Mode: "formdata", FormData: list}
	default:
		return nil
	}
}

// --- OpenAPI 3.0 / 3.1 JSON or YAML Importer ---

type openAPIDoc struct {
	OpenAPI string `yaml:"openapi"`
	Info    struct {
		Title       string `yaml:"title"`
		Description string `yaml:"description"`
	} `yaml:"info"`
	Servers []struct {
		URL string `yaml:"url"`
	} `yaml:"servers"`
	Paths      map[string]map[string]any `yaml:"paths"`
	Components struct {
		Schemas         map[string]any            `yaml:"schemas"`
		Parameters      map[string]any            `yaml:"parameters"`
		RequestBodies   map[string]any            `yaml:"requestBodies"`
		SecuritySchemes map[string]map[string]any `yaml:"securitySchemes"`
	} `yaml:"components"`
	Security []map[string][]string `yaml:"security"`
}

// ImportOpenAPI parses an OpenAPI 3.0 or 3.1 specification (JSON or YAML) into a
// Collection, grouping operations into folders by their first tag and generating
// example JSON request bodies from schemas.
func ImportOpenAPI(data []byte) (*Collection, error) {
	var doc openAPIDoc
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%w: parse OpenAPI document: %w", ErrInvalidJSON, err)
	}

	if !strings.HasPrefix(strings.TrimSpace(doc.OpenAPI), "3.") {
		return nil, fmt.Errorf("%w: expected OpenAPI 3.x version, got %q", ErrInvalidRequest, doc.OpenAPI)
	}

	baseURL := "{{base_url}}"
	var vars []EnvVar
	if len(doc.Servers) > 0 && strings.TrimSpace(doc.Servers[0].URL) != "" {
		serverURL := strings.TrimRight(strings.TrimSpace(doc.Servers[0].URL), "/")
		vars = append(vars, EnvVar{Key: "base_url", Value: serverURL, Enabled: true})
		baseURL = serverURL
	}

	defaultAuth := resolveOpenAPIAuth(doc.Security, doc.Components.SecuritySchemes)

	col := &Collection{
		Name:        doc.Info.Title,
		Description: doc.Info.Description,
		Variables:   vars,
	}
	if col.Name == "" {
		col.Name = "OpenAPI Collection"
	}

	pathKeys := make([]string, 0, len(doc.Paths))
	for p := range doc.Paths {
		pathKeys = append(pathKeys, p)
	}

	slices.Sort(pathKeys)

	httpMethods := []string{"get", "post", "put", "patch", "delete", "head", "options"}

	for _, pathKey := range pathKeys {
		pathItem := doc.Paths[pathKey]
		pathParams := asSlice(pathItem["parameters"])

		for _, m := range httpMethods {
			opAny, ok := pathItem[m]
			if !ok {
				continue
			}

			opMap := asStringMap(opAny)
			if opMap == nil {
				continue
			}

			item := buildOpenAPICollectionItem(
				&doc,
				baseURL,
				pathKey,
				strings.ToUpper(m),
				pathParams,
				opMap,
				defaultAuth,
			)
			col.Items = append(col.Items, item)
		}
	}

	return col, nil
}

func buildOpenAPICollectionItem(
	doc *openAPIDoc,
	baseURL string,
	pathKey string,
	method string,
	pathParams []any,
	op map[string]any,
	defaultAuth AuthConfig,
) CollectionItem {
	// Convert OpenAPI {id} path params into {{id}} template placeholders.
	templatedPath := convertOpenAPIPathParams(pathKey)
	fullURL := strings.TrimRight(baseURL, "/") + "/" + strings.TrimLeft(templatedPath, "/")

	name := asString(op["summary"])
	if name == "" {
		name = asString(op["operationId"])
	}

	if name == "" {
		name = method + " " + pathKey
	}

	folder := ""
	if tags := asSlice(op["tags"]); len(tags) > 0 {
		folder = asString(tags[0])
	}

	req := Request{
		Protocol: ProtocolREST,
		Method:   method,
		URL:      fullURL,
		Auth:     defaultAuth,
		Body:     BodyConfig{Mode: BodyNone},
	}

	if sec := asSlice(op["security"]); sec != nil {
		opSec := make([]map[string][]string, 0, len(sec))
		for _, entry := range sec {
			if em := asStringMap(entry); em != nil {
				row := make(map[string][]string, len(em))
				for k := range em {
					row[k] = nil
				}

				opSec = append(opSec, row)
			}
		}

		req.Auth = resolveOpenAPIAuth(opSec, doc.Components.SecuritySchemes)
	}

	allParams := make([]any, 0, len(pathParams)+len(asSlice(op["parameters"])))
	allParams = append(allParams, pathParams...)
	allParams = append(allParams, asSlice(op["parameters"])...)

	for _, rawParam := range allParams {
		pm := resolveOpenAPIRef(doc, asStringMap(rawParam), 0)
		if pm == nil {
			continue
		}

		pName := asString(pm["name"])
		if pName == "" {
			continue
		}

		pVal := openAPIParamExample(doc, pm)
		required := asBool(pm["required"])

		switch strings.ToLower(asString(pm["in"])) {
		case "query":
			req.QueryParams = append(
				req.QueryParams,
				KeyValue{Key: pName, Value: pVal, Enabled: required || pVal != ""},
			)
		case "header":
			req.Headers = append(req.Headers, KeyValue{
				Key:     pName,
				Value:   pVal,
				Enabled: required || pVal != "",
				Secret:  isSensitiveHeaderName(pName),
			})
		}
	}

	if rbMap := resolveOpenAPIRef(doc, asStringMap(op["requestBody"]), 0); rbMap != nil {
		applyOpenAPIRequestBody(doc, rbMap, &req)
	}

	return CollectionItem{
		Name:        name,
		FolderPath:  folder,
		Description: asString(op["description"]),
		Request:     req,
	}
}

func convertOpenAPIPathParams(path string) string {
	var b strings.Builder

	for i := 0; i < len(path); i++ {
		if path[i] == '{' {
			end := strings.IndexByte(path[i:], '}')
			if end > 1 {
				paramName := path[i+1 : i+end]
				b.WriteString("{{")
				b.WriteString(paramName)
				b.WriteString("}}")
				i += end

				continue
			}
		}

		b.WriteByte(path[i])
	}

	return b.String()
}

func resolveOpenAPIAuth(security []map[string][]string, schemes map[string]map[string]any) AuthConfig {
	for _, req := range security {
		for schemeName := range req {
			scheme, ok := schemes[schemeName]
			if !ok {
				continue
			}

			switch strings.ToLower(asString(scheme["type"])) {
			case "http":
				switch strings.ToLower(asString(scheme["scheme"])) {
				case "bearer":
					return AuthConfig{Type: AuthBearer, Token: templatePlaceholder("bearer_token")}
				case "basic":
					return AuthConfig{
						Type:     AuthBasic,
						Username: templatePlaceholder("username"),
						Password: templatePlaceholder("password"),
					}
				}
			case "apikey":
				in := APIKeyInHeader
				if strings.EqualFold(asString(scheme["in"]), "query") {
					in = APIKeyInQuery
				}

				return AuthConfig{
					Type:        AuthAPIKey,
					APIKeyName:  asString(scheme["name"]),
					APIKeyValue: templatePlaceholder("api_key"),
					APIKeyIn:    in,
				}
			}
		}
	}

	return AuthConfig{Type: AuthNone}
}

func applyOpenAPIRequestBody(doc *openAPIDoc, rb map[string]any, req *Request) {
	content := asStringMap(rb["content"])
	if content == nil {
		return
	}

	if jsonMedia := findMediaType(content, "application/json"); jsonMedia != nil {
		ex := extractOpenAPIMediaExample(doc, jsonMedia)
		if ex == nil {
			ex = map[string]any{}
		}

		raw, err := json.MarshalIndent(ex, "", "  ")
		if err == nil {
			req.Body = BodyConfig{
				Mode:        BodyJSON,
				Raw:         string(raw),
				ContentType: "application/json",
			}
		}

		return
	}

	if formMedia := findMediaType(content, "application/x-www-form-urlencoded"); formMedia != nil {
		ex := asStringMap(extractOpenAPIMediaExample(doc, formMedia))
		var fields []KeyValue
		for k, v := range ex {
			fields = append(fields, KeyValue{Key: k, Value: fmt.Sprint(v), Enabled: true})
		}

		slices.SortFunc(fields, func(a, b KeyValue) int {
			return strings.Compare(a.Key, b.Key)
		})

		req.Body = BodyConfig{Mode: BodyForm, Form: fields}

		return
	}

	if mpMedia := findMediaType(content, "multipart/form-data"); mpMedia != nil {
		schema := resolveOpenAPIRef(doc, asStringMap(mpMedia["schema"]), 0)
		props := asStringMap(schema["properties"])
		var fields []MultipartField
		for k, propAny := range props {
			pm := resolveOpenAPIRef(doc, asStringMap(propAny), 0)
			f := MultipartField{Key: k, Enabled: true}
			if asString(pm["format"]) == "binary" {
				f.IsFile = true
			} else {
				f.Value = fmt.Sprint(generateSchemaExample(doc, pm, 0, nil))
			}

			fields = append(fields, f)
		}

		slices.SortFunc(fields, func(a, b MultipartField) int {
			return strings.Compare(a.Key, b.Key)
		})

		req.Body = BodyConfig{Mode: BodyMultipart, Multipart: fields}
	}
}

func findMediaType(content map[string]any, target string) map[string]any {
	if v, ok := content[target]; ok {
		return asStringMap(v)
	}

	for k, v := range content {
		if strings.HasPrefix(strings.ToLower(k), target) ||
			strings.Contains(strings.ToLower(k), "+json") && target == "application/json" {
			return asStringMap(v)
		}
	}

	return nil
}

func extractOpenAPIMediaExample(doc *openAPIDoc, media map[string]any) any {
	if ex, ok := media["example"]; ok && ex != nil {
		return normalizeYAMLValue(ex)
	}

	if examples := asStringMap(media["examples"]); len(examples) > 0 {
		keys := make([]string, 0, len(examples))
		for k := range examples {
			keys = append(keys, k)
		}

		slices.Sort(keys)

		if first := asStringMap(examples[keys[0]]); first != nil {
			if val, ok := first["value"]; ok {
				return normalizeYAMLValue(val)
			}
		}
	}

	schema := asStringMap(media["schema"])
	if schema != nil {
		return generateSchemaExample(doc, schema, 0, map[string]bool{})
	}

	return nil
}

func openAPIParamExample(doc *openAPIDoc, pm map[string]any) string {
	if ex, ok := pm["example"]; ok && ex != nil {
		return fmt.Sprint(ex)
	}

	if schema := asStringMap(pm["schema"]); schema != nil {
		val := generateSchemaExample(doc, schema, 0, map[string]bool{})
		if val != nil {
			return fmt.Sprint(val)
		}
	}

	return ""
}

func resolveOpenAPIRef(doc *openAPIDoc, obj map[string]any, depth int) map[string]any {
	if obj == nil || depth > 12 {
		return obj
	}

	ref := asString(obj["$ref"])
	if ref == "" {
		return obj
	}

	var target any
	switch {
	case strings.HasPrefix(ref, "#/components/schemas/"):
		name := strings.TrimPrefix(ref, "#/components/schemas/")
		target = doc.Components.Schemas[name]
	case strings.HasPrefix(ref, "#/components/parameters/"):
		name := strings.TrimPrefix(ref, "#/components/parameters/")
		target = doc.Components.Parameters[name]
	case strings.HasPrefix(ref, "#/components/requestBodies/"):
		name := strings.TrimPrefix(ref, "#/components/requestBodies/")
		target = doc.Components.RequestBodies[name]
	default:
		return obj
	}

	resolved := asStringMap(target)
	if resolved == nil {
		return obj
	}

	return resolveOpenAPIRef(doc, resolved, depth+1)
}

func generateSchemaExample(doc *openAPIDoc, schema map[string]any, depth int, visited map[string]bool) any {
	if schema == nil || depth > 8 {
		return nil
	}

	if ref := asString(schema["$ref"]); ref != "" {
		if visited != nil && visited[ref] {
			return map[string]any{}
		}

		nextVisited := make(map[string]bool, len(visited)+1)
		maps.Copy(nextVisited, visited)

		nextVisited[ref] = true
		resolved := resolveOpenAPIRef(doc, schema, 0)

		return generateSchemaExample(doc, resolved, depth+1, nextVisited)
	}

	if ex, ok := schema["example"]; ok && ex != nil {
		return normalizeYAMLValue(ex)
	}

	if examples := asSlice(schema["examples"]); len(examples) > 0 {
		return normalizeYAMLValue(examples[0])
	}

	if def, ok := schema["default"]; ok && def != nil {
		return normalizeYAMLValue(def)
	}

	if enumVals := asSlice(schema["enum"]); len(enumVals) > 0 {
		return normalizeYAMLValue(enumVals[0])
	}

	if allOf := asSlice(schema["allOf"]); len(allOf) > 0 {
		merged := map[string]any{}
		for _, sub := range allOf {
			if m := asStringMap(generateSchemaExample(doc, asStringMap(sub), depth+1, visited)); m != nil {
				maps.Copy(merged, m)
			}
		}

		return merged
	}

	if oneOf := asSlice(schema["oneOf"]); len(oneOf) > 0 {
		return generateSchemaExample(doc, asStringMap(oneOf[0]), depth+1, visited)
	}

	if anyOf := asSlice(schema["anyOf"]); len(anyOf) > 0 {
		return generateSchemaExample(doc, asStringMap(anyOf[0]), depth+1, visited)
	}

	schemaType := openAPISchemaType(schema)
	if schemaType == "" && schema["properties"] != nil {
		schemaType = "object"
	}

	switch schemaType {
	case "object":
		props := asStringMap(schema["properties"])
		obj := make(map[string]any, len(props))
		for k, propVal := range props {
			obj[k] = generateSchemaExample(doc, asStringMap(propVal), depth+1, visited)
		}

		return obj
	case "array":
		items := asStringMap(schema["items"])
		if items == nil {
			return []any{}
		}

		return []any{generateSchemaExample(doc, items, depth+1, visited)}
	case "string":
		return exampleStringByFormat(asString(schema["format"]))
	case "integer":
		return 0
	case "number":
		return 0.0
	case "boolean":
		return false
	default:
		return nil
	}
}

func openAPISchemaType(schema map[string]any) string {
	switch t := schema["type"].(type) {
	case string:
		return t
	case []any:
		// OpenAPI 3.1 allows type arrays like ["string", "null"].
		for _, entry := range t {
			if s, ok := entry.(string); ok && s != "null" {
				return s
			}
		}
	}

	return ""
}

func exampleStringByFormat(format string) string {
	switch strings.ToLower(format) {
	case "email":
		return "user@example.com"
	case "uri", "url":
		return "https://example.com"
	case "uuid":
		return "00000000-0000-4000-8000-000000000000"
	case "date":
		return "2026-01-01"
	case "date-time":
		return "2026-01-01T00:00:00Z"
	default:
		return "string"
	}
}

func normalizeYAMLValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = normalizeYAMLValue(item)
		}

		return out
	case map[any]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[fmt.Sprint(k)] = normalizeYAMLValue(item)
		}

		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = normalizeYAMLValue(item)
		}

		return out
	default:
		return val
	}
}

func asStringMap(v any) map[string]any {
	switch m := v.(type) {
	case map[string]any:
		return m
	case map[any]any:
		out := make(map[string]any, len(m))
		for k, val := range m {
			out[fmt.Sprint(k)] = val
		}

		return out
	default:
		return nil
	}
}

func asSlice(v any) []any {
	s, _ := v.([]any)
	return s
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func asBool(v any) bool {
	b, _ := v.(bool)
	return b
}

func templatePlaceholder(name string) string {
	return "{{" + name + "}}"
}
