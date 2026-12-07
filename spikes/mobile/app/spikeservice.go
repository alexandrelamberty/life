package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	mobilespike "life/spikes/mobile"
)

// tokenKey names the device token in the platform's secure storage
// (Android Keystore), which M6 would use instead of the OS keyring.
const tokenKey = "life-device-token"

// SpikeService is the only service the spike frontend calls.
type SpikeService struct{}

// dataDir is the app's private storage on Android (getFilesDir()); off-device
// the mobile API returns "", and the user config directory is used instead.
func dataDir() (string, error) {
	if d := application.Mobile.StoragePath(); d != "" {
		return d, nil
	}
	d, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "life-spike"), nil
}

// setupFile lets the settings arrive over USB instead of being typed on the
// phone (`adb push` + `run-as`, debug builds only). It is read once and
// deleted, so the token then lives only in secure storage.
const setupFile = "spike.json"

// urlFile remembers the server URL between runs.
const urlFile = "server_url"

// Run syncs once. An empty token means: use the one saved by an earlier run,
// which is how the restart check works. An empty URL means: the one from the
// last run. With both empty, a setup file, when present, supplies both.
func (s *SpikeService) Run(serverURL, token string) (string, error) {
	dir, err := dataDir()
	if err != nil {
		return "", err
	}
	if serverURL == "" && token == "" {
		if b, err := os.ReadFile(filepath.Join(dir, setupFile)); err == nil {
			var setup struct {
				ServerURL string `json:"server_url"`
				Token     string `json:"token"`
			}
			if err := json.Unmarshal(b, &setup); err != nil {
				return "", fmt.Errorf("%s: %w", setupFile, err)
			}
			serverURL, token = setup.ServerURL, setup.Token
			if err := os.Remove(filepath.Join(dir, setupFile)); err != nil {
				return "", err
			}
		}
	}
	if serverURL == "" {
		b, err := os.ReadFile(filepath.Join(dir, urlFile))
		if err != nil {
			return "", fmt.Errorf("no server URL given and none saved yet")
		}
		serverURL = string(b)
	} else if err := os.WriteFile(filepath.Join(dir, urlFile), []byte(serverURL), 0o600); err != nil {
		return "", err
	}
	secure := "secure storage: "
	if token == "" {
		v, ok, err := application.Mobile.SecureGet(tokenKey)
		switch {
		case err != nil:
			return "", fmt.Errorf("no token given and secure storage failed: %w", err)
		case !ok:
			return "", fmt.Errorf("no token given and none saved yet")
		}
		token, secure = v, secure+"token read back"
	} else if err := application.Mobile.SecureSet(tokenKey, token); err != nil {
		secure += "not saved (" + err.Error() + ")"
	} else {
		secure += "token saved"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	r, err := mobilespike.Run(ctx, dir, serverURL, token, nil)
	if err != nil {
		return "", fmt.Errorf("%w (%s/%s, %s)", err, runtime.GOOS, runtime.GOARCH, secure)
	}
	return fmt.Sprintf("%s\nserver URL %s\n%s/%s, %s\n%s", r, serverURL, runtime.GOOS, runtime.GOARCH, secure, zoneReport()), nil
}
