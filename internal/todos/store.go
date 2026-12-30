// Package todos provides categorized TodoList persistence (custom user
// categories with colors/icons, tasks with priorities & due dates, Markdown
// checklist and JSON export/import).
package todos

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/AlexGalhardo/vukem/database"
	"github.com/AlexGalhardo/vukem/orm"
	"github.com/AlexGalhardo/vukem/ulid"
)

// ErrNotFound is returned when a category or task does not exist or belongs to another user.
var ErrNotFound = orm.ErrNotFound

// Category is a user-defined todo list bucket (e.g. "Filmes 2027", "Livros para ler").
type Category struct {
	ID        string    `db:"id"         json:"id"`
	UserID    string    `db:"user_id"    json:"user_id"`
	Name      string    `db:"name"       json:"name"`
	Color     string    `db:"color"      json:"color"`
	Icon      string    `db:"icon"       json:"icon"`
	SortOrder int       `db:"sort_order" json:"sort_order"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}

// Table returns the database table name for Category.
func (Category) Table() string { return "todo_categories" }

// Item is one task inside a Category (or uncategorized when CategoryID == "").
type Item struct {
	ID          string    `db:"id"           json:"id"`
	UserID      string    `db:"user_id"      json:"user_id"`
	CategoryID  string    `db:"category_id"  json:"category_id"`
	Title       string    `db:"title"        json:"title"`
	Notes       string    `db:"notes"        json:"notes"`
	Priority    string    `db:"priority"     json:"priority"`
	DueDate     string    `db:"due_date"     json:"due_date"`
	Completed   bool      `db:"completed"    json:"completed"`
	CompletedAt string    `db:"completed_at" json:"completed_at"`
	SortOrder   int       `db:"sort_order"   json:"sort_order"`
	CreatedAt   time.Time `db:"created_at"   json:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"   json:"updated_at"`
}

// Table returns the database table name for Item.
func (Item) Table() string { return "todo_items" }

// NormalizePriority ensures priority is low, medium, or high.
func NormalizePriority(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "low":
		return "low"
	case "high":
		return "high"
	default:
		return "medium"
	}
}

// Options configures a todos Store.
type Options struct {
	DB  *database.DB
	IDs *ulid.Generator
	Now func() time.Time
}

// Store persists todo categories and items via Vukem ORM.
type Store struct {
	db  *database.DB
	ids *ulid.Generator
	now func() time.Time
}

// New constructs a Store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errors.New("todos: database is required")
	}
	if o.IDs == nil {
		return nil, errors.New("todos: id generator is required")
	}
	nowFn := o.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Store{db: o.DB, ids: o.IDs, now: nowFn}, nil
}

// SaveCategory creates or updates a custom category.
func (s *Store) SaveCategory(
	ctx context.Context,
	userID, id, name, color, icon string,
	sortOrder int,
) (Category, error) {
	name = strings.TrimSpace(name)
	if userID == "" || name == "" {
		return Category{}, errors.New("todos: user_id and category name are required")
	}
	if strings.TrimSpace(color) == "" {
		color = "#86abff"
	}
	if strings.TrimSpace(icon) == "" {
		icon = "list"
	}
	now := s.now().UTC()

	if strings.TrimSpace(id) == "" {
		c := Category{
			ID:        s.ids.New(),
			UserID:    userID,
			Name:      name,
			Color:     strings.TrimSpace(color),
			Icon:      strings.TrimSpace(icon),
			SortOrder: sortOrder,
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := orm.Create(ctx, s.db, &c); err != nil {
			return Category{}, fmt.Errorf("todos: create category: %w", err)
		}
		return c, nil
	}

	n, err := orm.QueryOf[Category](s.db).
		Where("id", id).
		Where("user_id", userID).
		Update(ctx, orm.Set{
			"name":       name,
			"color":      strings.TrimSpace(color),
			"icon":       strings.TrimSpace(icon),
			"sort_order": sortOrder,
			"updated_at": now,
		})
	if err != nil {
		return Category{}, fmt.Errorf("todos: update category: %w", err)
	}
	if n == 0 {
		return Category{}, ErrNotFound
	}
	return orm.QueryOf[Category](s.db).Where("id", id).Where("user_id", userID).First(ctx)
}

// ListCategories returns all categories owned by userID.
func (s *Store) ListCategories(ctx context.Context, userID string) ([]Category, error) {
	rows, err := orm.QueryOf[Category](s.db).
		Where("user_id", userID).
		OrderBy("sort_order", orm.Asc).
		OrderBy("created_at", orm.Asc).
		Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("todos: list categories: %w", err)
	}
	return rows, nil
}

