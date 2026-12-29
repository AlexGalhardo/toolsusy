package errorreport

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultMaxReports is the maximum number of sanitized error reports kept
	// in the local ledger.
	DefaultMaxReports = 50

	ledgerFileName       = "telemetry_errors.json"
	pendingCrashFileName = "telemetry_pending_crash.json"
	ledgerSchemaVersion  = 1
	dataDirPerm          = 0o700
	privateFilePerm      = 0o600
	maxStackLength       = 16 * 1024
	maxLogTailLines      = 50
)

// Report is a sanitized, user-inspectable error report persisted in the local ledger.
type Report struct {
	ID          string            `json:"id"`
	Fingerprint string            `json:"fingerprint"`
	Area        string            `json:"area"`
	Target      string            `json:"target,omitempty"`
	Title       string            `json:"title"`
	Message     string            `json:"message"`
	AppVersion  string            `json:"app_version,omitempty"`
	OS          string            `json:"os"`
	Arch        string            `json:"arch"`
	Context     map[string]string `json:"context,omitempty"`
	WhereToLook []string          `json:"where_to_look,omitempty"`
	LogTail     []string          `json:"log_tail,omitempty"`
	Stack       string            `json:"stack,omitempty"`
	OccurredAt  time.Time         `json:"occurred_at"`
	IssueURL    string            `json:"issue_url,omitempty"`
	IssueNumber int               `json:"issue_number,omitempty"`
	SubmittedAt *time.Time        `json:"submitted_at,omitempty"`
}

// PendingCrash holds a sanitized panic capture persisted to disk before process
// exit and processed into the error ledger on the next startup.
type PendingCrash struct {
	Area       string    `json:"area"`
	Target     string    `json:"target,omitempty"`
	Recovered  string    `json:"recovered"`
	Stack      string    `json:"stack"`
	AppVersion string    `json:"app_version,omitempty"`
	OS         string    `json:"os"`
	Arch       string    `json:"arch"`
	OccurredAt time.Time `json:"occurred_at"`
}

type ledgerFile struct {
	Version  int           `json:"version"`
	Enabled  *bool         `json:"enabled,omitempty"`
	Throttle ThrottleState `json:"throttle"`
	Reports  []Report      `json:"reports"`
}

// Store manages the thread-safe, atomically persisted local error ledger in DataDir.
type Store struct {
	mu         sync.RWMutex
	dataDir    string
	maxEntries int
	ledger     ledgerFile
}

// NewStore opens or initializes the local error ledger under dataDir.
func NewStore(dataDir string, maxEntries int) (*Store, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("errorreport: dataDir must not be empty")
	}
	if maxEntries <= 0 {
		maxEntries = DefaultMaxReports
	}

	if err := os.MkdirAll(dataDir, dataDirPerm); err != nil {
		return nil, fmt.Errorf("errorreport: create data dir: %w", err)
	}

	s := &Store{
		dataDir:    dataDir,
		maxEntries: maxEntries,
		ledger: ledgerFile{
			Version: ledgerSchemaVersion,
		},
	}

	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	data, err := readFileInDir(s.dataDir, ledgerFileName)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("errorreport: read ledger: %w", err)
	}
	if len(data) == 0 {
		return nil
	}

	var lf ledgerFile
	if err := json.Unmarshal(data, &lf); err != nil {
		return fmt.Errorf("errorreport: decode ledger: %w", err)
	}
	if lf.Version == 0 {
		lf.Version = ledgerSchemaVersion
	}
	if len(lf.Reports) > s.maxEntries {
		lf.Reports = lf.Reports[:s.maxEntries]
	}
	s.ledger = lf
	return nil
}

// Append prepends report to the ledger, trims older entries beyond the cap,
// updates throttle state, and atomically writes telemetry_errors.json (0600).
func (s *Store) Append(report Report, throttle ThrottleState) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.ledger.Version = ledgerSchemaVersion
	s.ledger.Throttle = cloneThrottleState(throttle)
	s.ledger.Reports = append([]Report{cloneReport(report)}, s.ledger.Reports...)
	if len(s.ledger.Reports) > s.maxEntries {
		s.ledger.Reports = s.ledger.Reports[:s.maxEntries]
	}
	return s.persistLocked()
}

// UpdateIssue attaches a submitted GitHub issue number and URL to the stored report id.
func (s *Store) UpdateIssue(id string, issueNumber int, issueURL string, submittedAt time.Time) (Report, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.ledger.Reports {
		if s.ledger.Reports[i].ID != id {
			continue
		}
		ts := submittedAt.UTC()
		s.ledger.Reports[i].IssueNumber = issueNumber
		s.ledger.Reports[i].IssueURL = issueURL
		s.ledger.Reports[i].SubmittedAt = &ts
		if err := s.persistLocked(); err != nil {
			return Report{}, false, err
		}
		return cloneReport(s.ledger.Reports[i]), true, nil
	}
	return Report{}, false, nil
}

// Recent returns up to limit most recent reports (newest first).
// When limit <= 0, all stored reports are returned.
func (s *Store) Recent(limit int) []Report {
	s.mu.RLock()
	defer s.mu.RUnlock()

	n := len(s.ledger.Reports)
	if limit > 0 && limit < n {
		n = limit
	}
	out := make([]Report, n)
	for i := range n {
		out[i] = cloneReport(s.ledger.Reports[i])
	}
	return out
}

