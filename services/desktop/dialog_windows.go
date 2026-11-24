//go:build windows

package desktop

import "golang.org/x/sys/windows"

// ShowMessage shows a modal message box and returns when the operator closes it; it can be called from any thread.
func ShowMessage(title, message string, isError bool) {
	text, err := windows.UTF16PtrFromString(message)
	if err != nil {
		return
	}
	caption, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	style := uint32(windows.MB_OK | windows.MB_ICONINFORMATION)
	if isError {
		style = windows.MB_OK | windows.MB_ICONERROR
	}
	_, _ = windows.MessageBox(0, text, caption, style)
}

// FreeConsole detaches the process from its console window; the call is harmless when there is none.
func FreeConsole() {
	_, _, _ = windows.NewLazySystemDLL("kernel32.dll").NewProc("FreeConsole").Call()
}
