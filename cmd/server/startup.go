package servercmd

import (
	"errors"
	"path/filepath"
)

// startup is how the command line asks the process to run.
type startup struct {
	// Tray runs the Windows system tray resident mode.
	Tray bool
	// DBPath is the SQLite file the process uses.
	DBPath string
}

// resolveStartup reads the --tray flag and the optional positional database path. A positional path wins;
// without one the foreground default is telebrain.db and the tray default is <appData>\telebrain\telebrain.db.
func resolveStartup(tray bool, arguments []string, appData string) (startup, error) {
	if len(arguments) > 0 {
		return startup{Tray: tray, DBPath: arguments[0]}, nil
	}
	if !tray {
		return startup{DBPath: defaultDBPath}, nil
	}
	if appData == "" {
		return startup{}, errors.New("tray mode needs a database path: APPDATA is not set")
	}
	return startup{Tray: true, DBPath: filepath.Join(appData, "telebrain", "telebrain.db")}, nil
}
