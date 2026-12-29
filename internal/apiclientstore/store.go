package apiclientstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/AlexGalhardo/vukem/crypt"
	"github.com/AlexGalhardo/vukem/database"
	"github.com/AlexGalhardo/vukem/orm"
	"github.com/AlexGalhardo/vukem/ulid"
)

// ErrNotFound is returned when a requested resource does not exist or belongs
// to another user.
var ErrNotFound = orm.ErrNotFound

const (
	// DefaultHistoryLimit is the maximum number of history rows retained per user.
	DefaultHistoryLimit = 200

	sealedEnvelopeKey = "__enc"
	redactedValue     = "[REDACTED]"
)

// Options configures a Store. DB and IDs are required.
type Options struct {
	DB           *database.DB
	IDs          *ulid.Generator
	Crypt        *crypt.Encrypter
	HistoryLimit int
	Now          func() time.Time
}

// Store manages API Client persistence across SQLite and PostgreSQL.
type Store struct {
	db           *database.DB
	ids          *ulid.Generator
	crypt        *crypt.Encrypter
	historyLimit int
	now          func() time.Time
}

// New constructs a validated Store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errors.New("apiclientstore: database is required")
	}

	if o.IDs == nil {
		return nil, errors.New("apiclientstore: id generator is required")
	}

	limit := o.HistoryLimit
	if limit <= 0 {
		limit = DefaultHistoryLimit
	}

	nowFn := o.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	return &Store{
		db:           o.DB,
		ids:          o.IDs,
		crypt:        o.Crypt,
		historyLimit: limit,
		now:          nowFn,
	}, nil
}

// --- Collections ---

// CreateCollection inserts a new collection for userID.
func (s *Store) CreateCollection(
	ctx context.Context,
	userID, name, description string,
	sortOrder int,
) (Collection, error) {
	name = strings.TrimSpace(name)
	if userID == "" || name == "" {
		return Collection{}, errors.New("apiclientstore: user_id and collection name are required")
	}

	now := s.now().UTC()
	c := Collection{
		ID:          s.ids.New(),
		UserID:      userID,
		Name:        name,
		Description: strings.TrimSpace(description),
		SortOrder:   sortOrder,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := orm.Create(ctx, s.db, &c); err != nil {
		return Collection{}, fmt.Errorf("apiclientstore: create collection: %w", err)
	}

	return c, nil
}

// ListCollections returns all collections owned by userID ordered by sort_order, created_at.
func (s *Store) ListCollections(ctx context.Context, userID string) ([]Collection, error) {
	rows, err := orm.QueryOf[Collection](s.db).
		Where("user_id", userID).
		OrderBy("sort_order", orm.Asc).
		OrderBy("created_at", orm.Asc).
		Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("apiclientstore: list collections: %w", err)
	}

	return rows, nil
}

// UpdateCollection updates a collection's name, description, and sort order.
func (s *Store) UpdateCollection(
	ctx context.Context,
	userID, id, name, description string,
	sortOrder int,
) (Collection, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Collection{}, errors.New("apiclientstore: collection name is required")
	}

	now := s.now().UTC()
	n, err := orm.QueryOf[Collection](s.db).
		Where("id", id).
		Where("user_id", userID).
		Update(ctx, orm.Set{
			"name":        name,
			"description": strings.TrimSpace(description),
			"sort_order":  sortOrder,
			"updated_at":  now,
		})
	if err != nil {
		return Collection{}, fmt.Errorf("apiclientstore: update collection: %w", err)
	}

	if n == 0 {
		return Collection{}, ErrNotFound
	}

	c, err := orm.QueryOf[Collection](s.db).Where("id", id).Where("user_id", userID).First(ctx)
	if err != nil {
		return Collection{}, err
	}

	return c, nil
}

// DeleteCollection removes a collection and its saved requests for userID.
func (s *Store) DeleteCollection(ctx context.Context, userID, id string) error {
	return s.db.Tx(ctx, func(tx *database.Tx) error {
		if _, err := orm.QueryOf[SavedRequest](tx).
			Where("user_id", userID).
			Where("collection_id", id).
			Delete(ctx); err != nil {
			return fmt.Errorf("apiclientstore: delete collection requests: %w", err)
		}

		n, err := orm.QueryOf[Collection](tx).
			Where("id", id).
			Where("user_id", userID).
			Delete(ctx)
		if err != nil {
			return fmt.Errorf("apiclientstore: delete collection: %w", err)
		}

		if n == 0 {
			return ErrNotFound
		}

		return nil
	})
}

