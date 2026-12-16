package services

import (
	"os"

	"life/app/locales"
)

// The apps' language (decision 0097): Prefs.Language, else the system's.

// systemLang is the system's language among the apps' languages: LC_ALL,
// LC_MESSAGES or LANG (on Linux the user's setting, even when its C locale
// is not installed and the web view falls back to English), then the web
// view's languages (Android, Windows, macOS); English when none is spoken.
func (a *App) systemLang(p Prefs) string {
	getenv := a.opts.Config.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	var tags []string
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := getenv(k); v != "" {
			tags = append(tags, v)
			break
		}
	}
	return locales.Match(append(tags, p.SystemLanguages...)...)
}

// langOf is the language the apps speak with prefs p.
func (a *App) langOf(p Prefs) string {
	if p.Language != "" {
		return locales.Match(p.Language)
	}
	return a.systemLang(p)
}

// Lang is the language the apps speak now.
func (a *App) Lang() string {
	p, err := a.Settings.prefs()
	if err != nil {
		return locales.Source
	}
	return a.langOf(p)
}

// t translates key into the apps' language (locales.T).
func (a *App) t(key string, args ...any) string {
	return locales.T(a.Lang(), key, args...)
}

// T translates key into the apps' language for the program around the
// services: the tray menu, window titles, the notifications' buttons.
func (a *App) T(key string, args ...any) string { return a.t(key, args...) }

// userError is an error the apps show in their language; errors.Is still
// finds the error it stands for.
type userError struct {
	err error
	msg string
}

func (e *userError) Error() string { return e.msg }
func (e *userError) Unwrap() error { return e.err }

// fail is err worded for the apps: the text of key in their language. err
// may be nil. Errors from core/ stay in English (decision 0097).
func (a *App) fail(err error, key string, args ...any) error {
	return &userError{err: err, msg: a.t(key, args...)}
}
