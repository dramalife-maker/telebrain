## 1. TDD：RichText 與 foldable／結構 block 契約

- [x] 1.1 新增失敗中的單元測試，鎖定 RichText fields accept plain string and nested formatting：字串 round-trip、typed `bold`、陣列節點；驗證：`cargo test rich_message` 對應測試先紅燈
- [x] 1.2 新增失敗中的單元測試，鎖定 Rich message supports non-media structure and text blocks：至少覆蓋 `details`、`expandable_blockquote`、`paragraph`、`heading`、`list`、`divider` 的 `type` 序列化，以及 `photo` 反序列化失敗；驗證：對應測試先紅燈
- [x] 1.3 依「先 TDD 鎖定序列化契約再接 briefing」實作 RichText 用 untagged + internally tagged 混合，使 1.1 測試轉綠；驗證：`cargo test` 通過 1.1 測試名稱
- [x] 1.4 在同一模組擴充 serde 型別，不另起 crate，並依 InputRichBlock 用 `type` tag（snake_case）對齊官方 type 字串接齊本階段 block（含既有 `table` 相容），使 1.2 測試轉綠；驗證：`cargo test` 通過 1.2，且舊 `rows`→`cells`／字串 cell 測試仍過

## 2. Agent 說明與回歸

- [x] 2.1 更新 brain briefing／MCP `send_message`／scheduler 說明，滿足 Agent-facing docs list supported rich blocks including foldables（列出非媒體 type、提及 `details` 或 `expandable_blockquote`、不宣稱 media）；驗證：既有 briefing 測試更新後通過，字串斷言含 foldable 關鍵字
- [x] 2.2 跑完整測試套件確認無回歸；驗證：`cargo test` 全綠

