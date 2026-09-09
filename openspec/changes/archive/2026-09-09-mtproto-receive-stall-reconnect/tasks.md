## 1. Stall 逾時與重連核心

- [x] 1.1 依 Decision「Update idle 逾時觸發重連」與 Requirement「Update stream idle stall triggers reconnect」：實作可注入的 idle timeout（預設 300s）；串流成功讀到任何 update 即重置計時；逾時 WARN、結束本輪 loop，且不呼叫 `SessionSupervisor::note_failure`。驗證：假 `UpdateSource` 單元測試覆蓋「逾時觸發 stall」「有 update 不觸發」「stall 不進 Exhausted／不停用 inbox」。
- [x] 1.2 依 Decision「外層 spawn 迴圈非 shutdown 一律重連」與 Requirement「Receive task reconnects until shutdown」：`spawn_receive_if_ready` 在非 shutdown 結束後 backoff 重連；shutdown／settings restart 後不再 connect。驗證：單元測試斷言非 shutdown 結束後再次進入 connect／loop；shutdown 後計數不再增加。

## 2. 可觀測性

- [x] 2.1 依 Decision「ReceiveHub 露出收訊健康欄位」與 Requirement「Receive health is observable」：hub 維護 `last_update_at` 與 `stall_reconnect_count`；`GET /settings/api/user-client/status` 回傳 `receive_active`、`last_update_at`（RFC3339 或 null）、`stall_reconnect_count`。驗證：handler／hub 單元或 settings 測試斷言 JSON 欄位；stall 重連後計數加一。

## 3. 回歸

- [x] 3.1 確認既有收訊行為不變：whitelist／mention／append、connect 失敗 failure budget、shutdown 停止收訊仍通過既有測試。驗證：`cargo test` 含 `telegram_user::receive`／相關 settings 測試全過。
