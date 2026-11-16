# 驗證紀錄

日期：2026-11-06

## 已確認

- 修改前 `cargo test --lib advice_presentation_ -- --nocapture`：2 個測試均失敗，分別重現 prompt 缺少語言要求，以及通知顯示 ID 而遺失已擷取名稱。
- 修改後同一指令：2 個測試均通過。
- `cargo test --lib advice_ -- --nocapture`：40 個通過，包含名稱保存重載、既有 ready 批次由 hub 補名且不重跑分析、離線照常送達、冪等資料庫遷移、通知 Unicode 長度與空名稱、指定 topic 請求與回應篩選、快取、原有 retry／Digest 測試。
- `cargo test --lib --bins --quiet`：library 837 passed／1 ignored，telebrain binary 25 passed，acp_shim binary 0 tests。
- `cargo check --all-targets`、`cargo fmt --check`、`git diff --check` 通過。
- 獨立 reviewer 唯讀檢查差異與契約，未發現阻擋問題；確認同 chat/topic 選名、nullable 遷移、沿用 live client、等待期間不持 mutex、5 秒 timeout、名稱失敗不阻止送達、未改動重試額度。

## 實機待驗證

- 目前單元測試與 review 沒有向真實 Telegram 查詢話題。需要更新程式並重啟後，在已加入白名單的話題產生新的合格訊息，觀察下一輪通知來源是否顯示實際名稱。
- 沒有啟動真實模型。語言測試驗證送出的 prompt 契約；實際模型是否用繁中分析、依對話語言產草稿及遵守連結資訊界線，需查看新建議。
- 已送出的舊建議不會改寫，已完成的批次不會重新分析。
- 本輪沒有替換正在執行的 telebrain.exe／acp_shim.exe，沒有重啟服務，也沒有發送任何實際通知。
