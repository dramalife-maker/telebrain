package selfupdate

import "context"

// SetRestartForTest replaces the restart of the Wails updater, which would start the test binary as its helper.
func (manager *Manager) SetRestartForTest(restart func(context.Context) error) {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	manager.restart = restart
}

// ReleasePublicKeyForTest is the release public key written in the source.
const ReleasePublicKeyForTest = releasePublicKey
