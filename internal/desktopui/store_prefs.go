package desktopui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const prefsFileName = "desktop-prefs.json"

// ThemeMode selects dark, light, or system appearance.
type ThemeMode string

// The appearance choices.
const (
	ThemeDark   ThemeMode = "dark"
	ThemeLight  ThemeMode = "light"
	ThemeSystem ThemeMode = "system"
)

// Supported interface zoom percentages (DoClip pattern: 80%, 100% default, 120%).
const (
	ZoomCompact = 80
	ZoomDefault = 100
	ZoomLarge   = 120
)

// NormalizeZoomPct snaps any stored or requested zoom value to a supported
// option (80, 100, or 120), defaulting to 100.
func NormalizeZoomPct(pct int) int {
	switch pct {
	case ZoomCompact, ZoomDefault, ZoomLarge:
		return pct
	default:
		return ZoomDefault
	}
}

// Prefs is what the UI shows: this machine's settings and, for theme, language
// and everything after CheckUpdatesAtStart, the signed-in account's own.
type Prefs struct {
	Dark                bool      `json:"dark"`
	ThemeMode           ThemeMode `json:"theme_mode,omitempty"`
	ThemeSet            bool      `json:"theme_set"`
	ZoomPct             int       `json:"zoom_pct,omitempty"`
	Language            string    `json:"language,omitempty"`
	CoreBudget          int       `json:"core_budget,omitempty"`
	CheckUpdatesAtStart bool      `json:"check_updates_at_start"`
	UpdatesPrefSet      bool      `json:"updates_pref_set,omitempty"`
	ErrorReports        bool      `json:"error_reports"`
	ErrorReportsPrefSet bool      `json:"error_reports_pref_set,omitempty"`
	Favorites           []string  `json:"-"`
	OutputDir           string    `json:"-"`
}

// userPrefs is one account's part of the preferences.
type userPrefs struct {
	ThemeMode     ThemeMode `json:"theme_mode,omitempty"`
	ZoomPct       int       `json:"zoom_pct,omitempty"`
	Language      string    `json:"language,omitempty"`
	Favorites     []string  `json:"favorites"`
	FavoritesInit bool      `json:"favorites_init"`
	OutputDir     string    `json:"output_dir,omitempty"`
}

// prefsFile is DataDir/desktop-prefs.json. It holds no credential.
type prefsFile struct {
	Prefs
	Users map[string]userPrefs `json:"users,omitempty"`
}

// Prefs returns a snapshot of the preferences as the signed-in account sees them.
func (b *Backend) Prefs() Prefs {
	b.mu.RLock()
	defer b.mu.RUnlock()

	p := b.prefs
	p.Favorites = slices.Clone(DefaultFavorites)
	p.OutputDir = defaultOutputDir()

	if b.user == 0 {
		return p
	}

	own := b.users[b.userKeyLocked()]

	if own.ThemeMode != "" {
		p.ThemeMode, p.Dark, p.ThemeSet = own.ThemeMode, own.ThemeMode != ThemeLight, true
	}

	if own.ZoomPct != 0 {
		p.ZoomPct = NormalizeZoomPct(own.ZoomPct)
	}

	if own.Language != "" {
		p.Language = own.Language
	}

	if own.FavoritesInit {
		p.Favorites = slices.Clone(own.Favorites)
	}

	if own.OutputDir != "" {
		p.OutputDir = own.OutputDir
	}

	return p
}

func (b *Backend) userKeyLocked() string { return strconv.FormatInt(b.user, 10) }

// changeOwn applies change to the signed-in account's preferences and saves.
func (b *Backend) changeOwn(change func(*userPrefs)) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.user == 0 {
		return ErrSignedOut
	}

	own := b.users[b.userKeyLocked()]
	change(&own)
	b.users[b.userKeyLocked()] = own

	return b.savePrefsLocked()
}

// SetDarkTheme persists the user's dark/light theme preference.
func (b *Backend) SetDarkTheme(dark bool) error {
	mode := ThemeLight
	if dark {
		mode = ThemeDark
	}
	return b.SetThemeMode(mode)
}

// SetThemeMode persists Light, Dark, or System appearance mode. The last choice
// also dresses the sign-in screen.
func (b *Backend) SetThemeMode(mode ThemeMode) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.prefs.ThemeMode = mode
	b.prefs.Dark = mode != ThemeLight
	b.prefs.ThemeSet = true

	if b.user != 0 {
		own := b.users[b.userKeyLocked()]
		own.ThemeMode = mode
		b.users[b.userKeyLocked()] = own
	}

	return b.savePrefsLocked()
}

// SetZoomPct persists the interface zoom level (80, 100, or 120).
func (b *Backend) SetZoomPct(pct int) error {
	pct = NormalizeZoomPct(pct)

	b.mu.Lock()
	defer b.mu.Unlock()

	b.prefs.ZoomPct = pct
	if b.user != 0 {
		own := b.users[b.userKeyLocked()]
		own.ZoomPct = pct
		b.users[b.userKeyLocked()] = own
	}

	return b.savePrefsLocked()
}

