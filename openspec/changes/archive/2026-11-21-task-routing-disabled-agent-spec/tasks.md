## 1. 規格同步

- [x] 1.1 確認 Requirement「An agent removed or disabled before resume falls back to the brain's default agent」的新措辭：「已停用回錯誤、不開 session」與 Rust 版錯誤文字及契約測試 `Test_Resume_RederivesAgentAndFallback` 一致；「已移除退回預設」與 Go 版（`sessions.agent` 外鍵 `ON DELETE SET NULL` 後用預設 agent）一致，Rust 的差異已記在 proposal。不修改程式。驗證：對照 Rust 回覆文字、契約測試斷言與 Go 的 resume 單元測試，`spectra validate` 通過。
