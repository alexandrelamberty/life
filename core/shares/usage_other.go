//go:build !unix && !windows

package shares

func diskUsage(string) (Usage, error) { return Usage{}, ErrNoUsage }
