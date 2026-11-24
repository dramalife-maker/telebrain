package desktop

import "fmt"

// AutoStartValueName is the name of the registry value that starts the application at login.
const AutoStartValueName = "telebrain"

// Registry is the registry key that holds the auto-start value.
type Registry interface {
	// Value reads a string value; the boolean is false when it is not set.
	Value(name string) (string, bool, error)
	SetValue(name, value string) error
	// DeleteValue removes a value; a value that is not set is not an error.
	DeleteValue(name string) error
}

// AutoStart turns the start of the tray mode at login on and off.
type AutoStart struct {
	registry   Registry
	executable string
}

// NewAutoStart creates the switch; executable is the full path of the running executable.
func NewAutoStart(registry Registry, executable string) *AutoStart {
	return &AutoStart{registry: registry, executable: executable}
}

// Enabled reports whether the registry holds the auto-start value.
func (autoStart *AutoStart) Enabled() (bool, error) {
	_, isSet, err := autoStart.registry.Value(AutoStartValueName)
	if err != nil {
		return false, fmt.Errorf("read the auto-start value: %w", err)
	}
	return isSet, nil
}

// Set writes the value (the quoted executable path followed by --tray) or removes it.
func (autoStart *AutoStart) Set(enabled bool) error {
	if !enabled {
		if err := autoStart.registry.DeleteValue(AutoStartValueName); err != nil {
			return fmt.Errorf("remove the auto-start value: %w", err)
		}
		return nil
	}
	if err := autoStart.registry.SetValue(AutoStartValueName, `"`+autoStart.executable+`" --tray`); err != nil {
		return fmt.Errorf("write the auto-start value: %w", err)
	}
	return nil
}
