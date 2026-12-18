//go:build windows

package browsersync

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

// register points the browser's registry key at the manifest.
func register(p HostPlace) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, p.Key, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue("", p.Manifest)
}

// registered reports whether the browser's key names the manifest.
func registered(p HostPlace) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, p.Key, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue("")
	return err == nil && v == p.Manifest
}

func unregister(p HostPlace) error {
	err := registry.DeleteKey(registry.CURRENT_USER, p.Key)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}
