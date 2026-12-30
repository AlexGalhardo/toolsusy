package notes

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

// ErrNotFound is returned when a folder or note does not exist or belongs to another user.
var ErrNotFound = orm.ErrNotFound

// Folder groups notes in the vault.
type Folder struct {
	ID        string    `db:"id"         json:"id"`
	UserID    string    `db:"user_id"    json:"user_id"`
	Name      string    `db:"name"       json:"name"`
	Color     string    `db:"color"      json:"color"`
	SortOrder int       `db:"sort_order" json:"sort_order"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}

// Table returns the database table name for Folder.
func (Folder) Table() string { return "notes_folders" }

// Note is one local Markdown note.
type Note struct {
	ID        string    `db:"id"         json:"id"`
	UserID    string    `db:"user_id"    json:"user_id"`
	FolderID  string    `db:"folder_id"  json:"folder_id"`
	Title     string    `db:"title"      json:"title"`
	Content   string    `db:"content"    json:"content"`
	TagsJSON  string    `db:"tags_json"  json:"-"`
	Pinned    bool      `db:"pinned"     json:"pinned"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}

// Table returns the database table name for Note.
func (Note) Table() string { return "notes" }

// NoteView is the API-friendly view of a Note with parsed tags, wikilinks and word stats.
type NoteView struct {
	Note
	Tags      []string `json:"tags"`
	Wikilinks []string `json:"wikilinks"`
	Words     int      `json:"words"`
	Chars     int      `json:"chars"`
}

// ToView converts Note into NoteView.
func (n Note) ToView() NoteView {
	var tags []string
	if n.TagsJSON != "" {
		_ = json.Unmarshal([]byte(n.TagsJSON), &tags)
	}
	if len(tags) == 0 {
		tags = ExtractTags(n.Content)
	}
	if tags == nil {
		tags = []string{}
	}
	links := ExtractWikilinks(n.Content)
	if links == nil {
		links = []string{}
	}
	words, chars := WordStats(n.Content)
	return NoteView{
		Note:      n,
		Tags:      tags,
		Wikilinks: links,
		Words:     words,
		Chars:     chars,
	}
}

// Options configures a notes Store.
type Options struct {
	DB  *database.DB
	IDs *ulid.Generator
	Now func() time.Time
}

// Store persists folders and notes in SQLite/PostgreSQL via Vukem ORM.
type Store struct {
	db  *database.DB
	ids *ulid.Generator
	now func() time.Time
}

// New constructs a Store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errors.New("notes: database is required")
	}
	if o.IDs == nil {
		return nil, errors.New("notes: id generator is required")
	}
	nowFn := o.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Store{db: o.DB, ids: o.IDs, now: nowFn}, nil
}

// CreateFolder creates a new folder for userID.
func (s *Store) CreateFolder(ctx context.Context, userID, name, color string) (Folder, error) {
	name = strings.TrimSpace(name)
	if userID == "" || name == "" {
		return Folder{}, errors.New("notes: user_id and folder name are required")
	}
	if strings.TrimSpace(color) == "" {
		color = "#86abff"
	}
	now := s.now().UTC()
	f := Folder{
		ID:        s.ids.New(),
		UserID:    userID,
		Name:      name,
		Color:     strings.TrimSpace(color),
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := orm.Create(ctx, s.db, &f); err != nil {
		return Folder{}, fmt.Errorf("notes: create folder: %w", err)
	}
	return f, nil
}

// ListFolders lists all folders for userID.
func (s *Store) ListFolders(ctx context.Context, userID string) ([]Folder, error) {
	rows, err := orm.QueryOf[Folder](s.db).
		Where("user_id", userID).
		OrderBy("sort_order", orm.Asc).
		OrderBy("created_at", orm.Asc).
		Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("notes: list folders: %w", err)
	}
	return rows, nil
}

// DeleteFolder removes a folder and detaches its notes (moves them to root).
func (s *Store) DeleteFolder(ctx context.Context, userID, folderID string) error {
	return s.db.Tx(ctx, func(tx *database.Tx) error {
		if _, err := orm.QueryOf[Note](tx).
			Where("user_id", userID).
			Where("folder_id", folderID).
			Update(ctx, orm.Set{"folder_id": "", "updated_at": s.now().UTC()}); err != nil {
			return err
		}
		n, err := orm.QueryOf[Folder](tx).
			Where("user_id", userID).
			Where("id", folderID).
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

// SaveNote creates or updates a note for userID.
func (s *Store) SaveNote(
	ctx context.Context,
	userID, id, folderID, title, content string,
	pinned bool,
) (NoteView, error) {
	title = strings.TrimSpace(title)
	if userID == "" || title == "" {
		return NoteView{}, errors.New("notes: user_id and title are required")
	}
	tags := ExtractTags(content)
	tagsBytes, err := json.Marshal(tags)
	if err != nil {
		return NoteView{}, fmt.Errorf("notes: encode tags: %w", err)
	}
	now := s.now().UTC()

	if strings.TrimSpace(id) == "" {
		n := Note{
			ID:        s.ids.New(),
			UserID:    userID,
			FolderID:  strings.TrimSpace(folderID),
			Title:     title,
			Content:   content,
			TagsJSON:  string(tagsBytes),
			Pinned:    pinned,
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := orm.Create(ctx, s.db, &n); err != nil {
			return NoteView{}, fmt.Errorf("notes: create note: %w", err)
		}
		return n.ToView(), nil
	}

	updated, err := orm.QueryOf[Note](s.db).
		Where("id", id).
		Where("user_id", userID).
		Update(ctx, orm.Set{
			"folder_id":  strings.TrimSpace(folderID),
			"title":      title,
			"content":    content,
			"tags_json":  string(tagsBytes),
			"pinned":     pinned,
			"updated_at": now,
		})
	if err != nil {
		return NoteView{}, fmt.Errorf("notes: update note: %w", err)
	}
	if updated == 0 {
		return NoteView{}, ErrNotFound
	}
	row, err := orm.QueryOf[Note](s.db).Where("id", id).Where("user_id", userID).First(ctx)
	if err != nil {
		return NoteView{}, err
	}
	return row.ToView(), nil
}

// ListNotes returns all notes owned by userID ordered by pinned desc, updated_at desc.
func (s *Store) ListNotes(ctx context.Context, userID string) ([]NoteView, error) {
	rows, err := orm.QueryOf[Note](s.db).
		Where("user_id", userID).
		OrderBy("pinned", orm.Desc).
		OrderBy("updated_at", orm.Desc).
		Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("notes: list notes: %w", err)
	}
	out := make([]NoteView, 0, len(rows))
	for i := range rows {
		out = append(out, rows[i].ToView())
	}
	return out, nil
}

// DeleteNote deletes one note owned by userID.
func (s *Store) DeleteNote(ctx context.Context, userID, id string) error {
	n, err := orm.QueryOf[Note](s.db).
		Where("user_id", userID).
		Where("id", id).
		Delete(ctx)
	if err != nil {
		return fmt.Errorf("notes: delete note: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// FindBacklinks returns all notes in allNotes whose [[wikilinks]] point to targetTitle.
func FindBacklinks(allNotes []NoteView, targetTitle string) []NoteView {
	needle := strings.ToLower(strings.TrimSpace(targetTitle))
	if needle == "" {
		return nil
	}
	var out []NoteView
	for i := range allNotes {
		for _, link := range allNotes[i].Wikilinks {
			if strings.ToLower(strings.TrimSpace(link)) == needle {
				out = append(out, allNotes[i])
				break
			}
		}
	}
	return out
}