// --- Saved Requests ---

func requestConfigAD(userID, requestID string) []byte {
	return []byte("api_requests.config_json:" + userID + ":" + requestID)
}

func envVarAD(userID, envID, key string) []byte {
	return []byte("api_environments.vars_json:" + userID + ":" + envID + ":" + key)
}

// SaveRequest creates (when req.ID == "") or updates a saved request.
// When Config contains auth secrets or sensitive headers, config_json is sealed at rest.
func (s *Store) SaveRequest(ctx context.Context, req SavedRequest) (SavedRequest, error) {
	req.Name = strings.TrimSpace(req.Name)
	if req.UserID == "" || req.CollectionID == "" || req.Name == "" {
		return SavedRequest{}, errors.New("apiclientstore: user_id, collection_id, and name are required")
	}

	if req.Protocol == "" {
		req.Protocol = "rest"
	}

	if req.Method == "" {
		req.Method = "GET"
	}

	cfg := req.Config
	if len(cfg) == 0 {
		cfg = json.RawMessage("{}")
	}

	now := s.now().UTC()
	creating := req.ID == ""
	if creating {
		req.ID = s.ids.New()
		req.CreatedAt = now
	}

	req.UpdatedAt = now

	storedCfg, err := s.encodeRequestConfig(req.UserID, req.ID, cfg)
	if err != nil {
		return SavedRequest{}, err
	}

	req.ConfigJSON = storedCfg
	req.Config = cfg

	if creating {
		if err := orm.Create(ctx, s.db, &req); err != nil {
			return SavedRequest{}, fmt.Errorf("apiclientstore: create request: %w", err)
		}

		return req, nil
	}

	n, err := orm.QueryOf[SavedRequest](s.db).
		Where("id", req.ID).
		Where("user_id", req.UserID).
		Update(ctx, orm.Set{
			"collection_id": req.CollectionID,
			"folder_path":   req.FolderPath,
			"name":          req.Name,
			"protocol":      req.Protocol,
			"method":        req.Method,
			"url":           req.URL,
			"config_json":   req.ConfigJSON,
			"sort_order":    req.SortOrder,
			"updated_at":    req.UpdatedAt,
		})
	if err != nil {
		return SavedRequest{}, fmt.Errorf("apiclientstore: update request: %w", err)
	}

	if n == 0 {
		return SavedRequest{}, ErrNotFound
	}

	return req, nil
}

// ListRequests returns saved requests for a user (optionally filtered by collectionID).
func (s *Store) ListRequests(ctx context.Context, userID, collectionID string) ([]SavedRequest, error) {
	q := orm.QueryOf[SavedRequest](s.db).Where("user_id", userID)
	if collectionID != "" {
		q = q.Where("collection_id", collectionID)
	}

	rows, err := q.OrderBy("sort_order", orm.Asc).OrderBy("created_at", orm.Asc).Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("apiclientstore: list requests: %w", err)
	}

	for i := range rows {
		decoded, err := s.decodeRequestConfig(userID, rows[i].ID, rows[i].ConfigJSON)
		if err != nil {
			return nil, err
		}

		rows[i].Config = decoded
	}

	return rows, nil
}

// DeleteRequest removes one saved request owned by userID.
func (s *Store) DeleteRequest(ctx context.Context, userID, id string) error {
	n, err := orm.QueryOf[SavedRequest](s.db).
		Where("id", id).
		Where("user_id", userID).
		Delete(ctx)
	if err != nil {
		return fmt.Errorf("apiclientstore: delete request: %w", err)
	}

	if n == 0 {
		return ErrNotFound
	}

	return nil
}

func (s *Store) encodeRequestConfig(userID, reqID string, raw json.RawMessage) (string, error) {
	if !configCarriesSecret(raw) {
		return string(raw), nil
	}

	if s.crypt == nil {
		return "", fmt.Errorf("apiclientstore: seal request config: %w", crypt.ErrNoKey)
	}

	token := s.crypt.Seal(raw, requestConfigAD(userID, reqID))
	env, err := json.Marshal(map[string]string{sealedEnvelopeKey: token})
	if err != nil {
		return "", fmt.Errorf("apiclientstore: marshal sealed config: %w", err)
	}

	return string(env), nil
}

