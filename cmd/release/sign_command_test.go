//go:build !updatetest

package releasecmd

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// runRelease runs the release command with arguments and returns its error.
func runRelease(t *testing.T, arguments ...string) error {
	t.Helper()
	Command.SetArgs(arguments)
	Command.SetOut(&bytes.Buffer{})
	Command.SetErr(&bytes.Buffer{})
	t.Cleanup(func() { Command.SetArgs(nil) })
	return Command.Execute()
}

// Feature: 發布簽章工具
//
//	Scenario: 一般建置的 sign 只收釘住的發布私鑰，環境變數換不掉（desktop-self-update: The published build always wants the release key）
//	  Given 一把不是發布金鑰的私鑰，一般建置，測試金鑰變數指向它的公鑰
//	  When 執行 release sign
//	  Then 被拒絕，沒有寫 .sig
//
// spectra-scenario: desktop-self-update / Normal build keeps the release key
func Test_SignCommand_OfANormalBuildWantsTheReleaseKey(t *testing.T) {
	folder := t.TempDir()
	keyPath, exe := filepath.Join(folder, "other.key"), filepath.Join(folder, "app.exe")
	if err := os.WriteFile(exe, []byte("binary"), 0o600); err != nil {
		t.Fatal(err)
	}
	var printed bytes.Buffer
	if err := Keygen(keyPath, &printed); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TELEBRAIN_UPDATE_TEST_API", "http://127.0.0.1:9")
	t.Setenv("TELEBRAIN_UPDATE_TEST_KEY", printed.String()[bytes.LastIndexByte(printed.Bytes(), ' ')+1:])

	err := runRelease(t, "sign", "--key", keyPath, exe)

	if _, statErr := os.Stat(exe + ".sig"); err == nil || statErr == nil {
		t.Fatalf("sign error %v, sidecar error %v", err, statErr)
	}
}
