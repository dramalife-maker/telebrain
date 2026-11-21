## 1. 實作

- [x] 1.1 在 go-rewrite 執行 `git merge main` 取得第六批契約測試，確認 Go 版第六批只剩 `Test_ProjectSlash_ListAddWritableRemove` 失敗；再落實 Requirement「Project management command parity」：對照 Rust 版 `src/commands.rs`、`src/projects.rs` 實作四個子命令（路徑必須是既有目錄、名稱重複的處理、writable 切換、remove 的資料效果），寫入走 project application command。驗證：子命令解析與回覆文字的 table-driven 測試；`Test_ProjectSlash_ListAddWritableRemove` 對 Go 執行檔通過。

- [x] 1.2 查 `Test_SystemPrompt_FreshSessionReceivesLayers` 在 Go 版的偶發失敗（單跑 12 次約 0～1 次失敗，疑為 `/task` 背景執行與斷言之間的時序）：找出根因並修 Go 實作；若根因在測試本身的等待方式，只回報、不改 `contract-tests/`。驗證：單跑該測試 30 次 0 失敗，回報根因。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2] `make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 乾淨建置；契約測試第一到四批與第六批以 Go 執行檔連跑兩次全綠（第五批排程屬 `go-schedules`，未完成前除外），且 `contract-tests/` 無修改。
