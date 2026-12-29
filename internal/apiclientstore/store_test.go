package apiclientstore_test

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/AlexGalhardo/vukem/crypt"
	"github.com/AlexGalhardo/vukem/database"
	"github.com/AlexGalhardo/vukem/schema"
	"github.com/AlexGalhardo/vukem/ulid"

	"github.com/AlexGalhardo/toolsusy/database/migrations"
	"github.com/AlexGalhardo/toolsusy/internal/apiclientstore"
)

func openTestStore(t *testing.T, withCrypt bool, historyLimit int) (*apiclientstore.Store, *database.DB) {
	t.Helper()

	db, err := database.Open(t.Context(), "sqlite::memory:")
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}

	t.Cleanup(func() { _ = db.Close() })

	mig, err := schema.NewMigrator(db, migrations.All())
	if err != nil {
		t.Fatalf("NewMigrator: %v", err)
	}

	if _, err := mig.Up(t.Context()); err != nil {
		t.Fatalf("mig.Up: %v", err)
	}

	var enc *crypt.Encrypter
	if withCrypt {
		key := make([]byte, crypt.KeySize)
		if _, err := rand.Read(key); err != nil {
			t.Fatalf("rand.Read: %v", err)
		}

		enc, err = crypt.New(key)
		if err != nil {
			t.Fatalf("crypt.New: %v", err)
		}
	}

	store, err := apiclientstore.New(apiclientstore.Options{
		DB:           db,
		IDs:          ulid.NewGenerator(),
		Crypt:        enc,
		HistoryLimit: historyLimit,
	})
	if err != nil {
		t.Fatalf("apiclientstore.New: %v", err)
	}

	return store, db
}

func TestCollectionsAndEncryptedRequests(t *testing.T) {
	t.Parallel()

	store, db := openTestStore(t, true, 50)
	ctx := t.Context()

	col, err := store.CreateCollection(ctx, "user-1", "Billing API", "Invoices and customers", 1)
	if err != nil {
		t.Fatalf("CreateCollection: %v", err)
	}

	const bearerSecret = "sk_live_super_secret_bearer_token_9988"

	reqCfg := json.RawMessage(
		`{"auth":{"type":"bearer","token":"` + bearerSecret + `"},"headers":[{"key":"Accept","value":"application/json"}]}`,
	)
	saved, err := store.SaveRequest(ctx, apiclientstore.SavedRequest{
		UserID:       "user-1",
		CollectionID: col.ID,
		FolderPath:   "Invoices",
		Name:         "Create invoice",
		Protocol:     "rest",
		Method:       "POST",
		URL:          "{{base_url}}/v1/invoices",
		Config:       reqCfg,
	})
	if err != nil {
		t.Fatalf("SaveRequest: %v", err)
	}

	// Verify raw SQLite row does NOT contain the plaintext bearer token.
	var rawConfig string
	if err := db.SQL().
		QueryRowContext(ctx, "SELECT config_json FROM api_requests WHERE id = ?", saved.ID).
		Scan(&rawConfig); err != nil {
		t.Fatalf("query raw config_json: %v", err)
	}

	if strings.Contains(rawConfig, bearerSecret) {
		t.Fatalf("plaintext bearer token leaked into api_requests.config_json: %s", rawConfig)
	}

	if !strings.Contains(rawConfig, "__enc") {
		t.Fatalf("expected sealed __enc envelope in api_requests.config_json, got: %s", rawConfig)
	}

	// Round-trip read decrypts cleanly for owner and isolates other users.
	list, err := store.ListRequests(ctx, "user-1", col.ID)
	if err != nil {
		t.Fatalf("ListRequests: %v", err)
	}

	if len(list) != 1 || !strings.Contains(string(list[0].Config), bearerSecret) {
		t.Fatalf("decrypted request config mismatch: %+v", list)
	}

	otherList, err := store.ListRequests(ctx, "user-2", col.ID)
	if err != nil {
		t.Fatalf("ListRequests other user: %v", err)
	}

	if len(otherList) != 0 {
		t.Fatalf("other user saw %d requests, want 0", len(otherList))
	}

	// Deleting collection cascades to saved requests.
	if err := store.DeleteCollection(ctx, "user-1", col.ID); err != nil {
		t.Fatalf("DeleteCollection: %v", err)
	}

	afterDel, err := store.ListRequests(ctx, "user-1", col.ID)
	if err != nil {
		t.Fatalf("ListRequests after delete: %v", err)
	}

	if len(afterDel) != 0 {
		t.Fatalf("expected 0 requests after DeleteCollection, got %d", len(afterDel))
	}
}

