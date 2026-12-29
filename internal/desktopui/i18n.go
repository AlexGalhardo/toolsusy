package desktopui

import (
	"fmt"
	"strings"
)

// Locale identifies one supported native desktop UI language.
type Locale string

// The languages the app speaks.
const (
	LocaleEN   Locale = "en"
	LocalePTBR Locale = "pt-BR"
	LocaleES   Locale = "es"
)

// SupportedLocales lists every UI locale in deterministic order.
var SupportedLocales = []Locale{LocaleEN, LocalePTBR, LocaleES}

// ParseLocale normalises a persisted language label ("Português (BR)",
// "English", "Español") or BCP-47 tag ("pt-BR", "en", "es") into a Locale.
// Empty or unknown values default to English.
func ParseLocale(raw string) Locale {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "pt-br", "pt_br", "pt", "português (br)", "portugues (br)", "português", "portugues":
		return LocalePTBR
	case "es", "es-es", "es-419", "español", "espanol":
		return LocaleES
	default:
		return LocaleEN
	}
}

// DisplayName returns the native language label shown in Settings.
func (l Locale) DisplayName() string {
	switch l {
	case LocalePTBR:
		return "Português (BR)"
	case LocaleES:
		return "Español"
	default:
		return "English"
	}
}

var i18nCatalog = map[Locale]map[string]string{
	LocaleEN:   messagesEN,
	LocalePTBR: messagesPTBR,
	LocaleES:   messagesES,
}

// Translate returns the localized message for key in loc, falling back to
// English and finally the raw key. Optional args format the string with
// fmt.Sprintf.
func Translate(loc Locale, key string, args ...any) string {
	msg := i18nCatalog[loc][key]
	if msg == "" {
		if fallback := messagesEN[key]; fallback != "" {
			msg = fallback
		} else {
			msg = key
		}
	}

	if len(args) > 0 {
		return fmt.Sprintf(msg, args...)
	}

	return msg
}

// Locale returns the active UI locale reactively (tracked signal read).
func (a *App) Locale() Locale {
	return ParseLocale(a.Language.Get())
}

// localePeek returns the active UI locale without subscribing to the signal.
func (a *App) localePeek() Locale {
	return ParseLocale(a.Language.Peek())
}

// t translates key using the app's active locale without creating an untracked
// signal read inside views (the root ui.DynamicOn(a.Locale, ...) rebuilds the
// tree whenever the locale changes).
func (a *App) t(key string, args ...any) string {
	return Translate(a.localePeek(), key, args...)
}
