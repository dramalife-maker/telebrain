package query_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"telebrain/application/attachment/query"
	settingsdomain "telebrain/domain/settings"
)

type settingsStub struct {
	result settingsdomain.LoadResult
	err    error
}

func (stub settingsStub) Load(context.Context) (settingsdomain.LoadResult, error) {
	return stub.result, stub.err
}

func (stub settingsStub) Save(context.Context, settingsdomain.Config) error { return nil }

func loaded(hours uint64) settingsdomain.LoadResult {
	config := settingsdomain.Config{}
	config.Brain.DocDownloadRetentionHours = hours
	return settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}
}

// Feature: 下載保留期限
//
//	Scenario: 保留期限每次都從目前儲存的設定讀取（go-attachments: Download retention cleanup parity）
//	  Given 設定保留 168 小時，之後改成 24 小時
//	  When 讀兩次保留期限
//	  Then 先是 168 小時，再是 24 小時
func Test_GetRetention_ReadsStoredSettingEachTime(t *testing.T) {
	stub := &settingsStub{result: loaded(168)}
	retention := query.NewGetRetention(stub)

	first, firstErr := retention.Handle(t.Context())
	stub.result = loaded(24)
	second, secondErr := retention.Handle(t.Context())

	if firstErr != nil || secondErr != nil || first != 168*time.Hour || second != 24*time.Hour {
		t.Fatalf("first %v (%v), second %v (%v)", first, firstErr, second, secondErr)
	}
}

// Feature: 下載保留期限
//
//	Scenario: 設定尚未完成、無效或讀取失敗時回錯誤，不給保留期限（go-attachments: Download retention cleanup parity）
//	  Given 沒有設定、設定無效、讀取失敗
//	  When 讀保留期限
//	  Then 都回錯誤；沒有設定時是 ErrNoSettings
func Test_GetRetention_WithoutUsableSettings_Fails(t *testing.T) {
	tests := []struct {
		name string
		stub settingsStub
		want error
	}{
		{name: "empty", stub: settingsStub{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}}, want: query.ErrNoSettings},
		{name: "invalid", stub: settingsStub{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateInvalid, Reason: "bad"}}, want: query.ErrNoSettings},
		{name: "read failure", stub: settingsStub{err: errors.New("database is locked")}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := query.NewGetRetention(testCase.stub).Handle(t.Context())

			if err == nil || (testCase.want != nil && !errors.Is(err, testCase.want)) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}
