## 1. 修正

- [x] 1.1 落實 Requirement「Denied tool requests are audited」：對照 Rust 版 `src/brain.rs` 未綁專案時的閘門拒絕與 audit log 寫入，補上 Go 的 audit log。驗證：單元測試斷言拒絕時寫入一筆 audit log 且欄位與 Rust 相同。
- [x] 1.2 落實 Requirement「Task description is sent verbatim」：對照 Rust 版 `/task` 送給新 session 的文字，移除 Go 的前綴。驗證：單元測試斷言送出的 prompt 與 Rust 版相同；`Test_Task_*` 契約測試維持全綠。
- [x] 1.3 落實 Requirement「API errors do not expose internal error text」：修正 `controllers/memory` 的 `.WithError(err)` 寫法，搜尋其他 controller 的相同寫法一併修正，訊息比照 Rust 版，內部錯誤寫日誌。驗證：controller 測試以會回錯的假 repository 斷言回應不含內部錯誤文字。

- [x] 1.4 落實 Requirement「Removed agents fall back on resume」：確認 agent 被移除後（`sessions.agent` 經外鍵變 NULL）不 resume，改以大腦預設 agent 開新 session 並注入摘要、不回錯誤（既有 `Test_Brain_Handle_EmptyAgent_OpensNewSessionWithSummary` 已涵蓋則沿用），已停用的 agent 回 Rust 版相同的錯誤文字且不開 session；缺少的測試補上。驗證：大腦單元測試涵蓋「移除後用預設 agent」與「停用回錯誤」兩種情況。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2, 1.3, 1.4] `make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 乾淨建置；契約測試已搬移部分以 Go 執行檔連跑兩次全綠且 `contract-tests/` 無修改。
