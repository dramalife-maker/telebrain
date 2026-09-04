## 1. 暴露內建預設

- [x] 1.1 依「預設文案由 API 回傳，不在前端複製」與 Requirement Built-in brain briefing default is readable by Settings：組裝用預設模板可被 settings 讀取；驗證：單元測試 defaults 字串含 `{{agents}}` 且與組裝 NULL 路徑同源
- [x] 1.2 GET `/settings/api/config` 回傳唯讀 `defaults.brain_briefing`；PUT 忽略 `defaults`；驗證：Config GET includes default briefing text 與 PUT ignores defaults 測試

## 2. Settings UI

- [x] 2.1 依「大腦分類「載入預設」按鈕」與 Requirement Settings UI can load the built-in brain briefing default into the editor：Brain 分類有載入控制；驗證：Brain section shows load-default control 頁面測試
- [x] 2.2 依「載入可覆寫編輯器現有內容」：點擊後以 API defaults 覆寫填入 textarea、不自動存檔；defaults 缺失時不清空既有內容；驗證：Load default fills the editor 相關頁面／行為斷言

## 3. 回歸

- [x] 3.1 全套件測試通過；驗證：`cargo test`
