//go:build !windows

package browsersync

// Outside Windows a browser finds the manifest by its file alone.
func register(HostPlace) error   { return nil }
func registered(HostPlace) bool  { return true }
func unregister(HostPlace) error { return nil }
