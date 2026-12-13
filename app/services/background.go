package services

import (
	"context"
	"errors"

	"life/core/client"
	lsync "life/core/sync"
)

// SyncInBackground runs one sync for the Android background job (decision
// 0034), with auth instead of the app's own: there the token comes from
// Java, because the Wails secure storage needs the activity. It works on
// an App whose background work was never started (opened only for the
// job) as well as on the running one, whose screens then refresh as after
// any sync.
// why says how the job ran, for the log.
func (a *App) SyncInBackground(ctx context.Context, auth client.Auth, why string) *SyncResult {
	return a.Sync.syncOnce(ctx, false, auth, why)
}

// StaticTokens are device tokens handed over by the platform, by server
// URL: the background job's, read in Java. They cannot be changed here.
type StaticTokens map[string]string

var _ lsync.Tokens = StaticTokens(nil)

var errStaticTokens = errors.New("tokens: read-only here; pair in the app")

func (t StaticTokens) Get(serverURL string) (string, error) {
	if v := t[serverURL]; v != "" {
		return v, nil
	}
	return "", lsync.ErrNoToken
}

func (StaticTokens) Set(string, string) error { return errStaticTokens }
func (StaticTokens) Delete(string) error      { return errStaticTokens }

// TokensFromStore picks the device tokens out of a platform's secure
// key-value entries (key TokenKeyPrefix + server URL).
func TokensFromStore(entries map[string]string) StaticTokens {
	out := StaticTokens{}
	for k, v := range entries {
		if len(k) > len(TokenKeyPrefix) && k[:len(TokenKeyPrefix)] == TokenKeyPrefix && v != "" {
			out[k[len(TokenKeyPrefix):]] = v
		}
	}
	return out
}
