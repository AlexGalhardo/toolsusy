package errorreport

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultPerFingerprintDailyCap limits how many reports with the same
	// fingerprint are recorded in a single UTC day.
	DefaultPerFingerprintDailyCap = 1

	// DefaultDailyCap limits total error reports recorded per installation
	// in a single UTC day.
	DefaultDailyCap = 5

	fingerprintMarkerPrefix = "<!-- toolsusy-fp:"
	fingerprintMarkerSuffix = " -->"
)

var (
	reHexAddr     = regexp.MustCompile(`\b0x[0-9a-fA-F]+\b`)
	reUUID        = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	reRFC3339Time = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?\b`)
	reTempPath    = regexp.MustCompile(
		`(?i)(?:[a-z]:[\\/][^ \t\r\n]*?[\\/]temp[\\/][^\s"'` + "`" + `<>:;,\])]+|/(?:tmp|var/folders|private/var/folders)/[^\s"'` + "`" + `<>:;,\])]+)`,
	)
	reSourceLine  = regexp.MustCompile(`(\.(?:go|ts|tsx|js|jsx)):\d+(?::\d+)?`)
	reLineNumber  = regexp.MustCompile(`(?i)\bline\s+\d+\b`)
	reVolatileNum = regexp.MustCompile(`\b\d+(?:\.\d+)?(?:ns|us|µs|ms|s|m|h|b|kb|mb|gb)?\b`)
	reMultiSpace  = regexp.MustCompile(`\s+`)
)

// NormalizeForFingerprint strips volatile details (secrets, memory addresses,
// UUIDs, timestamps, temp paths, line numbers, and numeric metrics) from an
// error message so identical root causes produce the same fingerprint.
func NormalizeForFingerprint(errMsg string) string {
	s := Sanitize(errMsg)
	s = reRFC3339Time.ReplaceAllString(s, "<time>")
	s = reUUID.ReplaceAllString(s, "<uuid>")
	s = reHexAddr.ReplaceAllString(s, "0xADDR")
	s = reTempPath.ReplaceAllString(s, "<tmp>")
	s = reSourceLine.ReplaceAllString(s, "${1}:N")
	s = reLineNumber.ReplaceAllString(s, "line N")
	s = reVolatileNum.ReplaceAllString(s, "<n>")
	s = strings.ToLower(strings.TrimSpace(reMultiSpace.ReplaceAllString(s, " ")))
	return s
}

// Fingerprint computes a stable 16-character lowercase hexadecimal SHA-256
// digest over (area, target, normalizedError).
func Fingerprint(area, target, errMsg string) string {
	normArea := strings.ToLower(strings.TrimSpace(Sanitize(area)))
	normTarget := strings.ToLower(strings.TrimSpace(Sanitize(target)))
	normErr := NormalizeForFingerprint(errMsg)

	sum := sha256.Sum256([]byte(normArea + "\x00" + normTarget + "\x00" + normErr))
	return hex.EncodeToString(sum[:8])
}

// FingerprintMarker formats fp as the HTML comment marker embedded in GitHub
// issue bodies for deduplication searches.
func FingerprintMarker(fp string) string {
	return fingerprintMarkerPrefix + fp + fingerprintMarkerSuffix
}

// ThrottleState is the serializable daily quota snapshot persisted in the
// local error ledger.
type ThrottleState struct {
	Day      string         `json:"day"`
	Total    int            `json:"total"`
	ByFinger map[string]int `json:"by_fingerprint,omitempty"`
}

// Throttle enforces per-fingerprint and installation-wide daily capture limits.
type Throttle struct {
	mu                sync.Mutex
	perFingerprintCap int
	dailyCap          int
	now               func() time.Time
	state             ThrottleState
}

// NewThrottle creates a Throttle initialized with state and daily caps.
// Non-positive caps fall back to DefaultPerFingerprintDailyCap and DefaultDailyCap.
func NewThrottle(perFingerprintCap, dailyCap int, state ThrottleState, now func() time.Time) *Throttle {
	if perFingerprintCap <= 0 {
		perFingerprintCap = DefaultPerFingerprintDailyCap
	}
	if dailyCap <= 0 {
		dailyCap = DefaultDailyCap
	}
	if now == nil {
		now = time.Now
	}

	copied := cloneThrottleState(state)
	return &Throttle{
		perFingerprintCap: perFingerprintCap,
		dailyCap:          dailyCap,
		now:               now,
		state:             copied,
	}
}

// Allow reports whether fp may be recorded now, and if so consumes one slot
// against both the per-fingerprint and installation daily limits.
func (t *Throttle) Allow(fp string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.rolloverLocked()
	if t.state.Total >= t.dailyCap {
		return false
	}
	if t.state.ByFinger[fp] >= t.perFingerprintCap {
		return false
	}

	t.state.Total++
	t.state.ByFinger[fp]++
	return true
}

// State returns a snapshot of the current daily throttle counters.
func (t *Throttle) State() ThrottleState {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.rolloverLocked()
	return cloneThrottleState(t.state)
}

func (t *Throttle) rolloverLocked() {
	today := t.now().UTC().Format("2006-01-02")
	if t.state.Day != today {
		t.state = ThrottleState{
			Day:      today,
			Total:    0,
			ByFinger: make(map[string]int),
		}
		return
	}
	if t.state.ByFinger == nil {
		t.state.ByFinger = make(map[string]int)
	}
}

func cloneThrottleState(src ThrottleState) ThrottleState {
	dst := ThrottleState{
		Day:      src.Day,
		Total:    src.Total,
		ByFinger: make(map[string]int, len(src.ByFinger)),
	}
	maps.Copy(dst.ByFinger, src.ByFinger)
	return dst
}
