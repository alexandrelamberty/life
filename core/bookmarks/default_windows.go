//go:build windows

package bookmarks

import (
	"context"

	"golang.org/x/sys/windows/registry"
)

// DefaultBrowser returns the ID of the browser Windows opens http links
// with (the UserChoice ProgId), if Life knows it; "" otherwise.
func DefaultBrowser(_ context.Context, _ Env) string {
	k, err := registry.OpenKey(registry.CURRENT_USER,
		`Software\Microsoft\Windows\Shell\Associations\UrlAssociations\http\UserChoice`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	p, _, err := k.GetStringValue("ProgId")
	if err != nil {
		return ""
	}
	return BrowserFromProgID(p)
}
