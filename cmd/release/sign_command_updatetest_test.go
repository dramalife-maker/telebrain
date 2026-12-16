//go:build updatetest

package releasecmd

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"telebrain/services/desktop/selfupdate"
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
//	Scenario: updatetest 建置的 sign 用測試金鑰，只在假 API 是本機位址時；否則仍只收發布私鑰（desktop-self-update: The published build always wants the release key）
//	  Given 一把臨時私鑰，TELEBRAIN_UPDATE_TEST_KEY 是它的公鑰
//	  When 在假 API 是本機位址、沒設假 API、測試金鑰格式錯誤三種情況執行 release sign
//	  Then 第一種寫出驗得過的 .sig，第二種被拒絕，第三種回錯誤；後兩種沒有 .sig
//
// spectra-scenario: desktop-self-update / Test build takes the test key on loopback only
func Test_SignCommand_UsesTheTestKeyOnLoopbackOnly(t *testing.T) {
	folder := t.TempDir()
	keyPath, exe := filepath.Join(folder, "test.key"), filepath.Join(folder, "app.exe")
	if err := os.WriteFile(exe, []byte("binary"), 0o600); err != nil {
		t.Fatal(err)
	}
	var printed bytes.Buffer
	if err := Keygen(keyPath, &printed); err != nil {
		t.Fatal(err)
	}
	line := strings.TrimSpace(printed.String())
	testKey := line[strings.LastIndex(line, " ")+1:]
	t.Setenv("TELEBRAIN_UPDATE_TEST_KEY", testKey)
	sidecarExists := func() bool { _, err := os.Stat(exe + ".sig"); return err == nil }

	t.Setenv("TELEBRAIN_UPDATE_TEST_API", "")
	withoutAPI := runRelease(t, "sign", "--key", keyPath, exe)
	refusedWithoutAPI := !sidecarExists()
	t.Setenv("TELEBRAIN_UPDATE_TEST_KEY", "not a key")
	t.Setenv("TELEBRAIN_UPDATE_TEST_API", "http://127.0.0.1:9")
	malformed := runRelease(t, "sign", "--key", keyPath, exe)
	refusedMalformed := !sidecarExists()
	t.Setenv("TELEBRAIN_UPDATE_TEST_KEY", testKey)
	onLoopback := runRelease(t, "sign", "--key", keyPath, exe)

	if withoutAPI == nil || !refusedWithoutAPI || malformed == nil || !refusedMalformed || onLoopback != nil {
		t.Fatalf("without a fake API %v (no sidecar %v), malformed key %v (no sidecar %v), loopback %v", withoutAPI, refusedWithoutAPI, malformed, refusedMalformed, onLoopback)
	}
	public, err := selfupdate.ParsePublicKey(testKey)
	sidecar, readErr := os.ReadFile(exe + ".sig")
	signature, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sidecar)))
	digest := sha256.Sum256([]byte("binary"))
	if err != nil || readErr != nil || !ed25519.Verify(public, selfupdate.SignedLine("app.exe", digest[:]), signature) {
		t.Fatalf("the sidecar does not verify with the test key: %v %v", err, readErr)
	}
}