// SetLanguage persists the UI language preference.
func (b *Backend) SetLanguage(lang string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.prefs.Language = strings.TrimSpace(lang)

	if b.user != 0 {
		own := b.users[b.userKeyLocked()]
		own.Language = b.prefs.Language
		b.users[b.userKeyLocked()] = own
	}

	return b.savePrefsLocked()
}

// SetCoreBudget persists the user's preferred CPU core count for parallel batches.
func (b *Backend) SetCoreBudget(cores int) error {
	b.mu.Lock()
	b.prefs.CoreBudget = cores
	err := b.savePrefsLocked()
	b.mu.Unlock()

	return err
}

// SetCheckUpdatesAtStart persists the startup release-check preference.
func (b *Backend) SetCheckUpdatesAtStart(on bool) error {
	b.mu.Lock()
	b.prefs.CheckUpdatesAtStart = on
	b.prefs.UpdatesPrefSet = true
	err := b.savePrefsLocked()
	b.mu.Unlock()

	return err
}

// SetErrorReports persists whether local error reporting is enabled.
// Any optional GitHub token is stored exclusively in errorreport.TokenStore,
// never in Prefs.
func (b *Backend) SetErrorReports(on bool) error {
	b.mu.Lock()
	b.prefs.ErrorReports = on
	b.prefs.ErrorReportsPrefSet = true
	err := b.savePrefsLocked()
	b.mu.Unlock()

	return err
}

// ToggleFavorite adds or removes toolName from favorites and persists it.
func (b *Backend) ToggleFavorite(toolName string) ([]string, error) {
	var favorites []string

	err := b.changeOwn(func(own *userPrefs) {
		if !own.FavoritesInit {
			own.Favorites = slices.Clone(DefaultFavorites)
		}

		if idx := slices.Index(own.Favorites, toolName); idx >= 0 {
			own.Favorites = slices.Delete(own.Favorites, idx, idx+1)
		} else {
			own.Favorites = append(own.Favorites, toolName)
		}

		own.FavoritesInit = true
		favorites = slices.Clone(own.Favorites)
	})

	return favorites, err
}

// SetOutputDir persists the chosen output directory.
func (b *Backend) SetOutputDir(dir string) error {
	return b.changeOwn(func(own *userPrefs) { own.OutputDir = strings.TrimSpace(dir) })
}

func (b *Backend) loadPrefs() (Prefs, map[string]userPrefs) {
	defCores, _ := DefaultCoreBudget()
	p := Prefs{
		Dark:         true,
		ThemeMode:    ThemeDark,
		ZoomPct:      ZoomDefault,
		Language:     "English",
		CoreBudget:   defCores,
		ErrorReports: true,
	}
	users := map[string]userPrefs{}

	raw, err := os.ReadFile(filepath.Join(b.dataDir, prefsFileName))
	if err != nil {
		return p, users
	}

	var loaded prefsFile
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return p, users
	}

	if loaded.ThemeSet {
		p.Dark = loaded.Dark
		p.ThemeSet = true
		switch {
		case loaded.ThemeMode != "":
			p.ThemeMode = loaded.ThemeMode
		case loaded.Dark:
			p.ThemeMode = ThemeDark
		default:
			p.ThemeMode = ThemeLight
		}
	}

	if loaded.ZoomPct != 0 {
		p.ZoomPct = NormalizeZoomPct(loaded.ZoomPct)
	}

	if strings.TrimSpace(loaded.Language) != "" {
		p.Language = loaded.Language
	}

	if loaded.CoreBudget > 0 {
		p.CoreBudget = loaded.CoreBudget
	}

	if loaded.UpdatesPrefSet {
		p.CheckUpdatesAtStart = loaded.CheckUpdatesAtStart
		p.UpdatesPrefSet = true
	}

	if loaded.ErrorReportsPrefSet {
		p.ErrorReports = loaded.ErrorReports
		p.ErrorReportsPrefSet = true
	}

	if loaded.Users != nil {
		users = loaded.Users
	}

	return p, users
}

func (b *Backend) savePrefsLocked() error {
	data, err := json.MarshalIndent(prefsFile{Prefs: b.prefs, Users: b.users}, "", "  ")
	if err != nil {
		return fmt.Errorf("desktopui: marshal prefs: %w", err)
	}

	target := filepath.Join(b.dataDir, prefsFileName)
	tmp := target + ".tmp"

	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("desktopui: write prefs: %w", err)
	}

	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("desktopui: commit prefs: %w", err)
	}

	return nil
}

func defaultOutputDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(".", "Toolsusy")
	}

	return filepath.Join(home, "Pictures", "Toolsusy")
}