func TestEnvironmentsEncryptSecretsAtRestAndFailClosed(t *testing.T) {
	t.Parallel()

	store, db := openTestStore(t, true, 50)
	ctx := t.Context()

	const apiSecret = "vk_live_env_secret_value_123456"

	env, err := store.SaveEnvironment(ctx, apiclientstore.Environment{
		UserID:   "user-1",
		Name:     "Staging",
		IsActive: true,
		Vars: []apiclientstore.EnvVar{
			{Key: "base_url", Value: "https://staging.acme.dev", Secret: false, Enabled: true},
			{Key: "api_token", Value: apiSecret, Secret: true, Enabled: true},
		},
	})
	if err != nil {
		t.Fatalf("SaveEnvironment: %v", err)
	}

	var rawVars string
	if err := db.SQL().
		QueryRowContext(ctx, "SELECT vars_json FROM api_environments WHERE id = ?", env.ID).
		Scan(&rawVars); err != nil {
		t.Fatalf("query raw vars_json: %v", err)
	}

	if strings.Contains(rawVars, apiSecret) {
		t.Fatalf("plaintext secret leaked into api_environments.vars_json: %s", rawVars)
	}

	envs, err := store.ListEnvironments(ctx, "user-1")
	if err != nil {
		t.Fatalf("ListEnvironments: %v", err)
	}

	if len(envs) != 1 || len(envs[0].Vars) != 2 {
		t.Fatalf("unexpected envs: %+v", envs)
	}

	if envs[0].Vars[1].Value != apiSecret {
		t.Fatalf("decrypted secret = %q, want %q", envs[0].Vars[1].Value, apiSecret)
	}

	masked := apiclientstore.MaskEnvVars(envs[0].Vars)
	if masked[1].Value != "" || masked[0].Value != "https://staging.acme.dev" {
		t.Fatalf("MaskEnvVars failed: %+v", masked)
	}

	// Fail closed without encrypter when saving a secret variable.
	noCryptStore, _ := openTestStore(t, false, 50)
	_, err = noCryptStore.SaveEnvironment(ctx, apiclientstore.Environment{
		UserID: "user-1",
		Name:   "Prod",
		Vars:   []apiclientstore.EnvVar{{Key: "token", Value: apiSecret, Secret: true, Enabled: true}},
	})
	if !errors.Is(err, crypt.ErrNoKey) {
		t.Fatalf("SaveEnvironment without Crypt = %v, want crypt.ErrNoKey", err)
	}
}

func TestHistoryScrubsSecretsAndPrunesCap(t *testing.T) {
	t.Parallel()

	store, db := openTestStore(t, true, 3)
	ctx := t.Context()

	const (
		bearerToken = "Bearer_TOP_SECRET_99999"
		envSecret   = "secret_env_val_77777"
	)

	baseTime := time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC)

	for i := range 5 {
		snap := json.RawMessage(fmt.Sprintf(
			`{"headers":[{"key":"Authorization","value":"Bearer %s"},{"key":"X-Custom","value":"%s"}],"auth":{"type":"bearer","token":"%s"}}`,
			bearerToken,
			envSecret,
			bearerToken,
		))
		_, err := store.RecordHistory(ctx, apiclientstore.HistoryEntry{
			UserID:          "user-1",
			Protocol:        "rest",
			Method:          "POST",
			URL:             fmt.Sprintf("https://user:pw@api.acme.dev/v1/item/%d?api_key=%s", i, envSecret),
			ActorKind:       "human",
			ActorLabel:      "Desktop",
			StatusCode:      200,
			DurationMS:      120,
			BytesOut:        512,
			RequestSnapshot: snap,
			CreatedAt:       baseTime.Add(time.Duration(i) * time.Second),
		}, []string{bearerToken, envSecret})
		if err != nil {
			t.Fatalf("RecordHistory[%d]: %v", i, err)
		}
	}

	entries, err := store.ListHistory(ctx, "user-1", 10)
	if err != nil {
		t.Fatalf("ListHistory: %v", err)
	}

	if len(entries) != 3 {
		t.Fatalf("len(entries) = %d, want pruned cap 3", len(entries))
	}

	// Verify zero plaintext secrets in any SQLite api_history row.
	rows, err := db.SQL().QueryContext(ctx, "SELECT url, request_snapshot_json FROM api_history")
	if err != nil {
		t.Fatalf("query api_history: %v", err)
	}
	defer rows.Close()

	for rows.Next() {
		var u, snap string
		if err := rows.Scan(&u, &snap); err != nil {
			t.Fatalf("scan: %v", err)
		}

		for _, forbidden := range []string{bearerToken, envSecret, "user:pw"} {
			if strings.Contains(u, forbidden) || strings.Contains(snap, forbidden) {
				t.Fatalf("secret %q leaked into api_history row: url=%s snap=%s", forbidden, u, snap)
			}
		}
	}
}
