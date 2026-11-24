package query_test

import (
	"context"
	"errors"
	"testing"

	"telebrain/application/todosync/query"
	settingsdomain "telebrain/domain/settings"
)

type loadStub struct {
	result settingsdomain.LoadResult
	err    error
}

func (stub loadStub) Load(context.Context) (settingsdomain.LoadResult, error) {
	return stub.result, stub.err
}

func (stub loadStub) Save(context.Context, settingsdomain.Config) error { return nil }

// Feature: 同步狀態時區
//
//	Scenario: 取排程時區；設定未完成、無效或讀取失敗時回空字串（go-todo-sync: Sync engine parity）
//	  Given 時區為 Asia/Taipei 的設定、空設定、無效設定、讀取失敗
//	  When 取時區
//	  Then Asia/Taipei；其餘為空字串
func Test_SchedulerTimezone(t *testing.T) {
	config := settingsdomain.Config{}
	config.Scheduler.Timezone = "Asia/Taipei"
	cases := map[string]struct {
		stub loadStub
		want string
	}{
		"loaded":  {stub: loadStub{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}}, want: "Asia/Taipei"},
		"empty":   {stub: loadStub{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}}},
		"invalid": {stub: loadStub{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateInvalid}}},
		"failed":  {stub: loadStub{err: errors.New("locked")}},
	}

	for name, testCase := range cases {
		if got := query.NewSchedulerTimezone(testCase.stub).Timezone(t.Context()); got != testCase.want {
			t.Errorf("%s: timezone = %q", name, got)
		}
	}
}
