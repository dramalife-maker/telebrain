## 1. 實作

- [x] 1.1 落實 Requirement「Schedule draft and connector suggestion parity」：對照 Rust 版排程 draft handler 與 connector suggest handler，實作兩條路由；草稿進行中以單一旗標拒絕並發請求；建議回合使用無 MCP、拒絕所有權限的臨時 session，啟動前經 `RequireGated` 檢查。驗證：以假 agent 的單元測試涵蓋草稿不寫入、並發衝突、建議驗證失敗與成功、不尊重閘門的後端被拒；三個對應契約測試對 Go 執行檔通過。
- [x] 1.2 落實 Requirement「Kiro brain parity」：在 `services/agent/registry.go` 登記 kiro profile（行為對照 Rust `src/agents/profiles/kiro.rs`），宣告尊重權限閘門，閘門接受 kiro 的 MCP 工具標題與空 kind；AGENTS.md 更新 agent 清單。驗證：以假 RPC 的 profile 測試；兩個 Kiro 契約測試對 Go 執行檔通過，`Test_Kiro_DisabledCannotBeBrain` 維持綠。

- [x] 1.3 小修：儲存設定時拒絕以 `telebrain-run-` 開頭的 MCP token（該前綴保留給短命 run token），回明確錯誤且不寫入。驗證：設定儲存測試涵蓋拒絕與一般 token 正常儲存。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2, 1.3] `make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 匯出後以 go.work 建置成功（只有跑契約測試時設 `GOWORK=off`）；契約測試第一到十一批以 Go 執行檔連跑兩次全綠且 `contract-tests/` 無修改；交件前 `gofmt -l`、`go vet` 乾淨。

## 3. 擁有者驗收

- [ ] 3.1 [after: 2.1] 擁有者把真實 kiro 設為大腦，送一則訊息並要求呼叫一個 telebrain MCP 工具；驗證：能回覆、工具有被呼叫、結束後無殘留 kiro 行程。
