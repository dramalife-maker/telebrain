package proc_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"telebrain/services/agent/proc"
)

// argvFileEnv turns the test binary into a program that writes its arguments to the named file.
const argvFileEnv = "TELEBRAIN_TEST_ARGV_FILE"

func init() {
	if path := os.Getenv(argvFileEnv); path != "" {
		content, _ := json.Marshal(os.Args[1:])
		_ = os.WriteFile(path, content, 0o600)
		os.Exit(0)
	}
}

// batchShim writes a batch file called name in directory that passes its arguments on to the test binary the way an
// npm launcher does.
func batchShim(t *testing.T, directory, name string) string {
	t.Helper()
	path := filepath.Join(directory, name)
	content := "@ECHO off\r\nGOTO start\r\n:find_dp0\r\nSET dp0=%~dp0\r\nEXIT /b\r\n:start\r\nSETLOCAL\r\nCALL :find_dp0\r\nSET \"_prog=" + os.Args[0] + "\"\r\n\r\n" +
		"endLocal & goto #_undefined_# 2>NUL || title %COMSPEC% & \"%_prog%\"  %*\r\n"
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// Feature: 批次啟動檔的參數總閘
//
//	Scenario: 啟動檔是批次檔時，任一參數含不安全字元就拒絕（go-agent-backends: Batch launchers refuse unsafe arguments）
//	  Given .cmd 與 .bat 啟動檔
//	  When 參數分別含 & | < > ^ " % ! ( ) ; ' 反引號、空白、tab、換行、非 ASCII 字元
//	  Then 每一個都回 ErrUnsafeBatchLaunch 且沒有指令；錯誤訊息指出旗標與字元，不回顯整個參數值
//
// spectra-scenario: go-agent-backends / Model name with a shell metacharacter
func Test_Command_BatchRefusesUnsafeArguments(t *testing.T) {
	directory := t.TempDir()
	for _, name := range []string{"tool.cmd", "tool.bat", "TOOL2.CMD"} {
		shim := batchShim(t, directory, name)
		for _, character := range []string{"&", "|", "<", ">", "^", "\"", "%", "!", "(", ")", ";", "'", "`", " ", "\t", "\n", "\r", "模"} {
			command, err := proc.Command("", shim, "--model", "secret"+character+"value")

			if !errors.Is(err, proc.ErrUnsafeBatchLaunch) || command != nil || !strings.Contains(err.Error(), "--model") || strings.Contains(err.Error(), "secret") {
				t.Fatalf("%s with %q: command %v, err %v", name, character, command, err)
			}
		}
	}
}

// Feature: 批次啟動檔的參數總閘
//
//	Scenario: 安全字元組成的參數放行，經 cmd.exe 原樣送達，* 不被展開成檔名（go-agent-backends: Batch launchers refuse unsafe arguments）
//	  Given 與 npm 啟動檔同樣用 %* 轉送的 .cmd，工作目錄裡有符合 mcp__* 的檔案
//	  When 以 telebrain 實際使用的各種參數啟動
//	  Then 程式收到的參數與傳入的完全相同
//
// spectra-scenario: go-agent-backends / Ordinary arguments still launch
func Test_Command_BatchForwardsSafeArgumentsLiterally(t *testing.T) {
	directory := t.TempDir()
	for _, file := range []string{"mcp__first", "mcp__second", "a.txt"} {
		if err := os.WriteFile(filepath.Join(directory, file), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	shim := batchShim(t, directory, "tool.cmd")
	report := filepath.Join(t.TempDir(), "argv.json")
	args := []string{"--allowedTools", "mcp__*", "*", "*.txt", "--model", "claude-opus-4-1[1m]", "-m", "openai/gpt-5.5:high",
		"-c", "approval_policy=never", "-c", "mcp_servers.telebrain.url=http://127.0.0.1:8765/mcp", "--disable", "shell_tool", "a,b", "x=y=z", `C:\tools\x`, "-"}

	command, err := proc.Command(directory, shim, args...)
	if err != nil {
		t.Fatal(err)
	}
	command.Env = append(os.Environ(), argvFileEnv+"="+report)
	if output, runErr := command.CombinedOutput(); runErr != nil {
		t.Fatalf("run: %v %s", runErr, output)
	}

	var got []string
	content, err := os.ReadFile(report)
	if err != nil || json.Unmarshal(content, &got) != nil || !slices.Equal(got, args) {
		t.Fatalf("err %v\ngot  %q\nwant %q", err, got, args)
	}
}

// Feature: 批次啟動檔的參數總閘
//
//	Scenario: 不寫副檔名或寫法不同的批次檔一樣受檢查；.exe 不受限制（go-agent-backends: Batch launchers refuse unsafe arguments）
//	  Given 只有 .bat 的指令名在 PATH 上、相對於工作目錄且沒寫副檔名的啟動檔、檔名後面多一個點的啟動檔，以及一個 .exe
//	  When 帶不安全的參數啟動
//	  Then 前三種被拒絕；.exe 放行
func Test_Command_BatchCannotBeNamedAroundTheCheck(t *testing.T) {
	directory := t.TempDir()
	batchShim(t, directory, "onlybat.bat")
	batchShim(t, directory, "relative.cmd")
	shim := batchShim(t, directory, "dotted.cmd")
	t.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))

	for _, launch := range []struct{ directory, name string }{{"", "onlybat"}, {directory, `.\relative`}, {"", shim + "."}, {"", shim + " "}} {
		if _, err := proc.Command(launch.directory, launch.name, "x&y"); !errors.Is(err, proc.ErrUnsafeBatchLaunch) {
			t.Errorf("%q in %q: err = %v", launch.name, launch.directory, err)
		}
	}
	if command, err := proc.Command("", os.Args[0], "x&y", "two words"); err != nil || command == nil {
		t.Errorf("an .exe: command %v, err %v", command, err)
	}
}

// Feature: 批次啟動檔的參數總閘
//
//	Scenario: 批次啟動檔不能以網路路徑當工作目錄（agent-argv-hardening 1.3：拿掉 -C 後工作目錄只靠行程）
//	  Given 工作目錄是 UNC 路徑
//	  When 啟動批次檔與 .exe
//	  Then 批次檔被拒絕（cmd.exe 會改用別的目錄）；.exe 放行
func Test_Command_BatchRefusesAUNCDirectory(t *testing.T) {
	shim := batchShim(t, t.TempDir(), "tool.cmd")

	_, batchErr := proc.Command(`\\server\share\project`, shim, "-")
	_, exeErr := proc.Command(`\\server\share\project`, os.Args[0], "-")

	if !errors.Is(batchErr, proc.ErrUnsafeBatchLaunch) || exeErr != nil {
		t.Fatalf("batch %v, exe %v", batchErr, exeErr)
	}
}
