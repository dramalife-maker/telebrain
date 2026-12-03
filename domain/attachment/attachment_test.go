package attachment_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"telebrain/domain/attachment"
)

// Feature: 附件檔名
//
//	Scenario: 存檔檔名只取原檔名的最後一段，無法使用的名稱改為 attachment（go-attachments: Document attachment parity）
//	  Given 各種原檔名，含路徑分隔符、上層目錄、絕對路徑、磁碟機代號、串流名稱與控制字元
//	  When 取存檔用的安全檔名
//	  Then 只剩不含路徑分隔符的一段；空白、「.」、「..」得到 attachment
func Test_SafeName_Table(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "plain", in: "report.pdf", want: "report.pdf"},
		{name: "unicode", in: "報告 最終版.docx", want: "報告 最終版.docx"},
		{name: "empty", in: "", want: "attachment"},
		{name: "blank", in: "   ", want: "attachment"},
		{name: "dot", in: ".", want: "attachment"},
		{name: "dot dot", in: "..", want: "attachment"},
		{name: "slash parent", in: "../../etc/passwd", want: "passwd"},
		{name: "backslash parent", in: `..\..\Windows\win.ini`, want: "win.ini"},
		{name: "mixed separators", in: `a/b\c/../d.txt`, want: "d.txt"},
		{name: "absolute unix", in: "/etc/shadow", want: "shadow"},
		{name: "absolute windows", in: `C:\Windows\evil.exe`, want: "evil.exe"},
		{name: "drive relative", in: `C:evil.exe`, want: "C_evil.exe"},
		{name: "trailing slash", in: "folder/", want: "folder"},
		{name: "trailing parent", in: "folder/..", want: "attachment"},
		{name: "only separators", in: `//\\`, want: "attachment"},
		{name: "alternate data stream", in: "note.txt:hidden", want: "note.txt_hidden"},
		{name: "reserved characters", in: `a<b>c"d|e?f*g.txt`, want: "a_b_c_d_e_f_g.txt"},
		{name: "control characters", in: "a\x00b\nc.txt", want: "a_b_c.txt"},
		{name: "trailing dots and spaces", in: "name. . ", want: "name"},
		{name: "only dots after cleaning", in: " . ", want: "attachment"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := attachment.SafeName(testCase.in)

			if got != testCase.want {
				t.Fatalf("SafeName(%q) = %q, want %q", testCase.in, got, testCase.want)
			}
		})
	}
}

// Feature: 附件存放位置
//
//	Scenario: 檔案永遠落在工作目錄的 .brain/temp 之內，檔名以訊息 id 為前綴（go-attachments: Document attachment parity）
//	  Given 工作目錄與含惡意路徑的原檔名
//	  When 決定存放位置
//	  Then 存檔名是「訊息id_安全檔名」，檔案的上一層正是 <cwd>/.brain/temp，路徑不會跑出該目錄
func Test_Destination_StaysInsideTempDirectory_Table(t *testing.T) {
	cwd := t.TempDir()
	wantDir := filepath.Join(cwd, ".brain", "temp")
	names := []string{
		"report.pdf", "", "..", ".", "../../outside.txt", `..\..\outside.txt`, "/abs/outside.txt",
		`C:\outside.txt`, "sub/dir/file.txt", "name:stream", "a/../../b", "x\x00y",
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			target, err := attachment.NewTarget(cwd, "42", name)

			if err != nil {
				t.Fatal(err)
			}
			if target.Dir != wantDir || filepath.Dir(target.Path) != wantDir {
				t.Fatalf("dir %q path %q, want parent %q", target.Dir, target.Path, wantDir)
			}
			relative, relErr := filepath.Rel(wantDir, target.Path)
			if relErr != nil || strings.HasPrefix(relative, "..") || strings.ContainsAny(relative, `/\`) {
				t.Fatalf("path %q escapes %q (%q, %v)", target.Path, wantDir, relative, relErr)
			}
			if !strings.HasPrefix(target.Name, "42_") || filepath.Base(target.Path) != target.Name {
				t.Fatalf("stored name %q for path %q", target.Name, target.Path)
			}
		})
	}
}

// Feature: 附件存放位置
//
//	Scenario: 存檔名固定為「訊息id_原檔名」；沒有檔名時由呼叫端給的 file_unique_id 當檔名（go-attachments: Document attachment parity）
//	  Given 訊息 id 12345 與檔名 report.pdf
//	  When 決定存放位置
//	  Then 存檔名是 12345_report.pdf，絕對路徑在 <cwd>/.brain/temp 之下
func Test_NewTarget_NamesFileAfterMessage(t *testing.T) {
	cwd := t.TempDir()

	target, err := attachment.NewTarget(cwd, "12345", "report.pdf")

	if err != nil || target.Name != "12345_report.pdf" || target.Path != filepath.Join(cwd, ".brain", "temp", "12345_report.pdf") {
		t.Fatalf("target %+v, %v", target, err)
	}
}

// Feature: 附件存放位置
//
//	Scenario: 訊息 id 不是純數字時拒絕，避免 id 本身帶路徑（go-attachments: Document attachment parity）
//	  Given 訊息 id 含路徑分隔符或為空
//	  When 決定存放位置
//	  Then 回傳錯誤
func Test_NewTarget_RejectsNonNumericMessageID_Table(t *testing.T) {
	for _, messageID := range []string{"", "../1", `1\2`, "abc", "1 2"} {
		t.Run(messageID, func(t *testing.T) {
			_, err := attachment.NewTarget(t.TempDir(), messageID, "a.txt")

			if err == nil {
				t.Fatalf("message id %q accepted", messageID)
			}
		})
	}
}

// Feature: 附件通知
//
//	Scenario: 通知文字與 Rust 版逐字一致（go-attachments: Document attachment parity）
//	  Given 存檔名 12345_report.pdf
//	  When 組成成功與失敗通知
//	  Then 成功是「[使用者上傳了檔案：C:\work\.brain\temp\12345_report.pdf]」加換行（絕對路徑原樣）；失敗是「[附件下載失敗，agent 看不到這份檔案]」加換行
func Test_Notice_Text(t *testing.T) {
	success := attachment.Notice(`C:\work\.brain\temp\12345_report.pdf`)
	failure := attachment.FailureNotice

	if success != "[使用者上傳了檔案：C:\\work\\.brain\\temp\\12345_report.pdf]\n" {
		t.Fatalf("success notice %q", success)
	}
	if failure != "[附件下載失敗，agent 看不到這份檔案]\n" {
		t.Fatalf("failure notice %q", failure)
	}
}

// Feature: 附件下載失敗原因
//
//	Scenario: 只有 Bot API 說檔案過大才算過大，大小寫與包裝不影響（go-remaining-parity: Oversized documents fall back to the user client）
//	  Given 各種下載錯誤
//	  When 判斷是否為過大
//	  Then 含 file is too big（不分大小寫、可被包裝）為真；其他錯誤與 nil 為假
func Test_IsTooBig_Table(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"bot api text", errors.New("getFile: telegram error (HTTP 400): Bad Request: file is too big"), true},
		{"upper case", errors.New("FILE IS TOO BIG"), true},
		{"wrapped", fmt.Errorf("download: %w", errors.New("file is too big")), true},
		{"another error", errors.New("HTTP 502"), false},
		{"no error", nil, false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := attachment.IsTooBig(testCase.err); got != testCase.want {
				t.Fatalf("IsTooBig = %v, want %v", got, testCase.want)
			}
		})
	}
}
