package migrations

import "github.com/AlexGalhardo/vukem/schema"

// Local-first productivity tables (Plan 023): Obsidian-style Markdown notes
// folders & notes, plus categorized TodoList categories & items.
func m20261230120000CreateProductivityTables() schema.Migration {
	return schema.Migration{
		ID: "20261230120000_create_productivity_tables",
		Up: func(s *schema.Schema) error {
			if err := s.Create("notes_folders", func(t *schema.Table) {
				t.ULID("id").Unique()
				t.String("user_id")
				t.String("name")
				t.String("color").Default("#86abff")
				t.Integer("sort_order").Default(0)
				t.Timestamps()

				t.Index("user_id", "sort_order")
			}); err != nil {
				return err
			}

			if err := s.Create("notes", func(t *schema.Table) {
				t.ULID("id").Unique()
				t.String("user_id")
				t.String("folder_id").Default("")
				t.String("title")
				t.Text("content").Default("")
				t.Text("tags_json").Default("[]")
				t.Boolean("pinned").Default(false)
				t.Timestamps()

				t.Index("user_id", "folder_id")
				t.Index("user_id", "updated_at")
			}); err != nil {
				return err
			}

			if err := s.Create("todo_categories", func(t *schema.Table) {
				t.ULID("id").Unique()
				t.String("user_id")
				t.String("name")
				t.String("color").Default("#86abff")
				t.String("icon").Default("list")
				t.Integer("sort_order").Default(0)
				t.Timestamps()

				t.Index("user_id", "sort_order")
			}); err != nil {
				return err
			}

			return s.Create("todo_items", func(t *schema.Table) {
				t.ULID("id").Unique()
				t.String("user_id")
				t.String("category_id").Default("")
				t.String("title")
				t.Text("notes").Default("")
				t.String("priority").Default("medium")
				t.String("due_date").Default("")
				t.Boolean("completed").Default(false)
				t.String("completed_at").Default("")
				t.Integer("sort_order").Default(0)
				t.Timestamps()

				t.Index("user_id", "category_id")
				t.Index("user_id", "completed")
			})
		},
		Down: func(s *schema.Schema) error {
			for _, table := range []string{"todo_items", "todo_categories", "notes", "notes_folders"} {
				if err := s.DropIfExists(table); err != nil {
					return err
				}
			}

			return nil
		},
	}
}
