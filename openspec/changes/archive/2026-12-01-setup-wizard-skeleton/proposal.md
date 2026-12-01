## Why

2026-11-27 與擁有者訪談後，決定把第一次使用改成完整的設定精靈，對象是一般使用者。本份是精靈的骨架：步驟順序、中斷續填、啟動時自動處理 port、完成畫面與「下一步」清單，以及之後重開各步驟的入口。大腦步驟見 `setup-wizard-brain-step`，收件匣步驟見 `setup-wizard-inbox-step`。

## What Changes

- 精靈步驟固定為：選大腦 → bot token → 偵測聊天 → 儲存並啟動 → 收件匣（可跳過，由 `setup-wizard-inbox-step` 提供）→ 完成畫面。
- 中斷續填：已完成的步驟與非機密欄位（所選大腦、偵測到的聊天、管理員 id 與群組 id）存在瀏覽器；bot token 不存瀏覽器，續填時重新貼上。
- 儲存並啟動時，如果設定的 MCP port 被占用，在 8765–8865 之間自動找第一個空的 port 寫入設定，完成畫面顯示實際網址。設定模式因 port 衝突啟動時，訊息要寫明被占用的 port，並提供一鍵改用空 port。
- 完成畫面顯示「下一步」清單：
  - 必做：到 Telegram 跟 bot 說一句話。偵測到大腦回覆後自動打勾；最近一次大腦回合失敗時，顯示原因和該大腦的登入教學。
  - 選做：連接收件匣、註冊專案、開機自動啟動。各項完成狀態由伺服器現況推得。
- 「下一步」清單留在總覽頁，直到全部完成或使用者按「不再顯示」。
- 設定頁「大腦」區塊加「重新檢查與安裝教學」，打開精靈的大腦步驟。
- 動工前先出一版畫面配置給擁有者確認。
- 取代 `settings-web-ui` 的「First-run simple setup form」。
- 補實作 `settings-web-ui` 既有的「Setup chat detection endpoint」（`POST /settings/api/setup/detect`）。Go 版一直沒有這支 API，所以現在第一次設定的「偵測」按鈕是壞的。

## Impact

- 影響規格：`setup-wizard`（新增）、`settings-web-ui`（移除舊的簡易設定需求）。
- 影響程式：`views/`（設定精靈、總覽頁、設定頁大腦區塊）、`controllers/settings` 與 `application/settings`（存檔時的 port 選擇）、`services/supervisor` 或 runtime（設定模式的 port 衝突訊息）、必要時 `GET /api/brain` 或狀態 API 增加「最近一次大腦回合」資訊、`scripts/test-views.cjs`、契約測試。
- 不改資料庫結構。
