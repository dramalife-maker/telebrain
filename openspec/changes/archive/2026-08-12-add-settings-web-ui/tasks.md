## 1. 設定寫回與驗證

- [x] 1.1 在 `src/config.rs` 加入設定驗證與寫回（對應 Config read and write with validation、design「設定寫回會正規化 YAML，寫入前先備份」）：驗證必填欄位、數值範圍、port 可用性；寫回前複製原檔為 `config.yaml.bak`；secret 欄位（Telegram token）以 `__KEEP__` 遮罩回傳、收到遮罩值時保留原值；驗證：單元測試覆蓋驗證失敗不寫檔、遮罩 secret 保留、備份產生，`cargo test` 通過。
- [x] 1.2 實作 Port availability check endpoint 的檢查邏輯（嘗試綁定指定 host/port 判斷可用性，回傳布林）；驗證：單元測試以已佔用 port 與空閒 port 各驗一次，`cargo test` 通過。

## 2. 設定模式與路由

- [x] 2.1 建立 `src/settings/mod.rs`（對應 Built-in settings page、design「設定頁由內建 server serve，單檔 HTML 內嵌」）：單檔 HTML 以 `include_str!` 內嵌，依 design「API 形狀」提供 `GET /settings`、`GET`/`PUT /settings/api/config`、`POST /settings/api/check-port`、`POST /settings/api/apply` 的 axum router；驗證：`cargo build` 通過，router 單元測試確認四個端點存在且 secret 欄位遮罩。
- [x] 2.2 依 design「設定頁路由掛在 MCP server 同一 axum instance；異常時用 ephemeral port 起設定模式」實作 Setup mode on invalid config or port conflict：`src/main.rs` 啟動分流——設定缺失/無效或 MCP port 被佔用時，只在 127.0.0.1 ephemeral port 起設定 listener（完整 runtime 不啟動），URL 寫 log、tray 模式另跳對話框；正常啟動時設定路由掛進既有 MCP server instance；驗證：手動驗證三條路徑（正常、port 衝突、設定檔損壞），確認設定頁皆可達且完整 runtime 只在正常路徑啟動。
- [x] 2.3 依 design「只綁定 127.0.0.1，不做認證」：設定 listener（含正常模式掛載與設定模式）一律綁定 127.0.0.1，無視 `McpConfig.host` 的外部位址；驗證：設定 `McpConfig.host` 為 `0.0.0.0` 後手動確認設定頁僅能從 loopback 連線。

## 3. 套用與 runtime 重建

- [x] 3.1 依 design「套用設定在 process 內重建 runtime」實作 Apply and restart runtime in-process：apply 端點重新載入設定檔、執行既有收工序列後以新 Config 重建 `App`；重建失敗時 process 留在設定模式並回傳錯誤摘要；狀態機只允許設定模式到正常模式的單向轉換；驗證：手動驗證「port 衝突進設定模式 → 修正後套用 → 完整 runtime 啟動」與「套用失敗 → 留在設定模式且錯誤顯示於頁面」兩條路徑，並確認外部手改設定檔在 apply 前不生效。

## 4. 整體驗證

- [x] 4.1 全量回歸：`cargo build`、`cargo test` 全綠，無設定頁相關改動影響現有啟動路徑；驗證：Implementation Contract 列的四條行為路徑各手動走一次，既有前景模式冒烟無回歸。
