package migrations

import "github.com/AlexGalhardo/vukem/schema"

// Two-factor authentication (docs/two-factor.md). Additive: the users table is
// untouched, and an account with no row here signs in as before.
//
// A table of their own keeps the secret out of models.User, and one row per
// recovery code makes spending one a single DELETE that only one request wins.
func m20261228120000CreateTwoFactorTables() schema.Migration {
	return schema.Migration{
		ID: "20261228120000_create_two_factor_tables",
		Up: func(s *schema.Schema) error {
			if err := s.Create("two_factor_secrets", func(t *schema.Table) {
				t.ID()
				t.ForeignID("user_id").Constrained("users").CascadeOnDelete()
				t.Text("secret") // orm.Encrypted ciphertext under APP_KEY
				t.Timestamp("confirmed_at").Nullable()
				// The time step of the last accepted code: that step and older
				// ones are refused, so a code works once.
				t.BigInteger("last_step").Default(0)
				t.Timestamps()
				// One authenticator app per account.
				t.UniqueIndex("user_id")
			}); err != nil {
				return err
			}

			return s.Create("two_factor_recovery_codes", func(t *schema.Table) {
				t.ID()
				t.ForeignID("user_id").Constrained("users").CascadeOnDelete()
				t.String("hash")
				t.Timestamps()
				// DELETE ... WHERE user_id = ? AND hash = ?
				t.UniqueIndex("user_id", "hash")
			})
		},
		Down: func(s *schema.Schema) error {
			for _, table := range []string{"two_factor_recovery_codes", "two_factor_secrets"} {
				if err := s.DropIfExists(table); err != nil {
					return err
				}
			}

			return nil
		},
	}
}
