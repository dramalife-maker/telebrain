package errorpkg

import (
	"errors"
	"net/http"
	"testing"
)

// Feature: typed error
//
//	Scenario: 未知錯誤包成 ErrUnknown
//	  Given 一般的 error
//	  When 呼叫 New
//	  Then 狀態碼 500、錯誤碼 ErrUnknown、訊息保留原文
func Test_New_WrapsUnknownError_AsErrUnknown(t *testing.T) {
	got := New(errors.New("boom"))

	if got.StatusCode != http.StatusInternalServerError || got.ErrorCode != ErrUnknown || got.Message != "boom" {
		t.Fatalf("New = %+v", got)
	}
}

// Feature: typed error
//
//	Scenario: ErrorCode 轉成帶預設狀態碼的 Error
//	  Given 各個 ErrorCode
//	  When 呼叫 Err
//	  Then 狀態碼與預期一致，Error() 含錯誤碼數字
func Test_ErrorCode_Err_DefaultStatus_Table(t *testing.T) {
	tests := []struct {
		name       string
		code       ErrorCode
		wantStatus int
	}{
		{name: "invalid parameter", code: ErrInvalidParameter, wantStatus: http.StatusBadRequest},
		{name: "forbidden host", code: ErrForbiddenHost, wantStatus: http.StatusForbidden},
		{name: "not found", code: ErrNotFound, wantStatus: http.StatusNotFound},
		{name: "unknown", code: ErrUnknown, wantStatus: http.StatusInternalServerError},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := testCase.code.Err()

			if got.StatusCode != testCase.wantStatus || got.ErrorCode != testCase.code {
				t.Fatalf("Err = %+v", got)
			}
		})
	}
}

// Feature: typed error
//
//	Scenario: 包裝底層錯誤並保留錯誤碼
//	  Given ErrInvalidParameter
//	  When 以 WithError 與 WithStatus 包裝
//	  Then errors.Is 仍認得該錯誤碼，訊息帶底層錯誤
func Test_Error_WithError_KeepsCodeForErrorsIs(t *testing.T) {
	got := ErrInvalidParameter.Err().WithError(errors.New("bad port")).WithStatus(http.StatusUnprocessableEntity)

	if !errors.Is(got, ErrInvalidParameter) {
		t.Fatalf("errors.Is(%v, ErrInvalidParameter) = false", got)
	}
	if got.Message != "bad port" || got.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("got %+v", got)
	}
}

// Feature: typed error
//
//	Scenario: nil 轉成成功狀態
//	  When New(nil)
//	  Then IsNil 為真
func Test_New_ReturnsNilError_NilInput(t *testing.T) {
	if !New(nil).IsNil() {
		t.Fatal("New(nil).IsNil() = false")
	}
}
