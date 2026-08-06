## 1. `config.py`：新增並驗證 `admin_id`

- [x] 1.1 `ChatConfig` 新增必填欄位 `admin_id: int`；新增 `model_validator` 檢查 `admin_id` 至少出現在某個 `chat.allowed.<chat_id>.user_ids` 裡，不符合就 raise `ValueError`（比照既有 `_check_brain_agent_exists` 的寫法）；對應 Requirement "config.chat.admin_id is required and must be a member of some chat's user_ids"。驗證：新測試涵蓋「缺少 `admin_id`」「`admin_id` 不在任何 `user_ids` 裡」「`admin_id` 存在於某個 `user_ids` 裡」三種情境，斷言載入成功／失敗與錯誤訊息。
- [x] 1.2 `config.example.yaml` 加上 `admin_id` 欄位與簡短說明（比照現有欄位註解風格，只講欄位是什麼，不寫操作教學）。驗證：手動檢視內容、確認 `spectra analyze` 或既有 config 相關測試不因此壞掉。

## 2. `__main__.py`：指令路由新增 admin 檢查

- [x] 2.1 `_route()` 在 `commands.looks_like_command(msg.text)` 成立之後、呼叫任何 `commands.take_*` 之前，比對 `msg.sender_id` 與 `str(self._config.chat.admin_id)`；不相符時記一則 warning log 並直接 `return`（不回覆、不繼續解析、不落入一般對話路徑）；對應 Requirement "Only the configured admin can trigger slash commands"。驗證：新測試涵蓋「admin 送出各種指令」「非 admin 送出指令」「非 admin 送出一般對話（不受影響）」三種情境，斷言是否呼叫 `commands.take_*`／`_brain.handle()`／`_chat.send()`。
