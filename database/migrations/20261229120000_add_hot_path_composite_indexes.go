package migrations

import "github.com/AlexGalhardo/vukem/schema"

// Adds composite indexes for the hot queries under write locks:
//   - conversions(user_id, status): quota.Admit active-job count per user
//   - conversions(status, updated_at): jobs.Abandoned reaper sweep
//   - files(user_id, expires_at): files.StoredBytes live-byte sum per user
func m20261229120000AddHotPathCompositeIndexes() schema.Migration {
	return schema.Migration{
		ID: "20261229120000_add_hot_path_composite_indexes",
		Up: func(s *schema.Schema) error {
			if err := s.Table("conversions", func(t *schema.Table) {
				t.Index("user_id", "status")
				t.Index("status", "updated_at")
			}); err != nil {
				return err
			}

			return s.Table("files", func(t *schema.Table) {
				t.Index("user_id", "expires_at")
			})
		},
		Down: func(s *schema.Schema) error {
			if err := s.Table("files", func(t *schema.Table) {
				t.DropIndexOn("user_id", "expires_at")
			}); err != nil {
				return err
			}

			return s.Table("conversions", func(t *schema.Table) {
				t.DropIndexOn("status", "updated_at")
				t.DropIndexOn("user_id", "status")
			})
		},
	}
}
