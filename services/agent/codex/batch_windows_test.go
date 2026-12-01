package codex_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	domain "telebrain/domain/agent"
	"telebrain/services/agent/codex"
)

// Feature: 經 cmd.exe 啟動的 codex
//
//	Scenario: npm 安裝的 codex.cmd 經 cmd.exe 執行時，prompt 裡的指令不會被執行（codex-untrusted-sandbox 1.5）
//	  Given 以 .cmd 轉呼叫假 codex 的指令，與一段想讓 cmd.exe 建立標記檔的 prompt
//	  When 在一般回合與隔離分析回合各送一次
//	  Then 沒有建立標記檔；假 codex 從 stdin 收到完整的 prompt；隔離回合帶引號的設定值經過 cmd.exe 沒有走樣
func Test_Backend_BatchCommand_PromptRunsNothing(t *testing.T) {
	for name, isolated := range map[string]bool{"ordinary": false, "isolated analysis": true} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, nil)
			directory := t.TempDir()
			shim := filepath.Join(directory, "codex.cmd")
			if err := os.WriteFile(shim, []byte("@echo off\r\n\""+os.Args[0]+"\" %*\r\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			marker := filepath.Join(directory, "injected")
			prompt := "訊息\" & echo x> " + marker + " & rem \"\n第二行"
			options := domain.OpenOptions{Cwd: directory}
			if isolated {
				options = isolatedOptions(directory)
			}
			session, err := codex.NewBackend(shim, nil).Open(t.Context(), options)
			if err != nil {
				t.Fatal(err)
			}

			_, err = session.Prompt(t.Context(), prompt)

			if _, statErr := os.Stat(marker); !os.IsNotExist(statErr) {
				t.Fatalf("a command in the prompt ran: the marker exists (%v)", statErr)
			}
			calls := h.calls()
			if err != nil || len(calls) != 1 || calls[0].Stdin != prompt {
				t.Fatalf("err = %v calls = %q", err, calls)
			}
			if isolated && (!slices.Contains(calls[0].Args, `approval_policy="never"`) || !slices.Contains(calls[0].Args, `web_search="disabled"`) || !slices.Contains(calls[0].Args, "read-only")) {
				t.Fatalf("the isolation flags changed on the way through cmd.exe: %q", calls[0].Args)
			}
		})
	}
}
