//go:build !updatetest

package selfupdate_test

import (
	"bytes"
	"testing"

	"telebrain/services/desktop/selfupdate"
)

// Feature: 更新驗簽
//
//	Scenario: 一般建置的預設來源帶釘住的發布公鑰，公鑰不空白（desktop-self-update: The published build always wants the release key）
//	  Given 一般建置
//	  When 讀預設來源
//	  Then 公鑰就是原始碼裡 releasePublicKey 解析出來的那把，且 releasePublicKey 不是空白
//
// spectra-scenario: desktop-self-update / Normal build keeps the release key
func Test_DefaultSource_CarriesThePinnedReleaseKey(t *testing.T) {
	want, err := selfupdate.ParsePublicKey(selfupdate.ReleasePublicKeyForTest)

	got := selfupdate.DefaultSource().PublicKey

	if selfupdate.ReleasePublicKeyForTest == "" || err != nil || len(want) == 0 || !bytes.Equal(got, want) {
		t.Fatalf("the default source has key %x, want %x (%v)", got, want, err)
	}
}

// Feature: 更新驗簽
//
//	Scenario: 一般建置不讀測試用的環境變數，設了也照用發布公鑰
//	  Given 一般建置，TELEBRAIN_UPDATE_TEST_API 指向本機、TELEBRAIN_UPDATE_TEST_KEY 是另一把公鑰
//	  When 讀預設來源與 PinnedKey
//	  Then 都還是發布公鑰，來源沒有換位址
//
// spectra-scenario: desktop-self-update / Normal build keeps the release key
func Test_DefaultSource_IgnoresTheTestVariables(t *testing.T) {
	other, _ := newReleaseKey(t)
	t.Setenv("TELEBRAIN_UPDATE_TEST_API", "http://127.0.0.1:9")
	t.Setenv("TELEBRAIN_UPDATE_TEST_KEY", base64Key(other))
	want, err := selfupdate.ParsePublicKey(selfupdate.ReleasePublicKeyForTest)

	source := selfupdate.DefaultSource()
	pinned, pinnedErr := selfupdate.PinnedKey()

	if err != nil || pinnedErr != nil || source.Err != nil || source.BaseURL != "" || !bytes.Equal(source.PublicKey, want) || !bytes.Equal(pinned, want) {
		t.Fatalf("source %+v, pinned %x (%v), want %x (%v)", source, pinned, pinnedErr, want, err)
	}
}
