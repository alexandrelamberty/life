package bookmarks

import "strings"

// BrowserFromDesktopID maps a freedesktop application ID, as
// `xdg-settings get default-web-browser` prints it (firefox-esr.desktop,
// org.mozilla.firefox.desktop, brave-browser.desktop…), to a browser ID;
// "" when Life does not know it.
func BrowserFromDesktopID(id string) string {
	id = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(id), ".desktop"))
	switch {
	case strings.Contains(id, "firefox"):
		return "firefox"
	case strings.Contains(id, "google-chrome"), strings.Contains(id, "com.google.chrome"):
		return "chrome"
	case strings.Contains(id, "chromium"):
		return "chromium"
	case strings.Contains(id, "brave"):
		return "brave"
	case strings.Contains(id, "microsoft-edge"), strings.Contains(id, "com.microsoft.edge"):
		return "edge"
	case strings.Contains(id, "vivaldi"):
		return "vivaldi"
	}
	return ""
}

// BrowserFromProgID maps the ProgId Windows keeps for http links
// (FirefoxURL-308046B0AF4A39CB, ChromeHTML, MSEdgeHTM…) to a browser ID; ""
// when Life does not know it.
func BrowserFromProgID(p string) string {
	p = strings.ToLower(strings.TrimSpace(p))
	switch {
	case strings.HasPrefix(p, "firefoxurl"):
		return "firefox"
	case strings.HasPrefix(p, "chromehtml"):
		return "chrome"
	case strings.HasPrefix(p, "chromiumhtm"):
		return "chromium"
	case strings.HasPrefix(p, "bravehtml"):
		return "brave"
	case strings.HasPrefix(p, "msedgehtm"):
		return "edge"
	case strings.HasPrefix(p, "vivaldihtm"):
		return "vivaldi"
	}
	return ""
}

// browserFromMimeapps reads the http handler of a mimeapps.list: the
// first entry of x-scheme-handler/http under [Default Applications].
func browserFromMimeapps(text string) string {
	in := false
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") {
			in = l == "[Default Applications]"
			continue
		}
		if k, v, ok := strings.Cut(l, "="); in && ok && strings.TrimSpace(k) == "x-scheme-handler/http" {
			first, _, _ := strings.Cut(v, ";")
			return BrowserFromDesktopID(first)
		}
	}
	return ""
}
