package tools

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/AlexGalhardo/vukem/database"
	"github.com/AlexGalhardo/vukem/schema"
	"github.com/AlexGalhardo/vukem/signed"
	"github.com/AlexGalhardo/vukem/storage"
	"github.com/AlexGalhardo/vukem/ulid"

	"github.com/AlexGalhardo/toolsusy/app/models"
	"github.com/AlexGalhardo/toolsusy/database/migrations"
	"github.com/AlexGalhardo/toolsusy/internal/detect"
	"github.com/AlexGalhardo/toolsusy/internal/files"
	"github.com/AlexGalhardo/toolsusy/internal/jobs"
)

func TestSecretBearingPDFToolsDeclareSecretOptions(t *testing.T) {
	t.Parallel()

	wantSecret := []string{NamePDFProtect, NamePDFUnlock, NamePDFSign}
	var gotSecret []string

	for _, tool := range pdfTools(nil, Engines{}) {
		if sb, ok := tool.(jobs.SecretBearer); ok && sb.SecretOptions() {
			gotSecret = append(gotSecret, tool.Name())
		}
	}

	slices.Sort(wantSecret)
	slices.Sort(gotSecret)

	if !slices.Equal(gotSecret, wantSecret) {
		t.Fatalf("SecretBearer PDF tools = %v, want %v", gotSecret, wantSecret)
	}
}

func TestPDFSignFinalizerPurgesPKCS12InputFromDiskAndDB(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	dbDir := filepath.Join(dir, "db")
	if err := os.Mkdir(dbDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	db, err := database.Open(t.Context(), "sqlite:"+filepath.Join(dbDir, "tools.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}

	t.Cleanup(func() { _ = db.Close() })

	mig, err := schema.NewMigrator(db, migrations.All())
	if err != nil {
		t.Fatalf("migrator: %v", err)
	}

	if _, err := mig.Up(t.Context()); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	disk, err := storage.NewLocal(filepath.Join(dir, "storage"), "")
	if err != nil {
		t.Fatalf("storage: %v", err)
	}

	t.Cleanup(func() { _ = disk.Close() })

	ids := ulid.NewGenerator()
	store, err := files.New(files.Options{
		DB:      db,
		Disk:    disk,
		IDs:     ids,
		Signer:  signed.New([]byte("0123456789abcdef0123456789abcdef")),
		BaseURL: "https://example.test",
		TTL:     time.Hour,
	})
	if err != nil {
		t.Fatalf("files.New: %v", err)
	}

	convID := ids.At(time.Now().UTC())

	pdfKind, ok := detect.KindOf("application/pdf")
	if !ok {
		t.Fatal("application/pdf kind missing")
	}

	p12Kind, ok := detect.KindOf(detect.MIMEPKCS12)
	if !ok {
		t.Fatal("pkcs12 kind missing")
	}

	pdfFile, err := store.Put(t.Context(), files.Incoming{
		UserID:       "1",
		ConversionID: convID,
		Role:         models.FileInput,
		Name:         "contract.pdf",
		Kind:         pdfKind,
	}, bytes.NewReader([]byte("%PDF-1.4\n")))
	if err != nil {
		t.Fatalf("Put pdf: %v", err)
	}

	p12File, err := store.Put(t.Context(), files.Incoming{
		UserID:       "1",
		ConversionID: convID,
		Role:         models.FileInput,
		Name:         "signer.p12",
		Kind:         p12Kind,
	}, bytes.NewReader([]byte{0x30, 0x82, 0x01, 0x02}))
	if err != nil {
		t.Fatalf("Put p12: %v", err)
	}

	var signTool jobs.Finalizer

	for _, tool := range pdfTools(store, Engines{}) {
		if tool.Name() == NamePDFSign {
			fin, ok := tool.(jobs.Finalizer)
			if !ok {
				t.Fatal("pdf-sign does not implement jobs.Finalizer")
			}

			signTool = fin

			break
		}
	}

	if signTool == nil {
		t.Fatal("pdf-sign tool not found")
	}

	if err := signTool.Finalize(context.Background(), convID); err != nil {
		t.Fatalf("Finalize: %v", err)
	}

	// The .p12 row and backing object must both be deleted immediately.
	if _, err := store.ByID(t.Context(), p12File.ID); !errors.Is(err, files.ErrNotFound) {
		t.Fatalf("p12 DB row still exists: err = %v", err)
	}

	if exists, err := disk.Exists(t.Context(), p12File.DiskKey); err != nil || exists {
		t.Fatalf("p12 object still exists on disk: exists=%v err=%v", exists, err)
	}

	// The PDF document input stays intact until normal expiry.
	if _, err := store.ByID(t.Context(), pdfFile.ID); err != nil {
		t.Fatalf("pdf input should remain: %v", err)
	}
}