func (s *Store) decodeRequestConfig(userID, reqID, stored string) (json.RawMessage, error) {
	if strings.TrimSpace(stored) == "" {
		return json.RawMessage("{}"), nil
	}

	var envelope map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stored), &envelope); err == nil && len(envelope) == 1 {
		if rawToken, ok := envelope[sealedEnvelopeKey]; ok {
			var token string
			if err := json.Unmarshal(rawToken, &token); err != nil || token == "" {
				return nil, fmt.Errorf("apiclientstore: malformed sealed request config for %s", reqID)
			}

			if s.crypt == nil {
				return nil, fmt.Errorf("apiclientstore: open request config for %s: %w", reqID, crypt.ErrNoKey)
			}

			plain, err := s.crypt.Open(token, requestConfigAD(userID, reqID))
			if err != nil {
				return nil, fmt.Errorf("apiclientstore: decrypt request config for %s: %w", reqID, err)
			}

			return json.RawMessage(plain), nil
		}
	}

	return json.RawMessage(stored), nil
}

func configCarriesSecret(raw json.RawMessage) bool {
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return false
	}

	if auth, ok := doc["auth"].(map[string]any); ok {
		for _, k := range []string{"token", "password", "api_key", "value"} {
			if s, ok := auth[k].(string); ok && strings.TrimSpace(s) != "" {
				return true
			}
		}
	}

	if headers, ok := doc["headers"].([]any); ok {
		for _, h := range headers {
			if m, ok := h.(map[string]any); ok {
				if key, ok := m["key"].(string); ok && isSensitiveHeader(key) {
					if val, ok := m["value"].(string); ok && strings.TrimSpace(val) != "" {
						return true
					}
				}
			}
		}
	}

	return false
}

// --- Environments ---

// SaveEnvironment creates or updates an environment, encrypting every secret:true
// variable via crypt.Encrypter before persistence.
func (s *Store) SaveEnvironment(ctx context.Context, env Environment) (Environment, error) {
	env.Name = strings.TrimSpace(env.Name)
	if env.UserID == "" || env.Name == "" {
		return Environment{}, errors.New("apiclientstore: user_id and environment name are required")
	}

	now := s.now().UTC()
	creating := env.ID == ""
	if creating {
		env.ID = s.ids.New()
		env.CreatedAt = now
	}

	env.UpdatedAt = now

	encodedVars, err := s.sealEnvVars(env.UserID, env.ID, env.Vars)
	if err != nil {
		return Environment{}, err
	}

	env.VarsJSON = encodedVars

	err = s.db.Tx(ctx, func(tx *database.Tx) error {
		if env.IsActive {
			if _, err := orm.QueryOf[Environment](tx).
				Where("user_id", env.UserID).
				Update(ctx, orm.Set{"is_active": false, "updated_at": now}); err != nil {
				return fmt.Errorf("apiclientstore: deactivate environments: %w", err)
			}
		}

		if creating {
			if err := orm.Create(ctx, tx, &env); err != nil {
				return fmt.Errorf("apiclientstore: create environment: %w", err)
			}

			return nil
		}

		n, err := orm.QueryOf[Environment](tx).
			Where("id", env.ID).
			Where("user_id", env.UserID).
			Update(ctx, orm.Set{
				"name":       env.Name,
				"is_active":  env.IsActive,
				"vars_json":  env.VarsJSON,
				"updated_at": env.UpdatedAt,
			})
		if err != nil {
			return fmt.Errorf("apiclientstore: update environment: %w", err)
		}

		if n == 0 {
			return ErrNotFound
		}

		return nil
	})
	if err != nil {
		return Environment{}, err
	}

	return env, nil
}

// ListEnvironments returns all environments owned by userID with secret
// variables decrypted for runtime execution (call MaskSecrets before rendering
// untrusted UI or exporting).
func (s *Store) ListEnvironments(ctx context.Context, userID string) ([]Environment, error) {
	rows, err := orm.QueryOf[Environment](s.db).
		Where("user_id", userID).
		OrderBy("created_at", orm.Asc).
		Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("apiclientstore: list environments: %w", err)
	}

	for i := range rows {
		vars, err := s.openEnvVars(userID, rows[i].ID, rows[i].VarsJSON)
		if err != nil {
			return nil, err
		}

		rows[i].Vars = vars
	}

	return rows, nil
}

