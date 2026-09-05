<!--
tdd: true
-->

## 1. 路徑與遷移

- [x] 1.1 依 Decision「inbox_root 改為 data_dir/.brain/inbox」與 Decision「規格路徑語意」與 Requirement「Inbox file root lives under the brain work directory」／「Capture writes under the brain-relative inbox root」：`inbox_root` 回傳 `.brain/inbox`；append／summary 相對該根；驗證：inbox_root resolves under .brain、Chat JSONL uses the new root、Append path is under .brain/inbox/chats、Summary file created for a DM or General thread（路徑斷言）
- [x] 1.2 依 Decision「啟動時一次性遷移舊目錄」與 Requirement「Legacy inbox directory migrates once when safe」：舊有新空則搬；新已有不覆蓋；驗證：Empty new root receives legacy tree、Populated new root is left alone

## 2. 回歸與 digest

- [x] 2.1 依 Requirement「Digest writes per-thread period summaries for later retrieval」：既有 inbox／digest 單元測試對齊新根路徑並通過；驗證：`cargo test --lib inbox::`、Summary file created for a DM or General thread
