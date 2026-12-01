//go:build windows

package proc

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// safeBatchPunctuation are the characters other than ASCII letters and digits an argument of a batch launch may hold.
// cmd.exe reads none of them as part of a command, and a batch file that passes its arguments on with %* does not expand
// the asterisk.
const safeBatchPunctuation = `._:/\-=[],*`

// Command builds the command that starts the agent CLI name in directory ("" is the directory of this process); a bare
// name gets its .cmd or .exe launcher. Every agent process must be built here.
//
// Unless Windows starts the launcher itself (.exe or .com) it may run through cmd.exe, which takes the arguments as
// command text: each argument must then consist of safe characters, and directory must not be a network path, from
// which cmd.exe moves elsewhere. A launch that breaks this is ErrUnsafeBatchLaunch and builds no command; its text
// names the flag and the character, never the value.
func Command(directory, name string, args ...string) (*exec.Cmd, error) {
	command := exec.Command(resolveCommand(name), args...)
	command.Dir = directory
	if startedDirectly(command.Path) {
		return command, nil
	}
	launcher := filepath.Base(command.Path)
	if strings.HasPrefix(directory, `\\`) || strings.HasPrefix(directory, "//") {
		return nil, fmt.Errorf("啟動檔 %s 經 cmd.exe 執行，不能以網路路徑當工作目錄，已拒絕啟動：%w", launcher, ErrUnsafeBatchLaunch)
	}
	for index, argument := range args {
		position := strings.IndexFunc(argument, unsafeInBatch)
		if position < 0 {
			continue
		}
		subject := fmt.Sprintf("第 %d 個參數", index+1)
		if index > 0 && strings.HasPrefix(args[index-1], "-") {
			subject = args[index-1] + " 後的參數"
		}
		found, _ := utf8.DecodeRuneInString(argument[position:])
		return nil, fmt.Errorf("啟動檔 %s 經 cmd.exe 執行，%s含不允許的字元 %q，已拒絕啟動：%w", launcher, subject, found, ErrUnsafeBatchLaunch)
	}
	return command, nil
}

// startedDirectly reports whether Windows runs path itself. Anything else, a batch file or a name whose extension is
// only added when it starts, counts as one cmd.exe may run.
func startedDirectly(path string) bool {
	extension := strings.ToLower(filepath.Ext(path))
	return extension == ".exe" || extension == ".com"
}

func unsafeInBatch(character rune) bool {
	switch {
	case character >= 'a' && character <= 'z', character >= 'A' && character <= 'Z', character >= '0' && character <= '9':
		return false
	}
	return !strings.ContainsRune(safeBatchPunctuation, character)
}