// SetActiveEnvironment marks exactly one environment active for userID (or
// clears all active environments when id == "").
func (s *Store) SetActiveEnvironment(ctx context.Context, userID, id string) error {
	now := s.now().UTC()

	return s.db.Tx(ctx, func(tx *database.Tx) error {
		if _, err := orm.QueryOf[Environment](tx).
			Where("user_id", userID).
			Update(ctx, orm.Set{"is_active": false, "updated_at": now}); err != nil {
			return fmt.Errorf("apiclientstore: clear active environment: %w", err)
		}

		if id == "" {
			return nil
		}

		n, err := orm.QueryOf[Environment](tx).
			Where("id", id).
			Where("user_id", userID).
			Update(ctx, orm.Set{"is_active": true, "updated_at": now})
		if err != nil {
			return fmt.Errorf("apiclientstore: activate environment: %w", err)
		}

		if n == 0 {
			return ErrNotFound
		}

		return nil
	})
}

// DeleteEnvironment deletes an environment owned by userID.
func (s *Store) DeleteEnvironment(ctx context.Context, userID, id string) error {
	n, err := orm.QueryOf[Environment](s.db).
		Where("id", id).
		Where("user_id", userID).
		Delete(ctx)
	if err != nil {
		return fmt.Errorf("apiclientstore: delete environment: %w", err)
	}

	if n == 0 {
		return ErrNotFound
	}

	return nil
}

// MaskEnvVars returns a copy of vars with all secret values replaced by "".
func MaskEnvVars(vars []EnvVar) []EnvVar {
	out := make([]EnvVar, len(vars))
	for i, v := range vars {
		v.SealedVal = ""
		if v.Secret {
			v.Value = ""
		}

		out[i] = v
	}

	return out
}

func (s *Store) sealEnvVars(userID, envID string, vars []EnvVar) (string, error) {
	stored := make([]EnvVar, 0, len(vars))
	for _, v := range vars {
		item := EnvVar{
			Key:     strings.TrimSpace(v.Key),
			Enabled: v.Enabled,
			Secret:  v.Secret,
		}

		if item.Secret && v.Value != "" {
			if s.crypt == nil {
				return "", fmt.Errorf("apiclientstore: seal secret env var %q: %w", item.Key, crypt.ErrNoKey)
			}

			item.SealedVal = s.crypt.Seal([]byte(v.Value), envVarAD(userID, envID, item.Key))
			item.Value = ""
		} else {
			item.Value = v.Value
			item.SealedVal = ""
		}

		stored = append(stored, item)
	}

	b, err := json.Marshal(stored)
	if err != nil {
		return "", fmt.Errorf("apiclientstore: marshal env vars: %w", err)
	}

	return string(b), nil
}

func (s *Store) openEnvVars(userID, envID, raw string) ([]EnvVar, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}

	var stored []EnvVar
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return nil, fmt.Errorf("apiclientstore: decode env vars: %w", err)
	}

	out := make([]EnvVar, 0, len(stored))
	for _, v := range stored {
		if v.Secret && v.SealedVal != "" {
			if s.crypt == nil {
				return nil, fmt.Errorf("apiclientstore: decrypt env var %q: %w", v.Key, crypt.ErrNoKey)
			}

			plain, err := s.crypt.Open(v.SealedVal, envVarAD(userID, envID, v.Key))
			if err != nil {
				return nil, fmt.Errorf("apiclientstore: decrypt env var %q: %w", v.Key, err)
			}

			v.Value = string(plain)
			v.SealedVal = ""
		}

		out = append(out, v)
	}

	return out, nil
}

// --- History ---

// RecordHistory appends a scrubbed history entry for userID and prunes entries
// beyond the configured per-user cap. secretValues are scrubbed from both the
// URL and request snapshot before storage.
func (s *Store) RecordHistory(ctx context.Context, entry HistoryEntry, secretValues []string) (HistoryEntry, error) {
	if entry.UserID == "" {
		return HistoryEntry{}, errors.New("apiclientstore: user_id is required")
	}

	if entry.Protocol == "" {
		entry.Protocol = "rest"
	}

	if entry.ActorKind == "" {
		entry.ActorKind = "human"
	}

	entry.ID = s.ids.New()
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = s.now().UTC()
	}

	entry.URL = scrubURLSecrets(entry.URL, secretValues)
	scrubbedSnap := scrubSnapshotJSON(entry.RequestSnapshot, secretValues)
	entry.RequestSnapshotJSON = string(scrubbedSnap)
	entry.RequestSnapshot = scrubbedSnap

	if err := orm.Create(ctx, s.db, &entry); err != nil {
		return HistoryEntry{}, fmt.Errorf("apiclientstore: record history: %w", err)
	}

	if err := s.pruneHistory(ctx, entry.UserID); err != nil {
		return entry, err
	}

	return entry, nil
}

