## 1. Config：可選 thread_ids

- [x] 1.1 先寫失敗測試覆蓋 `thread_ids configuration shape and validation`：省略 `thread_ids` 仍可載入；`[null, 42]` 成功；`[]` 與含字面 `1` 的清單 fail fast（`ValidationError`）。驗證：`pytest tests/test_config.py -k thread`（新增案例）紅燈。對應 design Decision: 可選 `thread_ids` 掛在 `ChatAccess`；Decision: General 用 `null`；字面 `1` 視為無效設定。
- [x] 1.2 實作 `ChatAccess.thread_ids`（可選、非空則元素為 `int | None`、拒絕 `1`）使 1.1 綠燈。驗證：同上 pytest 綠燈。對應 design Decision: 可選 `thread_ids` 掛在 `ChatAccess`；Decision: General 用 `null`；字面 `1` 視為無效設定。

## 2. 入站 thread 過濾（TDD）

- [x] 2.1 先寫失敗測試覆蓋 `Inbound allowlist is chat, user, and optional thread`：有 `thread_ids` 時僅列內 topic 進 inbox；列外 topic warning + 不進匣；省略 `thread_ids` 時任意 topic 仍進；General（API `1` / 省略）僅在清單含 `null` 時進。驗證：`pytest tests/test_logging.py tests/test_telegram.py`（或專測檔）新增案例紅燈。對應 design Decision: 適配層傳完整 access，在收訊關驗 thread。
- [x] 2.2 實作 adapter 建構承載 per-chat thread 限制、`_on_message` 在 user 檢查後做 thread 會員檢查（宜抽可單測 helper，與 `incoming_thread_id` 同一內部表示），並更新 `App` 接線。驗證：2.1 測試綠燈；既有白名單測試仍綠。對應 design Decision: 適配層傳完整 access，在收訊關驗 thread。
- [x] 2.3 用測試固定 `New topics are not automatically allowlisted`：adapter／config 靜態清單不因「新開 topic」而擴張（單元層：新 thread id 不在清單則丟棄，無自動寫入）。驗證：具名測試綠燈。對應 design Decision: `/task` 新 topic 不做繼承。
- [x] 2.4 確認 `Outbound paths do not re-check the chat allowlist`：既有或不新增重驗的 `send_message` 測試仍斷言工具路徑不查詢 `config.chat.allowed` / `thread_ids`。驗證：相關 mcp／reply 測試綠燈（必要時加一條明確「未查 thread_ids」斷言）。

## 3. 範本與全量回歸

- [x] 3.1 更新 `config.example.yaml`：在允許互動的 chat 區塊用一行註解說明可選 `thread_ids`（含 `null` = General、勿寫 `1`），並給共用群一個註解掉或示範條目。驗證：人工檢視註解符合專案「只寫欄位是什麼」規則。
- [x] 3.2 跑受影響測試套件確認無回歸：`pytest tests/test_config.py tests/test_logging.py tests/test_telegram.py tests/test_commands.py tests/test_mcp_tools.py -q`。驗證：全綠。
