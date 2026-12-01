package proc

import "errors"

// ErrUnsafeBatchLaunch is a launch through a batch file that cmd.exe could read as commands, or run somewhere else.
var ErrUnsafeBatchLaunch = errors.New("unsafe launch through a batch file")
