## 1. 測試先行（TDD）

- [x] 1.1 新增失敗測試：`/reload` 與 `/reload@Bot` 被辨識為指令；多餘參數時行為符合 design（回用法且不重載）。驗證：`pytest tests/test_commands.py -k reload` 失敗於尚未實作
- [x] 1.2 新增失敗測試：`/help` 與 `/start` 的 USAGE 含 `/reload` 與重載大腦 session 的說明（對應 Requirement: Help lists the reload command）。驗證：`pytest tests/test_commands.py -k help` 中相關案失敗
- [x] 1.3 新增失敗測試：`Brain.reload_session` 在已有 session 時 close 舊 session、開新 session 並送 briefing；無 session 時仍成功開新 session（對應 Requirement: User can force-reload the brain session via slash command；設計決策 `Brain.reload_session` 走既有 lock 與 open 路徑）。驗證：`pytest tests/test_brain.py -k reload` 失敗於尚未實作

## 2. 指令與路由

- [x] 2.1 實作指令名稱用 `/reload`：`commands` 能解析 `/reload`（含 `@bot` 後綴），USAGE／`/help` 列出該指令。驗證：`pytest tests/test_commands.py -k "reload or help"` 通過
- [x] 2.2 實作路由層處理重載，不把 Brain 塞進 `commands.run`：`App._route` 對 `/reload` 呼叫 `Brain.reload_session`，成功／失敗回覆使用者，且該訊息不進 `Brain.handle`。驗證：路由相關單元測試或既有 app 測試延伸通過；手動打 `/reload` 不觸發大腦回覆長文

## 3. 大腦重載 API

- [x] 3.1 實作 `Brain.reload_session`：在 `_lock` 內關閉現行 session（若有）、經 `_ensure_session` 開新 session 並完成 briefing，回傳可測的成功文案；開 session 失敗時回錯誤摘要且不偽裝成功。驗證：`pytest tests/test_brain.py -k reload` 通過

## 4. 提示與文件

- [x] 4.1 `/project writable` 成功回覆可提示 `/reload`：writable on／off 成功訊息附一句可選提示（清大腦脈絡用，非套用權限）。驗證：`pytest tests/test_commands.py -k writable` 斷言回覆含 `/reload` 提示或專用斷言通過
- [x] 4.2 README 指令列表補上 `/reload` 與使用時機（改完專案權限後若大腦脈絡過時）。驗證：人工檢查 README 指令區含 `/reload`

## 5. 驗收

- [x] 5.1 跑變更相關測試全綠：`pytest tests/test_commands.py tests/test_brain.py`。驗證：exit code 0
- [x] 5.2 對照 spec 場景手動或自動確認：改完 `/project writable` 後打 `/reload` 收到確認，後續一般訊息使用新 session。驗證：對照 `specs/brain-session-reload/spec.md` 場景 checklist
