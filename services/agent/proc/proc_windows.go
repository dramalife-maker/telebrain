//go:build windows

package proc

import (
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// createNoWindow keeps the agent process from opening a console window.
	createNoWindow = 0x08000000
	// createNewProcessGroup puts the agent process in its own process group.
	createNewProcessGroup = 0x00000200
)

// Configure starts command in a new process group without a console window.
func Configure(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow | createNewProcessGroup}
}

// jobs holds the job object of every started process by process id.
var jobs sync.Map

// Started puts the started process in a job object that ends with every process the agent starts, so its
// children can still be ended after the agent itself has exited. Without a job TerminateTree falls back to taskkill.
func Started(command *exec.Cmd) {
	if command.Process == nil {
		return
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE},
	}
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if err != nil {
		_ = windows.CloseHandle(job)
		return
	}
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(command.Process.Pid))
	if err != nil {
		_ = windows.CloseHandle(job)
		return
	}
	defer func() { _ = windows.CloseHandle(process) }()
	if err := windows.AssignProcessToJobObject(job, process); err != nil {
		_ = windows.CloseHandle(job)
		return
	}
	jobs.Store(command.Process.Pid, job)
}

// TerminateTree ends the process of command and all of its child processes; a process that is already gone is not an error.
func TerminateTree(command *exec.Cmd) {
	if command.Process == nil {
		return
	}
	if stored, isJob := jobs.LoadAndDelete(command.Process.Pid); isJob {
		job := stored.(windows.Handle)
		_ = windows.TerminateJobObject(job, 1)
		_ = windows.CloseHandle(job)
		return
	}
	kill := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(command.Process.Pid))
	kill.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	if err := kill.Run(); err != nil {
		_ = command.Process.Kill()
	}
}

// resolveCommand finds the .cmd or .exe launcher of a bare command name.
func resolveCommand(command string) string {
	lower := strings.ToLower(command)
	for _, suffix := range []string{".exe", ".cmd", ".bat"} {
		if strings.HasSuffix(lower, suffix) {
			return command
		}
	}
	for _, suffix := range []string{".cmd", ".exe"} {
		if _, err := exec.LookPath(command + suffix); err == nil {
			return command + suffix
		}
	}
	return command
}
