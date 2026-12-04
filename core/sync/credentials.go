package sync

import (
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"
)

// The device token lives in the OS keyring (section 14: never in the config
// file): Secret Service on Linux, Keychain on macOS, Credential Manager on
// Windows. There is no file fallback (decision 0017): without a keyring,
// set LIFE_TOKEN instead.

// keyringService is the keyring service name; the account is the server URL.
const keyringService = "life-suite"

// ErrNoToken: this device has no token for the server.
var ErrNoToken = errors.New("no device token: run `life login <server-url>`")

// Tokens stores device tokens.
type Tokens interface {
	Get(serverURL string) (string, error)
	Set(serverURL, token string) error
	Delete(serverURL string) error
}

// Keyring stores tokens in the OS keyring.
type Keyring struct{}

func (Keyring) Get(serverURL string) (string, error) {
	t, err := keyring.Get(keyringService, serverURL)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNoToken
	}
	if err != nil {
		return "", fmt.Errorf("OS keyring: %w (without a keyring, set LIFE_TOKEN)", err)
	}
	return t, nil
}

func (Keyring) Set(serverURL, token string) error {
	if err := keyring.Set(keyringService, serverURL, token); err != nil {
		return fmt.Errorf("OS keyring: %w; life stores the device token only there", err)
	}
	return nil
}

func (Keyring) Delete(serverURL string) error {
	err := keyring.Delete(keyringService, serverURL)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// MockKeyring makes Keyring use an in-memory store, for tests.
func MockKeyring() { keyring.MockInit() }
