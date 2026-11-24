//go:build windows

package desktop

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

// RunKeyPath is the per-user registry key whose values start programs at login.
const RunKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

// RunKey is a key under HKEY_CURRENT_USER; opening it needs no administrator rights.
type RunKey struct {
	path string
}

var _ Registry = RunKey{}

// NewRunKey returns the key at path under HKEY_CURRENT_USER; use RunKeyPath for the real login entries.
func NewRunKey(path string) RunKey { return RunKey{path: path} }

// Value implements Registry; a key or value that does not exist is not set.
func (key RunKey) Value(name string) (string, bool, error) {
	opened, err := registry.OpenKey(registry.CURRENT_USER, key.path, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	defer opened.Close()
	value, _, err := opened.GetStringValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return "", false, nil
	}
	return value, err == nil, err
}

// SetValue implements Registry; the key is created when it does not exist.
func (key RunKey) SetValue(name, value string) error {
	opened, _, err := registry.CreateKey(registry.CURRENT_USER, key.path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer opened.Close()
	return opened.SetStringValue(name, value)
}

// DeleteValue implements Registry.
func (key RunKey) DeleteValue(name string) error {
	opened, err := registry.OpenKey(registry.CURRENT_USER, key.path, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer opened.Close()
	if err := opened.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