// DeleteCategory removes a category and uncategorizes its items safely.
func (s *Store) DeleteCategory(ctx context.Context, userID, id string) error {
	return s.db.Tx(ctx, func(tx *database.Tx) error {
		if _, err := orm.QueryOf[Item](tx).
			Where("user_id", userID).
			Where("category_id", id).
			Update(ctx, orm.Set{"category_id": "", "updated_at": s.now().UTC()}); err != nil {
			return err
		}
		n, err := orm.QueryOf[Category](tx).
			Where("user_id", userID).
			Where("id", id).
			Delete(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// SaveItem creates or updates a todo item.
func (s *Store) SaveItem(
	ctx context.Context,
	userID, id, categoryID, title, notesText, priority, dueDate string,
	completed bool,
	sortOrder int,
) (Item, error) {
	title = strings.TrimSpace(title)
	if userID == "" || title == "" {
		return Item{}, errors.New("todos: user_id and task title are required")
	}
	now := s.now().UTC()
	completedAt := ""
	if completed {
		completedAt = now.Format(time.RFC3339)
	}

	if strings.TrimSpace(id) == "" {
		item := Item{
			ID:          s.ids.New(),
			UserID:      userID,
			CategoryID:  strings.TrimSpace(categoryID),
			Title:       title,
			Notes:       strings.TrimSpace(notesText),
			Priority:    NormalizePriority(priority),
			DueDate:     strings.TrimSpace(dueDate),
			Completed:   completed,
			CompletedAt: completedAt,
			SortOrder:   sortOrder,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if err := orm.Create(ctx, s.db, &item); err != nil {
			return Item{}, fmt.Errorf("todos: create item: %w", err)
		}
		return item, nil
	}

	n, err := orm.QueryOf[Item](s.db).
		Where("id", id).
		Where("user_id", userID).
		Update(ctx, orm.Set{
			"category_id":  strings.TrimSpace(categoryID),
			"title":        title,
			"notes":        strings.TrimSpace(notesText),
			"priority":     NormalizePriority(priority),
			"due_date":     strings.TrimSpace(dueDate),
			"completed":    completed,
			"completed_at": completedAt,
			"sort_order":   sortOrder,
			"updated_at":   now,
		})
	if err != nil {
		return Item{}, fmt.Errorf("todos: update item: %w", err)
	}
	if n == 0 {
		return Item{}, ErrNotFound
	}
	return orm.QueryOf[Item](s.db).Where("id", id).Where("user_id", userID).First(ctx)
}

// ListItems returns all todo items owned by userID.
func (s *Store) ListItems(ctx context.Context, userID string) ([]Item, error) {
	rows, err := orm.QueryOf[Item](s.db).
		Where("user_id", userID).
		OrderBy("completed", orm.Asc).
		OrderBy("sort_order", orm.Asc).
		OrderBy("created_at", orm.Desc).
		Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("todos: list items: %w", err)
	}
	return rows, nil
}

// DeleteItem removes one todo item owned by userID.
func (s *Store) DeleteItem(ctx context.Context, userID, id string) error {
	n, err := orm.QueryOf[Item](s.db).
		Where("user_id", userID).
		Where("id", id).
		Delete(ctx)
	if err != nil {
		return fmt.Errorf("todos: delete item: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ExportMarkdown formats categories and tasks as a portable GitHub-Flavored Markdown checklist.
func ExportMarkdown(categories []Category, items []Item) string {
	var b strings.Builder
	b.WriteString("# TodoList\n\n")
	byCat := make(map[string][]Item)
	for i := range items {
		item := items[i]
		byCat[item.CategoryID] = append(byCat[item.CategoryID], item)
	}
	writeSection := func(heading string, list []Item) {
		if len(list) == 0 {
			return
		}
		fmt.Fprintf(&b, "## %s\n\n", heading)
		for i := range list {
			it := &list[i]
			box := "[ ]"
			if it.Completed {
				box = "[x]"
			}
			line := fmt.Sprintf("- %s %s", box, it.Title)
			if it.Priority != "" && it.Priority != "medium" {
				line += " (" + it.Priority + ")"
			}
			if it.DueDate != "" {
				line += " — due " + it.DueDate
			}
			b.WriteString(line + "\n")
		}
		b.WriteByte('\n')
	}
	for i := range categories {
		writeSection(categories[i].Name, byCat[categories[i].ID])
	}
	writeSection("Uncategorized", byCat[""])
	return b.String()
}

// ExportPayload is the JSON export/import envelope.
type ExportPayload struct {
	Categories []Category `json:"categories"`
	Items      []Item     `json:"items"`
}

// ExportJSON marshals categories and items as indented JSON.
func ExportJSON(categories []Category, items []Item) (string, error) {
	raw, err := json.MarshalIndent(ExportPayload{Categories: categories, Items: items}, "", "  ")
	if err != nil {
		return "", err
	}
	return string(raw), nil
}
