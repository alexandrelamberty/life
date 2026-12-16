package services

import "testing"

func TestLanguage(t *testing.T) {
	e := newEnv(t)
	e.vars["LANG"] = "de_DE.UTF-8"
	a, _ := newApp(t, e, nil)
	s := must[*Settings](t)(a.Settings.Get())
	if s.Language != "en" || s.SystemLanguage != "en" || len(s.Languages) < 2 {
		t.Fatalf("German system: %q %q %v", s.Language, s.SystemLanguage, s.Languages)
	}
	e.vars["LANG"] = "fr_BE.UTF-8"
	if got := a.Lang(); got != "fr" {
		t.Errorf("French LANG: %q", got)
	}
	// LANG comes before the web view's languages: WebKitGTK says en-US
	// when LANG's locale is not installed.
	if err := a.Settings.SetSystemLanguages([]string{"en-US"}); err != nil {
		t.Fatal(err)
	}
	if got := a.Lang(); got != "fr" {
		t.Errorf("French LANG, web view en-US: %q", got)
	}
	// Without LANG (Android, Windows, macOS) the web view's languages count.
	e.vars["LANG"] = ""
	if err := a.Settings.SetSystemLanguages([]string{"en-GB", "fr"}); err != nil {
		t.Fatal(err)
	}
	if got := a.Lang(); got != "en" {
		t.Errorf("web view en-GB: %q", got)
	}
	e.vars["LANG"] = "C.UTF-8"
	if err := a.Settings.SetSystemLanguages([]string{"fr-BE"}); err != nil {
		t.Fatal(err)
	}
	if got := a.Lang(); got != "fr" {
		t.Errorf("LANG C, web view fr-BE: %q", got)
	}
	if err := a.Settings.SetSystemLanguages([]string{"en-GB", "fr"}); err != nil {
		t.Fatal(err)
	}
	// The device's choice wins; SetPrefs keeps the system's languages.
	p := must[Prefs](t)(a.Settings.Prefs())
	p.Language, p.SystemLanguages = "fr", nil
	if err := a.Settings.SetPrefs(p); err != nil {
		t.Fatal(err)
	}
	s = must[*Settings](t)(a.Settings.Get())
	if s.Language != "fr" || s.SystemLanguage != "en" || len(s.Prefs.SystemLanguages) != 2 {
		t.Errorf("chosen French: %q %q %v", s.Language, s.SystemLanguage, s.Prefs.SystemLanguages)
	}
	if got := a.t("language.name"); got != "Français" {
		t.Errorf("t = %q", got)
	}
	// A language the apps do not speak is the system's.
	p.Language = "xx"
	if err := a.Settings.SetPrefs(p); err != nil {
		t.Fatal(err)
	}
	if p := must[Prefs](t)(a.Settings.Prefs()); p.Language != "" {
		t.Errorf("unknown language kept: %q", p.Language)
	}
}