// ListHistory returns recent history entries for userID, newest first.
func (s *Store) ListHistory(ctx context.Context, userID string, limit int) ([]HistoryEntry, error) {
	if limit <= 0 || limit > s.historyLimit {
		limit = s.historyLimit
	}

	rows, err := orm.QueryOf[HistoryEntry](s.db).
		Where("user_id", userID).
		OrderBy("created_at", orm.Desc).
		OrderBy("id", orm.Desc).
		Limit(limit).
		Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("apiclientstore: list history: %w", err)
	}

	for i := range rows {
		rows[i].RequestSnapshot = json.RawMessage(rows[i].RequestSnapshotJSON)
	}

	return rows, nil
}

// ClearHistory deletes all API Client history rows for userID.
func (s *Store) ClearHistory(ctx context.Context, userID string) error {
	if _, err := orm.QueryOf[HistoryEntry](s.db).
		Where("user_id", userID).
		Delete(ctx); err != nil {
		return fmt.Errorf("apiclientstore: clear history: %w", err)
	}

	return nil
}

func (s *Store) pruneHistory(ctx context.Context, userID string) error {
	rows, err := orm.QueryOf[HistoryEntry](s.db).
		Where("user_id", userID).
		OrderBy("created_at", orm.Desc).
		OrderBy("id", orm.Desc).
		Get(ctx)
	if err != nil {
		return fmt.Errorf("apiclientstore: scan history for prune: %w", err)
	}

	if len(rows) <= s.historyLimit {
		return nil
	}

	stale := make([]any, 0, len(rows)-s.historyLimit)
	for i := s.historyLimit; i < len(rows); i++ {
		stale = append(stale, rows[i].ID)
	}

	if _, err := orm.QueryOf[HistoryEntry](s.db).
		Where("user_id", userID).
		WhereIn("id", stale...).
		Delete(ctx); err != nil {
		return fmt.Errorf("apiclientstore: prune history: %w", err)
	}

	return nil
}

func isSensitiveHeader(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "authorization", "proxy-authorization", "cookie", "set-cookie", "x-api-key", "api-key", "x-auth-token":
		return true
	default:
		return false
	}
}

func scrubURLSecrets(rawURL string, secrets []string) string {
	out := rawURL
	if u, err := url.Parse(out); err == nil {
		if u.User != nil {
			u.User = url.UserPassword(redactedValue, redactedValue)
		}

		q := u.Query()
		for k := range q {
			lk := strings.ToLower(k)
			if strings.Contains(lk, "token") || strings.Contains(lk, "key") ||
				strings.Contains(lk, "secret") || strings.Contains(lk, "pass") {
				q.Set(k, redactedValue)
			}
		}

		u.RawQuery = q.Encode()
		out = u.String()
	}

	return replaceSecrets(out, secrets)
}

func scrubSnapshotJSON(raw json.RawMessage, secrets []string) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("{}")
	}

	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return json.RawMessage("{}")
	}

	scrubValue(doc, secrets)

	b, err := json.Marshal(doc)
	if err != nil {
		return json.RawMessage("{}")
	}

	return json.RawMessage(replaceSecrets(string(b), secrets))
}

func scrubValue(v any, secrets []string) any {
	switch x := v.(type) {
	case map[string]any:
		// Redact KeyValue header/param maps.
		if key, ok := x["key"].(string); ok && isSensitiveHeader(key) {
			if _, hasVal := x["value"]; hasVal {
				x["value"] = redactedValue
			}
		}

		for k, val := range x {
			lk := strings.ToLower(k)
			if lk == "authorization" || lk == "cookie" || lk == "password" ||
				lk == "token" || lk == "api_key" || lk == "secret" || lk == "bearer" {
				if s, ok := val.(string); ok && s != "" {
					x[k] = redactedValue
					continue
				}
			}

			if lk == "auth" {
				if m, ok := val.(map[string]any); ok {
					for ak, av := range m {
						if ak != "type" && ak != "header_name" && ak != "in" {
							if s, ok := av.(string); ok && s != "" {
								m[ak] = redactedValue
							}
						}
					}
					continue
				}
			}

			x[k] = scrubValue(val, secrets)
		}

		return x
	case []any:
		for i := range x {
			x[i] = scrubValue(x[i], secrets)
		}

		return x
	case string:
		return replaceSecrets(x, secrets)
	default:
		return v
	}
}

func replaceSecrets(s string, secrets []string) string {
	for _, sec := range secrets {
		if len(sec) >= 3 {
			s = strings.ReplaceAll(s, sec, redactedValue)
		}
	}

	return s
}
