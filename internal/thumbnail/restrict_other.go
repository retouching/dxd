//go:build !linux

package thumbnail

// restrict does nothing: only Linux can limit a process that already runs.
func restrict(int) error { return nil }
