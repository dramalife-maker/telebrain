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

// Feature: 發布簽章工具
//
//	Scenario: keygen 寫出私鑰並印出公鑰，不覆蓋已有的檔案；sign 用它寫出可驗證的 .sig
//	  Given 一個空資料夾與一個執行檔
//	  When keygen 兩次到同一路徑，再用私鑰 sign 執行檔
//	  Then 第一次成功並印出 base64 公鑰，第二次失敗；.sig 用印出的公鑰驗得過那一行 checksums
//
// spectra-scenario: desktop-self-update / Signed release installs
func Test_KeygenAndSign(t *testing.T) {
	folder := t.TempDir()
	keyPath := filepath.Join(folder, "release.key")
	exe := filepath.Join(folder, "telebrain-desktop-v1.2.3-windows-amd64.exe")
	if err := os.WriteFile(exe, []byte("binary"), 0o600); err != nil {
		t.Fatal(err)
	}
	var printed bytes.Buffer

	if err := Keygen(keyPath, &printed); err != nil {
		t.Fatal(err)
	}
	again := Keygen(keyPath, &bytes.Buffer{})
	key, err := readPrivateKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	signErr := Sign(key, nil, []string{exe}, &bytes.Buffer{})
	sidecar, readErr := os.ReadFile(exe + ".sig")

	line := printed.String()
	public, parseErr := selfupdate.ParsePublicKey(line[strings.LastIndex(line, " ")+1:])
	signature, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sidecar)))
	digest := sha256.Sum256([]byte("binary"))
	if again == nil || signErr != nil || readErr != nil || parseErr != nil {
		t.Fatalf("again %v, sign %v, read %v, parse %v", again, signErr, readErr, parseErr)
	}
	if !ed25519.Verify(public, selfupdate.SignedLine("telebrain-desktop-v1.2.3-windows-amd64.exe", digest[:]), signature) {
		t.Fatalf("the sidecar %q does not verify", sidecar)
	}
}

// Feature: 發布簽章工具
//
//	Scenario: 私鑰和程式釘住的公鑰不同時拒簽，不寫 .sig
//	  Given 另一把私鑰
//	  When sign
//	  Then 回錯誤，沒有 .sig
func Test_Sign_RefusesAKeyTheBuildDoesNotPin(t *testing.T) {
	folder := t.TempDir()
	exe := filepath.Join(folder, "app.exe")
	if err := os.WriteFile(exe, []byte("binary"), 0o600); err != nil {
		t.Fatal(err)
	}
	pinned, _, _ := ed25519.GenerateKey(nil)
	_, other, _ := ed25519.GenerateKey(nil)

	err := Sign(other, pinned, []string{exe}, &bytes.Buffer{})
	_, statErr := os.Stat(exe + ".sig")

	if err == nil || !os.IsNotExist(statErr) {
		t.Fatalf("err %v, stat %v", err, statErr)
	}
}
