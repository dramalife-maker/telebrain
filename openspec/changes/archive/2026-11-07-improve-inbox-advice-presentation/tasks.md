## 1. 建議顯示與資料

- [x] 1.1 依「顯示與語言契約」完成 Explicit Advice language and evidence boundaries：在 build_advice_prompt 明確要求分析欄位繁中、草稿依對話語言、專有名詞保留且不能宣稱讀過連結。先執行 advice_presentation_prompt_language_and_links 失敗測試，再確認通過。
- [x] 1.2 依「名稱沿用與持久保存」「顯示與語言契約」完成 Readable and durable Advice source labels：從 SelectedBatch 帶入名稱、兩個 nullable SQLite 欄位與冪等遷移、格式化優先名稱／ID fallback／無 topic／一行與長度限制。驗證 advice_presentation_captured_names_survive_reload、advice_title_migration_preserves_legacy_batch、格式化邊界案例。

## 2. 名稱查詢與接線

- [x] 2.1 依「共用收訊連線與話題快取」完成 Bounded topic lookup through the existing user connection：ReceiveHub 沿用 live_client／peer_ref，實作指定 topic 的 GetForumTopicsById、5 秒 timeout、有效 title 篩選及 cache；TitleResolver 同步讀 cache。驗證 typed request、錯誤 topic／deleted／title_missing／空白回應、cache 與無 live client 不阻斷。
- [x] 2.2 為 AdviceRunner 注入既有 ReceiveHub，缺名時送達前補齊且保存，新批次先沿用擷取名稱；在 src/main.rs 接線，README 說明格式與語言。以 runner integration 測試證明重新讀取及既有批次可補名，保持原 retry／Digest 行為；執行 cargo fmt --check、cargo check --all-targets、cargo test --lib --bins，將真實 Telegram／模型未驗證項寫入 verification.md，完成獨立 review。
