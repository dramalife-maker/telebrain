package servercmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// defaultTray is "true" in the build that starts the system tray without a flag (make build-desktop injects it with
// -ldflags "-X telebrain/cmd/server.defaultTray=true"); the console build leaves it empty.
var defaultTray string

// trayFlagName is the flag that asks for the tray mode.
const trayFlagName = "tray"

// telebrainFileName is the name of the database file beside the executable.
const telebrainFileName = "telebrain.db"

// startup is how the command line asks the process to run.
type startup struct {
	// Tray runs the Windows system tray resident mode.
	Tray bool
	// DBPath is the SQLite file the process uses.
	DBPath string
}

// hostEnvironment is what resolveStartup asks the machine.
type hostEnvironment struct {
	// executable is the path of the running executable with symbolic links resolved.
	executable func() (string, error)
	// checkWritable reports why files cannot be created in the directory, or nil.
	checkWritable func(directory string) error
}

// systemHost is the running machine.
func systemHost() hostEnvironment {
	return hostEnvironment{executable: executablePath, checkWritable: checkWritable}
}

// trayRequested says whether the tray mode starts: --tray (or --tray=false) decides when it was given, otherwise the
// build default does.
func trayRequested(flagValue, flagChanged bool, buildDefault string) bool {
	if flagChanged {
		return flagValue
	}
	return buildDefault == "true"
}

// trayLaunch is trayRequested for a raw command line: the last readable --tray before "--" decides.
func trayLaunch(arguments []string, buildDefault string) bool {
	var value, changed bool
	for _, argument := range arguments {
		if argument == "--" {
			break
		}
		name, text, hasValue := strings.Cut(argument, "=")
		if name != "--"+trayFlagName {
			continue
		}
		if !hasValue {
			value, changed = true, true
		} else if parsed, err := strconv.ParseBool(text); err == nil {
			value, changed = parsed, true
		}
	}
	return trayRequested(value, changed, buildDefault)
}

// executablePath is the path of the running executable, with symbolic links resolved.
func executablePath() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

// checkWritable creates a file in directory and removes it again.
func checkWritable(directory string) error {
	probe, err := os.CreateTemp(directory, ".telebrain-write-check-*")
	if err != nil {
		return err
	}
	name := probe.Name()
	closeErr := probe.Close()
	if removeErr := os.Remove(name); removeErr != nil {
		return removeErr
	}
	return closeErr
}

// resolveStartup reads the tray decision and the optional positional database path. A positional path wins; without
// one the foreground default is telebrain.db in the working directory and the tray default is telebrain.db in the
// directory of the executable, which must be writable.
func resolveStartup(tray bool, arguments []string, host hostEnvironment) (startup, error) {
	if len(arguments) > 0 {
		return startup{Tray: tray, DBPath: arguments[0]}, nil
	}
	if !tray {
		return startup{DBPath: defaultDBPath}, nil
	}
	executable, err := host.executable()
	if err != nil {
		return startup{}, fmt.Errorf("找不到 telebrain 執行檔所在的資料夾：%w", err)
	}
	directory := filepath.Dir(executable)
	if err := host.checkWritable(directory); err != nil {
		return startup{}, fmt.Errorf("telebrain 所在的資料夾 %s 無法寫入（%w）；請把程式放到可寫入的資料夾，或在命令列指定資料庫路徑", directory, err)
	}
	return startup{Tray: true, DBPath: filepath.Join(directory, telebrainFileName)}, nil
}
