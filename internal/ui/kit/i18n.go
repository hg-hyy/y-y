// Package kit holds the small pieces every yy view shares: the interface
// language, the palette and window themes, the icon set and the DIB encoder.
// It knows nothing about the app, the agent or the workspace, so a view can
// import it without pulling in the runtime.
package kit

import "sync/atomic"

const (
	// LanguageEnglish and LanguageChinese are the interface languages.
	LanguageEnglish = "en"
	LanguageChinese = "zh"
)

// language is the interface language the app shows right now. SetLanguage
// stores it, so the helpers below work from any goroutine, the view's and
// the agent's alike.
var language atomic.Value

// SetLanguage records the language the interface shows.
func SetLanguage(lang string) {
	if lang == LanguageChinese {
		language.Store(LanguageChinese)
		return
	}
	language.Store(LanguageEnglish)
}

// Language is the language the interface shows: "zh" when the settings
// chose Chinese, "en" otherwise.
func Language() string {
	if v, ok := language.Load().(string); ok && v != "" {
		return v
	}
	return LanguageEnglish
}

// IsChinese reports whether the interface is shown in Chinese.
func IsChinese() bool { return Language() == LanguageChinese }

// T returns the English form en, or the Chinese form zh when the interface
// is Chinese.
func T(en, zh string) string {
	if IsChinese() {
		return zh
	}
	return en
}