// FindByID returns the stored report matching id, if present.
func (s *Store) FindByID(id string) (Report, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for i := range s.ledger.Reports {
		if s.ledger.Reports[i].ID == id {
			return cloneReport(s.ledger.Reports[i]), true
		}
	}
	return Report{}, false
}

// EnabledPreference returns the persisted enabled toggle and whether it was set.
func (s *Store) EnabledPreference() (bool, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.ledger.Enabled == nil {
		return false, false
	}
	return *s.ledger.Enabled, true
}

// SetEnabledPreference persists the enabled toggle in telemetry_errors.json.
func (s *Store) SetEnabledPreference(enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	v := enabled
	s.ledger.Enabled = &v
	return s.persistLocked()
}

// ThrottleState returns the persisted daily throttle state.
func (s *Store) ThrottleState() ThrottleState {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return cloneThrottleState(s.ledger.Throttle)
}

func (s *Store) persistLocked() error {
	payload, err := json.MarshalIndent(s.ledger, "", "  ")
	if err != nil {
		return fmt.Errorf("errorreport: encode ledger: %w", err)
	}
	payload = append(payload, '\n')
	return writeFileAtomic(s.dataDir, ledgerFileName, payload)
}

// WritePendingCrash sanitizes crash details and atomically writes
// <dataDir>/telemetry_pending_crash.json with 0600 permissions so the crash
// can be recovered and recorded on the next boot.
func WritePendingCrash(dataDir string, crash PendingCrash, private ...string) error {
	if strings.TrimSpace(dataDir) == "" {
		return errors.New("errorreport: dataDir must not be empty")
	}
	if err := os.MkdirAll(dataDir, dataDirPerm); err != nil {
		return fmt.Errorf("errorreport: create data dir: %w", err)
	}

	sanitized := PendingCrash{
		Area:       Sanitize(crash.Area, private...),
		Target:     Sanitize(crash.Target, private...),
		Recovered:  Sanitize(crash.Recovered, private...),
		Stack:      truncateString(Sanitize(crash.Stack, private...), maxStackLength),
		AppVersion: Sanitize(crash.AppVersion, private...),
		OS:         crash.OS,
		Arch:       crash.Arch,
		OccurredAt: crash.OccurredAt.UTC(),
	}
	if sanitized.Area == "" {
		sanitized.Area = "panic"
	}
	if sanitized.OS == "" {
		sanitized.OS = runtime.GOOS
	}
	if sanitized.Arch == "" {
		sanitized.Arch = runtime.GOARCH
	}
	if sanitized.OccurredAt.IsZero() {
		sanitized.OccurredAt = time.Now().UTC()
	}

	payload, err := json.MarshalIndent(sanitized, "", "  ")
	if err != nil {
		return fmt.Errorf("errorreport: encode pending crash: %w", err)
	}
	payload = append(payload, '\n')
	return writeFileAtomic(dataDir, pendingCrashFileName, payload)
}

// ConsumePendingCrash reads and removes <dataDir>/telemetry_pending_crash.json.
// If no pending crash file exists, it returns (nil, nil).
func ConsumePendingCrash(dataDir string) (*PendingCrash, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("errorreport: dataDir must not be empty")
	}

	data, err := readFileInDir(dataDir, pendingCrashFileName)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("errorreport: read pending crash: %w", err)
	}

	// Always remove the pending crash file so a corrupt or processed dump does
	// not replay on every startup.
	_ = removeFileInDir(dataDir, pendingCrashFileName)

	var crash PendingCrash
	if err := json.Unmarshal(data, &crash); err != nil {
		return nil, fmt.Errorf("errorreport: decode pending crash: %w", err)
	}
	return &crash, nil
}

func readFileInDir(dir, name string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()

	return root.ReadFile(name)
}

func removeFileInDir(dir, name string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	return root.Remove(name)
}

func writeFileAtomic(dir, name string, data []byte) error {
	if err := os.MkdirAll(dir, dataDirPerm); err != nil {
		return fmt.Errorf("errorreport: ensure dir: %w", err)
	}

	tmp, err := os.CreateTemp(dir, "."+name+".*.tmp")
	if err != nil {
		return fmt.Errorf("errorreport: create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(privateFilePerm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("errorreport: chmod temp file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("errorreport: write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("errorreport: sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("errorreport: close temp file: %w", err)
	}

	targetPath := filepath.Join(dir, name)
	if err := os.Rename(tmpPath, targetPath); err != nil {
		return fmt.Errorf("errorreport: rename temp file: %w", err)
	}
	cleanup = false
	return nil
}

func cloneReport(r Report) Report {
	cp := r
	cp.Context = maps.Clone(r.Context)
	cp.WhereToLook = slices.Clone(r.WhereToLook)
	cp.LogTail = slices.Clone(r.LogTail)
	if r.SubmittedAt != nil {
		ts := *r.SubmittedAt
		cp.SubmittedAt = &ts
	}
	return cp
}

func newReportID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("rep-%d", time.Now().UTC().UnixNano())
	}
	return "rep-" + hex.EncodeToString(b[:])
}

func truncateString(s string, maxLen int) string {
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "\n...(truncated)"
}
