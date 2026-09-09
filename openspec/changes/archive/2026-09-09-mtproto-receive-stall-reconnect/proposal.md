## Why

重啟後 user-client 可列對話且設定顯示已連線，但 grammers update 串流可能停止吐出新訊息，inbox 完全不寫入；現況沒有 stall 偵測，且收訊迴圈結束後不會重連，假連線會一直掛著。

## What Changes

- 收訊迴圈對 update 串流加上 idle／stall 逾時：逾時後中止目前 client／串流並重連
- `spawn_receive_if_ready` 在非 shutdown 結束時重連，不再直接結束 task
- 對外可觀測：記錄／露出最近一次收到 update 的時間與因 stall 重連次數；stall 重連時打可發現的 log（可選輕量告警）
- 單元測試覆蓋 stall → 重連、shutdown 不重連、正常 update 重置逾時計時

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `mtproto-receive`：長駐收訊必須偵測 update 串流 stall 並自動重連；非 shutdown 結束時不得默默退出；狀態需可觀測

## Impact

- Affected specs: `mtproto-receive`
- Affected code:
  - New: （無必要新 crate；測試用假 UpdateSource 可留在既有測試模組）
  - Modified: `src/telegram_user/receive.rs`, `src/main.rs`（若需把 hub 狀態接到 settings）, `src/settings/handlers.rs`, `src/settings/page.html`（狀態列選用）
  - Removed: （無）
