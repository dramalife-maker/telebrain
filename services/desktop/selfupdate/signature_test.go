package selfupdate_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"testing"

	"telebrain/services/desktop/selfupdate"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

func newReleaseKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return public, private
}

// signatureOf is the sidecar of the executable of the fake GitHub under the file name.
func signatureOf(key ed25519.PrivateKey, name string) string {
	digest := sha256.Sum256([]byte(executable))
	return selfupdate.Sign(key, name, digest[:])
}

// Feature: 更新驗簽
//
//	Scenario: 有釘住的公鑰時，簽章對的發布才算新版，下載後是 ready（desktop-self-update: Signed releases）
//	  Given 執行檔帶著發布金鑰對它 checksums.txt 那一行的簽章
//	  When 檢查並下載
//	  Then available，之後 ready
//
// spectra-scenario: desktop-self-update / Signed release installs
func Test_Check_TakesARightlySignedRelease(t *testing.T) {
	public, private := newReleaseKey(t)
	f := newSignedFixture(t, "0.16.0", &release{tag: "v0.16.1", signature: signatureOf(private, "telebrain-desktop-v0.16.1-windows-amd64.exe")}, public)

	available := f.check(t)
	if err := f.manager.Download(); err != nil {
		t.Fatal(err)
	}
	ready := f.waitState(t)

	if available.State != selfupdate.StateAvailable || available.Error != nil || ready.State != selfupdate.StateReady {
		t.Fatalf("available %+v, ready %+v", available, ready)
	}
}

// Feature: 更新驗簽
//
//	Scenario: 有釘住的公鑰時，沒有簽章、簽章壞掉、別把鑰匙簽的、或簽的是舊版檔名的發布都被拒（desktop-self-update: Signed releases）
//	  Given 這幾種發布
//	  When 檢查
//	  Then 錯誤 signature_invalid，狀態不是 available
//
// spectra-scenario: desktop-self-update / Unsigned release refused
func Test_Check_RefusesAReleaseWithoutTheRightSignature_Table(t *testing.T) {
	public, private := newReleaseKey(t)
	_, other := newReleaseKey(t)
	name := "telebrain-desktop-v0.16.1-windows-amd64.exe"
	for testName, signature := range map[string]string{
		"no signature":          "",
		"not base64":            "not a signature",
		"short":                 base64.StdEncoding.EncodeToString([]byte("short")),
		"another key":           signatureOf(other, name),
		"an older version":      signatureOf(private, "telebrain-desktop-v0.16.0-windows-amd64.exe"),
		"too long a sidecar":    signatureOf(private, name) + string(make([]byte, 2048)),
		"signed another digest": selfupdate.Sign(private, name, make([]byte, sha256.Size)),
	} {
		t.Run(testName, func(t *testing.T) {
			f := newSignedFixture(t, "0.16.0", &release{tag: "v0.16.1", signature: signature}, public)

			err := f.manager.Check(t.Context())
			status := f.manager.Status(t.Context())

			if err == nil || status.State == selfupdate.StateAvailable || status.Error == nil || status.Error.Code != selfupdate.CodeSignatureInvalid {
				t.Fatalf("err %v, status %+v", err, status)
			}
		})
	}
}

// Feature: 更新驗簽
//
//	Scenario: 沒有釘住公鑰的版本照舊只驗 SHA256，發布多帶簽章也能更新（desktop-self-update: Signed releases）
//	  Given 沒有公鑰的版本、帶簽章的發布
//	  When 檢查並下載
//	  Then available，之後 ready
//
// spectra-scenario: desktop-self-update / Build without a key ignores the signature
func Test_Check_WithoutAKeyIgnoresTheSignature(t *testing.T) {
	_, private := newReleaseKey(t)
	f := newFixture(t, "0.16.0", &release{tag: "v0.16.1", signature: signatureOf(private, "telebrain-desktop-v0.16.1-windows-amd64.exe")})

	available := f.check(t)
	if err := f.manager.Download(); err != nil {
		t.Fatal(err)
	}
	ready := f.waitState(t)

	if available.State != selfupdate.StateAvailable || ready.State != selfupdate.StateReady {
		t.Fatalf("available %+v, ready %+v", available, ready)
	}
}

// Feature: 更新驗簽
//
//	Scenario: 程式裡釘住的公鑰是空白或合法的 ed25519 公鑰；格式不對的公鑰被拒
//	  Given 程式裡的公鑰，以及長度不對、不是 base64 的公鑰
//	  When 解析
//	  Then 程式裡的可解析；其他回錯誤
func Test_ReleaseKey_Parses(t *testing.T) {
	if _, err := selfupdate.ReleaseKey(); err != nil {
		t.Fatalf("release key: %v", err)
	}
	for _, text := range []string{"abc", base64.StdEncoding.EncodeToString(make([]byte, 31)), "%%%"} {
		if _, err := selfupdate.ParsePublicKey(text); err == nil {
			t.Errorf("%q was accepted", text)
		}
	}
}

// base64Key is the public key as the release key setting writes it.
func base64Key(key ed25519.PublicKey) string { return base64.StdEncoding.EncodeToString(key) }

// Feature: 更新驗簽
//
//	Scenario: 讀不出金鑰的來源不能啟用更新，也不會退成只驗 SHA256（desktop-self-update: The published build always wants the release key）
//	  Given 一個帶 Err 的 Source（例如測試金鑰格式錯誤），公鑰是空的
//	  When 啟用自動更新並檢查
//	  Then Enable 回那個錯誤，狀態仍是 disabled，檢查回 ErrDisabled
func Test_Enable_RefusesASourceThatCannotBeRead(t *testing.T) {
	unreadable := errors.New("the test key is malformed")
	manager := selfupdate.New("0.1.0", &preferences{}, func() string { return "" })

	err := manager.Enable(updater.New(host{}), selfupdate.Source{Err: unreadable}, "app.exe")

	if !errors.Is(err, unreadable) || manager.Status(t.Context()).State != selfupdate.StateDisabled || !errors.Is(manager.Check(t.Context()), selfupdate.ErrDisabled) {
		t.Fatalf("enable %v, state %s", err, manager.Status(t.Context()).State)
	}
}
