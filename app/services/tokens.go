package services

import (
	"fmt"

	lsync "life/core/sync"
)

// TokenKeyPrefix starts the key of a device token in SecureStore: the key is
// the prefix and the server URL. The Android background job reads the
// tokens by this prefix in Java (decision 0034), so it must not change.
const TokenKeyPrefix = "life-token:"

// SecureStore is a platform's encrypted key-value storage: the Android
// Keystore through Wails (application.Mobile.SecureGet/Set/Delete).
type SecureStore interface {
	SecureGet(key string) (value string, found bool, err error)
	SecureSet(key, value string) error
	SecureDelete(key string) error
}

// SecureTokens keeps device tokens in a SecureStore instead of the OS
// keyring, which Android does not have. It implements sync.Tokens.
type SecureTokens struct{ Store SecureStore }

var _ lsync.Tokens = SecureTokens{}

func (t SecureTokens) Get(serverURL string) (string, error) {
	v, ok, err := t.Store.SecureGet(TokenKeyPrefix + serverURL)
	switch {
	case err != nil:
		return "", fmt.Errorf("secure storage: %w", err)
	case !ok || v == "":
		return "", lsync.ErrNoToken
	}
	return v, nil
}

func (t SecureTokens) Set(serverURL, token string) error {
	if err := t.Store.SecureSet(TokenKeyPrefix+serverURL, token); err != nil {
		return fmt.Errorf("secure storage: %w", err)
	}
	return nil
}

func (t SecureTokens) Delete(serverURL string) error {
	if err := t.Store.SecureDelete(TokenKeyPrefix + serverURL); err != nil {
		return fmt.Errorf("secure storage: %w", err)
	}
	return nil
}
