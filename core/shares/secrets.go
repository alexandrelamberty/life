package shares

import (
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"
)

// Secrets keeps the shares' passwords, by share name.
type Secrets interface {
	Get(name string) (string, error) // ErrPassword when there is none
	Set(name, password string) error
	Delete(name string) error
}

// keyringService is the OS keyring's service for share passwords; the
// account is the share's name.
const keyringService = "life-suite-share"

// Keyring keeps passwords in the OS keyring (Secret Service, macOS
// Keychain, Windows Credential Manager), like the device token.
type Keyring struct{}

func (Keyring) Get(name string) (string, error) {
	p, err := keyring.Get(keyringService, name)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrPassword
	}
	if err != nil {
		return "", fmt.Errorf("OS keyring: %w", err)
	}
	return p, nil
}

func (Keyring) Set(name, password string) error {
	if err := keyring.Set(keyringService, name, password); err != nil {
		return fmt.Errorf("OS keyring: %w; share passwords are kept only there", err)
	}
	return nil
}

func (Keyring) Delete(name string) error {
	err := keyring.Delete(keyringService, name)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// Memory keeps passwords in memory: the Android background job's, handed
// over from Java, and tests'.
type Memory map[string]string

func (m Memory) Get(name string) (string, error) {
	if p, ok := m[name]; ok {
		return p, nil
	}
	return "", ErrPassword
}

func (m Memory) Set(name, password string) error { m[name] = password; return nil }
func (m Memory) Delete(name string) error        { delete(m, name); return nil }
