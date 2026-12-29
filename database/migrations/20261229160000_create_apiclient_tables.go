package migrations

import "github.com/AlexGalhardo/vukem/schema"

// Local-first API Client tables (Plan 016): collections, saved requests,
// environments with encrypted secret variables, and scrubbed request history.
func m20261229160000CreateAPIClientTables() schema.Migration {
	return schema.Migration{
		ID: "20261229160000_create_apiclient_tables",
		Up: func(s *schema.Schema) error {
			if err := s.Create("api_collections", func(t *schema.Table) {
				t.ULID("id").Unique()
				t.String("user_id")
				t.String("name")
				t.Text("description").Default("")
				t.Integer("sort_order").Default(0)
				t.Timestamps()

				t.Index("user_id", "sort_order")
			}); err != nil {
				return err
			}

			if err := s.Create("api_requests", func(t *schema.Table) {
				t.ULID("id").Unique()
				t.String("user_id")
				t.ULID("collection_id")
				t.String("folder_path").Default("")
				t.String("name")
				t.String("protocol").Default("rest")
				t.String("method").Default("GET")
				t.Text("url").Default("")
				// JSON request configuration; sealed via crypt.Encrypter when carrying auth secrets.
				t.Text("config_json").Default("{}")
				t.Integer("sort_order").Default(0)
				t.Timestamps()

				t.Index("user_id", "collection_id", "sort_order")
			}); err != nil {
				return err
			}

			if err := s.Create("api_environments", func(t *schema.Table) {
				t.ULID("id").Unique()
				t.String("user_id")
				t.String("name")
				t.Boolean("is_active").Default(false)
				// JSON array of environment variables; secret=true values are sealed via crypt.Encrypter.
				t.Text("vars_json").Default("[]")
				t.Timestamps()

				t.Index("user_id", "is_active")
			}); err != nil {
				return err
			}

			return s.Create("api_history", func(t *schema.Table) {
				t.ULID("id").Unique()
				t.String("user_id")
				t.String("protocol").Default("rest")
				t.String("method").Default("GET")
				t.Text("url").Default("")
				t.String("actor_kind").Default("human")
				t.String("actor_label").Default("")
				t.Integer("status_code").Default(0)
				t.BigInteger("duration_ms").Default(0)
				t.BigInteger("bytes_out").Default(0)
				// Request snapshot with auth credentials, sensitive headers, and secret vars redacted.
				t.Text("request_snapshot_json").Default("{}")
				t.Timestamp("created_at")

				t.Index("user_id", "created_at")
			})
		},
		Down: func(s *schema.Schema) error {
			for _, table := range []string{"api_history", "api_environments", "api_requests", "api_collections"} {
				if err := s.DropIfExists(table); err != nil {
					return err
				}
			}

			return nil
		},
	}
}
