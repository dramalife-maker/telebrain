//go:build updatetest

package selfupdate_test

import (
	"bytes"
	"testing"

	"telebrain/services/desktop/selfupdate"
)

// Feature: 更新驗簽
//
//	Scenario: updatetest 建置只在假 API 是本機位址時換用測試公鑰；其他情況用發布公鑰；格式錯誤是錯誤、不是不驗簽（desktop-self-update: The published build always wants the release key）
//	  Given 發布公鑰與另一把測試公鑰，各種 TELEBRAIN_UPDATE_TEST_API 與 TELEBRAIN_UPDATE_TEST_KEY 的組合
//	  When 讀預設來源與 PinnedKey
//	  Then 如各列
//
// spectra-scenario: desktop-self-update / Test build takes the test key on loopback only
func Test_TestKey_OnlyOnLoopback_Table(t *testing.T) {
	release, err := selfupdate.ParsePublicKey(selfupdate.ReleasePublicKeyForTest)
	if err != nil {
		t.Fatal(err)
	}
	testKey, _ := newReleaseKey(t)
	tests := []struct {
		name, api, key string
		want           []byte
		wantBase       string
		wantErr        bool
	}{
		{name: "loopback with a test key", api: "http://127.0.0.1:8123", key: base64Key(testKey), want: testKey, wantBase: "http://127.0.0.1:8123"},
		{name: "loopback without a test key", api: "http://127.0.0.1:8123", want: release, wantBase: "http://127.0.0.1:8123"},
		{name: "no fake API", key: base64Key(testKey), want: release},
		{name: "fake API that is not loopback", api: "http://example.com:8123", key: base64Key(testKey), want: release},
		{name: "malformed key on loopback", api: "http://127.0.0.1:8123", key: "not a key", wantErr: true},
		{name: "malformed key without a fake API is not read", key: "not a key", want: release},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("TELEBRAIN_UPDATE_TEST_API", test.api)
			t.Setenv("TELEBRAIN_UPDATE_TEST_KEY", test.key)

			source := selfupdate.DefaultSource()
			pinned, err := selfupdate.PinnedKey()

			if test.wantErr {
				if source.Err == nil || err == nil || len(source.PublicKey) != 0 {
					t.Fatalf("source %+v and pinned %x (%v) accept a malformed key", source, pinned, err)
				}
				return
			}
			if source.Err != nil || err != nil || source.BaseURL != test.wantBase || !bytes.Equal(source.PublicKey, test.want) || !bytes.Equal(pinned, test.want) {
				t.Fatalf("source %+v, pinned %x (%v), want %x", source, pinned, err, test.want)
			}
		})
	}
}
