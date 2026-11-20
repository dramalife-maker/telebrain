package command_test

import (
	"context"
	"errors"
	"testing"

	"telebrain/application/settings/command"
)

type fakeApplier struct{ err error }

func (applier fakeApplier) Apply(context.Context) error { return applier.err }

// Feature: 套用設定
//
//	Scenario: 套用結果原樣回傳（go-runtime-skeleton: Setup mode and settings API）
//	  Given 套用成功或失敗的 Applier
//	  When 呼叫 ApplyConfig
//	  Then 回傳 Applier 的結果
func Test_ApplyConfig_Handle_ReturnsApplierResult_Table(t *testing.T) {
	failure := errors.New("port busy")
	tests := []struct {
		name    string
		applier fakeApplier
		wantErr error
	}{
		{name: "success", applier: fakeApplier{}, wantErr: nil},
		{name: "failure", applier: fakeApplier{err: failure}, wantErr: failure},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			err := command.NewApplyConfig(testCase.applier).Handle(context.Background())

			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("err = %v, want %v", err, testCase.wantErr)
			}
		})
	}
}
