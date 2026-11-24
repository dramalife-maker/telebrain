//go:build windows

package desktop

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

// SingleInstanceName is the named mutex of the tray mode; the "-show" event beside it carries the request to show the window.
const SingleInstanceName = `Local\telebrain-go-single-instance`

const (
	showEventSuffix = "-show"
	waitSlice       = 200 * time.Millisecond
)

// ErrAlreadyRunning means another instance holds the lock; it has been asked to show its window.
var ErrAlreadyRunning = errors.New("another instance is already running")

// SingleInstance is the lock of the one running instance; it also tells when a later launch asked for the window.
// The lock and the request are a named mutex and a named event of the current logon session, so they never leave this machine.
type SingleInstance struct {
	mutex windows.Handle
	event windows.Handle
	shown chan struct{}
	stop  chan struct{}
	done  chan struct{}
	once  sync.Once
}

// AcquireSingleInstance takes the lock called name. When another instance holds it, that instance is asked to show its
// window and ErrAlreadyRunning is returned; the lock is free again once its holder has ended, however it ended.
func AcquireSingleInstance(name string) (*SingleInstance, error) {
	mutexName, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, fmt.Errorf("single instance name: %w", err)
	}
	mutex, createErr := windows.CreateMutex(nil, false, mutexName)
	if mutex == 0 {
		return nil, fmt.Errorf("create single instance mutex: %w", createErr)
	}
	showEvent, err := createShowEvent(name)
	if err != nil {
		_ = windows.CloseHandle(mutex)
		return nil, err
	}
	if errors.Is(createErr, windows.ERROR_ALREADY_EXISTS) {
		_ = windows.SetEvent(showEvent)
		_ = windows.CloseHandle(showEvent)
		_ = windows.CloseHandle(mutex)
		return nil, ErrAlreadyRunning
	}
	instance := &SingleInstance{mutex: mutex, event: showEvent, shown: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{})}
	go instance.watch()
	return instance, nil
}

func createShowEvent(name string) (windows.Handle, error) {
	eventName, err := windows.UTF16PtrFromString(name + showEventSuffix)
	if err != nil {
		return 0, fmt.Errorf("single instance event name: %w", err)
	}
	handle, createErr := windows.CreateEvent(nil, 0, 0, eventName)
	if handle == 0 {
		return 0, fmt.Errorf("create single instance event: %w", createErr)
	}
	return handle, nil
}

// watch turns each signal of the show event into a message on Shown until Release.
func (instance *SingleInstance) watch() {
	defer close(instance.done)
	for {
		select {
		case <-instance.stop:
			return
		default:
		}
		signalled, err := windows.WaitForSingleObject(instance.event, uint32(waitSlice.Milliseconds()))
		if err == nil && signalled == windows.WAIT_OBJECT_0 {
			select {
			case instance.shown <- struct{}{}:
			default:
			}
		}
	}
}

// Shown receives a value each time a later launch asked this instance to show its window.
func (instance *SingleInstance) Shown() <-chan struct{} { return instance.shown }

// Release gives the lock up.
func (instance *SingleInstance) Release() {
	instance.once.Do(func() {
		close(instance.stop)
		<-instance.done
		_ = windows.CloseHandle(instance.event)
		_ = windows.CloseHandle(instance.mutex)
	})
}
