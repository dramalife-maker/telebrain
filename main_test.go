package main

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// Feature: Double-click starts the tray build
//
//	Scenario: Double-click from Explorer（go-desktop-shell）
//	  Given 初始化完成的 main 套件
//	  When 讀取 cobra 對「由 Explorer 啟動」的提示文字
//	  Then 是空字串，cobra 因此不提示、不等待、不結束程序
//
// spectra-scenario: go-desktop-shell / Double-click from Explorer
func Test_Main_ExplorerLaunch_HasNoCommandLineNotice(t *testing.T) {
	if cobra.MousetrapHelpText != "" {
		t.Fatalf("cobra.MousetrapHelpText = %q, want empty", cobra.MousetrapHelpText)
	}
}

// Feature: Double-click starts the tray build
//
//	Scenario: cobra 拒絕命令列時，錯誤交給回報函式（go-desktop-shell: Early failure is visible）
//	  Given 不認得的旗標或過多的參數
//	  When 執行命令列
//	  Then 回傳錯誤，回報函式收到同一個命令列與錯誤各一次
//
// spectra-scenario: go-desktop-shell / Early failure is visible
func Test_Main_RejectedCommandLine_IsReported(t *testing.T) {
	for name, arguments := range map[string][]string{
		"unknown flag":       {"--no-such-flag"},
		"too many arguments": {"first.db", "second.db"},
	} {
		t.Run(name, func(t *testing.T) {
			var reported []error
			var line []string

			err := execute(arguments, func(received []string, failure error) {
				line, reported = received, append(reported, failure)
			})

			if err == nil || len(reported) != 1 || reported[0] != err || strings.Join(line, " ") != strings.Join(arguments, " ") {
				t.Fatalf("err %v, reported %v, command line %q", err, reported, line)
			}
		})
	}
}
