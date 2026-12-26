//go:build !linux && !windows

package diskspace

func Available(string) (int64, bool, error) { return 0, false, nil }
