## 1. Schema 與 settings 讀寫

- [x] 1.1 依「欄位放在 `app_settings.brain_briefing`」與 Requirement app_settings stores optional brain briefing template：migrate／ensure_column 後欄位存在；驗證：Column present after connect 測試
- [x] 1.2 load／save round-trip `brain.briefing`，空字串存 NULL，並對齊「不經 Config 熱路徑快取錯誤值」與既有 put_config 重載語意；驗證：Empty string saves as NULL 測試

## 2. Briefing 組裝

- [x] 2.1 抽出內建預設模板（含 `{{agents}}`），NULL／空白走預設；驗證：既有 FYR／richMessage／memory 相關 briefing 測試改打預設路徑仍過
- [x] 2.2 依「Agent 注入用 `{{agents}}`」與 Requirement Brain briefing template is stored and assembled from settings：占位替换與無佔位附加；驗證：Custom template with agents placeholder 與無佔位單元測試
- [x] 2.3 依「生效時機」確認存檔不重送現行 session（Saving briefing does not rebrief an open session）；驗證：put_config 路徑無 rebrief 呼叫／回歸測試

## 3. Settings UI

- [x] 3.1 依 Requirement Settings UI can edit the brain briefing template：Brain 分類多行編輯與說明（空白＝預設、`{{agents}}`）；驗證：Brain section shows briefing editor 頁面測試
- [x] 3.2 GET／PUT 接上 `brain.briefing`，清空後 DB 為 NULL；驗證：Empty briefing field saves as cleared API 測試

## 4. 回歸

- [x] 4.1 全套件測試通過；驗證：`cargo test`

