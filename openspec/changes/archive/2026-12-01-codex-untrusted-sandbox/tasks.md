## 0. 擁有者確認

- [x] 0.1 擁有者原本選 A（唯讀沙盒、可讀整台電腦）。2026-11-30 五號實測推翻了安全前提，擁有者改選 A'：只做分類與分析回合、完全拿掉 shell 和內建工具、建議討論不支援 Codex。
- [x] 0.2 原方案的驗證（codex-cli 0.166.0）已經完成，結果見 proposal 的 Why；結論是原方案不可行。

## 1. 實作

- [x] 1.1 補驗證（2026-12-01 五號，codex-cli 0.166.0）：`--ignore-user-config` 有效（config.toml 的 MCP 不掛、登入仍讀 CODEX_HOME）；`--disable` 拿不掉 exec／apply_patch，可探測檔案存在與行內容；AGENTS.md 與技能清單仍進模型。擁有者接受殘留風險，只用旗標，見 proposal。
- [x] 1.2 落實 Requirement「Codex runs isolated inbox analysis turns without shell or write access」：
  - 回合選項區分「隔離分析回合」；codex backend 依此換成新參數，並保證這種回合只開新 thread、不 resume。
  - 這些回合不掛 telebrain MCP（不沿用排程 run token，它含 send_message、send_file）。
  - 閘門宣告：codex 只接受隔離分析回合；討論回合與 kiro 照舊拒絕。
  - `RequireGated` 要求 `EnforcesPermissionGate` 與「每個工具都徵詢」兩個宣告；codex 不可直接宣告為真，隔離分析回合走另一條判斷（與 `OwnPrompt` 分開），其他不可信回合仍走兩個宣告。錯誤訊息裡「目前只有 claude-code」要一起改成正確描述。

  驗證：
  - 單元測試涵蓋隔離回合的參數（含沒有 MCP 設定）、一般回合的參數不變、討論回合拒絕、kiro 拒絕。
  - 契約測試用假 codex 記錄參數。
- [x] 1.3 設定精靈與 AI Provider 分頁的 Codex 限制說明改成：「可做收件匣分類與主動建議分析（注意聊天中的提示注入），不能用於建議討論與 AI 建議外部同步設定」；inbox 支援旗標改為 codex 為真。另外 cursor、agy 的限制說明補上「也不能用於 AI 建議外部同步設定」（2026-12-01 pm1 決定；這條在 `untrusted-turns-fail-closed` 後已被拒，畫面還沒寫）。驗證：test-views 情境涵蓋 codex、cursor、agy 三段文字。
- [x] 1.4 （2026-12-01 pm1 決定）回覆建議被拒時，給操作者的訊息改成白話：說明目前大腦用的 AI Provider（帶名稱）不支援建議討論、建議討論目前只支援 Claude Code，取代「需要尊重權限閘門的 agent」。只改操作者看到的文字，log 可保留原錯誤。驗證：單元測試涵蓋 codex、kiro、cursor 被拒時的訊息內容。
- [x] 1.5 （2026-12-01 pm2 安全審查，優先於擁有者 3.1）codex 後端所有回合（隔離分析、一般、resume）的 prompt 改走 stdin，不放進命令列參數：`proc.ResolveCommand` 會先選 `codex.cmd`，經 cmd.exe 執行時 Go 不跳脫參數，prompt 含 `"`、`&` 等字元可在本機執行指令，多行 prompt 也會被截斷。先用 codex-cli 0.166.0 確認 `exec` 與 `exec resume` 都接受從 stdin 讀 prompt（`-` 或省略），不支援就先回報 pm1。另外盤點其他經 `proc.ResolveCommand` 啟動、且命令列參數可能含外部內容的地方，列在回報裡（不在本項修）。驗證：單元測試確認各種回合的 argv 不含 prompt 文字、stdin 收到完整 prompt；契約測試的假 codex 從 stdin 讀 prompt，並用含 `" & |` 與多行的 prompt 確認完整送達。
- [x] 1.6 （2026-12-01 pm1 決定）從控制台建議討論窗送出、因 Provider 不支援而被拒時，討論窗也要顯示 1.4 的白話訊息（現在只回到 Telegram）。驗證：test-views 情境確認討論窗出現該訊息。

## 2. 整體驗證

- [x] 2.1 [after: 1.2, 1.3] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；`scripts/test-views.cjs` 通過；契約測試第一到十一批以 Go 執行檔跑一次全綠（`GOWORK=off`）。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] （2026-12-01 擁有者決定先標完成，實測交由其他使用者回饋）擁有者把主動建議用的 agent 換成 Codex 之後，主動建議能正常產生；回覆建議時，因為討論不支援 Codex，會看到明確的提示。
