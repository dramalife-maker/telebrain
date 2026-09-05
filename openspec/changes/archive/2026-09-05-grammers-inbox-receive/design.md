## Context

`user-client-inbox-secretary` 已交付 JSONL 形狀、白名單、mention 門檻、digest／確認／設定頁，以及 digest 輪詢 stub。`grammers-user-client-login`（parked）負責真實登入與可重開 session。本 change 接上「登入之後」：grammers 長駐讀 updates，把合規訊息寫進 `inbox/chats/<chat_id>.jsonl`，並填真實 recent-dialogs。

## Goals / Non-Goals

**Goals:**

- 有效 session 時與 bot 並行長駐收訊；無效則不跑
- Update → `InboxRecord` → 既有 whitelist／mention／append 路徑
- 本人 outbound 同檔記錄；媒體只記 metadata；有則寫 chat／thread 顯示名
- 暫時失敗重試、耗盡後停用 inbox 並主場告警（對齊既有 supervision）
- 已連線時設定頁 recent-dialogs 來自 user client

**Non-Goals:**

- 登入／2FA UI（屬 `grammers-user-client-login`）
- Digest 模型分析、主場 inline 確認、mytodo 按鈕（已有純邏輯／另煙測）
- 下載媒體本體、語音轉寫、OCR
- 以 user client 取代 bot 互動
- 空白名單＝全聽、黑名單模式

## Decisions

### 收訊 runtime 與 bot dispatcher 並行；以 session 為總開關

`App::run`（或同等監督路徑）在偵測有效 grammers session 時 spawn 收訊 task；apply／shutdown 時 abort。無 session 不 spawn。Bot／brain 路徑不變。

### Update 映射集中在 telegram_user，寫入走既有 inbox 模組

`grammers` Update → 正規化 `InboxRecord`（含 `normalize_thread_id`、Direction、MediaMeta），再呼叫既有 `capture`／whitelist／mention／`append_record`。拒絕在 receive 迴圈內複製一份白名單邏輯。

### 本人身份以授權 user 為準

啟動收訊後解析 logged-in user id／username，供 mention-or-reply 與 outbound 判定；不得硬編碼 bot id。

### 監督：暫時失敗重試，耗盡則停用並告警

重用或擴充 `SessionSupervisor`：連線／讀取暫時錯誤計入預算；耗盡則清 configured／停收訊、主場 bot 告警、設定頁需重登。短暫斷線恢復則不告警。

### Recent dialogs 由同一已授權 client 提供

`recent_dialogs_provider`（或設定 API 內直接查）在 connected 時列出最近對話（chat_id、title、is_group）；未連線回空並維持 UI disabled。列表僅供白名單挑選，不自動寫入 JSONL。

### 依賴登入 change 的 session 格式

本 change 假設 `grammers-user-client-login` 已定案 SqliteSession（或同等）路徑與「有效 session」判定；實作前若 login 未合入，先對齊其契約再動 receive。

## Implementation Contract

- **Behavior**:
  - 已登入且白名單非空：符合門檻的 DM／群組訊息與本人 outbound 出現在對應 JSONL。
  - 未登入：無收訊 task、無新 JSONL 列；bot 正常。
  - 連線失敗耗盡：inbox 停用、主場告警、需重登。
  - 設定頁已連線可載入最近對話並加入白名單欄位。
- **Interface / data shape**:
  - JSONL 列仍符合既有 `InboxRecord`。
  - `GET /settings/api/inbox/recent-dialogs`：`connected` + `dialogs[{chat_id,title,is_group}]`。
  - 收訊 task 生命週期掛在應用 run／apply abort。
- **Failure modes**:
  - 單則映射失敗：記 log、跳過該則，不中斷迴圈。
  - Session 失效：supervision 路徑；不靜默略過耗盡。
- **Acceptance criteria**:
  - 單元：映射／outbound／mention 整合（假 update）；supervision；recent-dialogs connected／not。
  - 手動：登入 → 白名單 → 收一則真訊進 JSONL；設定頁可挑最近對話。
- **Scope in**: 長駐收訊、映射、寫入、supervision 接線、recent-dialogs。
- **Scope out**: 登入 UI、digest 模型、媒體下載。

## Risks / Trade-offs

- [與 login change 的 session 路徑不一致] → 以 login 契約為準，receive 只消費
- [Update 洪水／大量群] → 白名單先過濾；單則失敗隔離
- [Forum topic／頻道語意差異] → 對齊既有 `normalize_thread_id`；測 DM／群／topic
- [雙 client（登入短暫＋長駐）搶 session 檔] → 登入完成後再開長駐；同時僅一個 writer

## Migration Plan

1. 先合入／完成 `grammers-user-client-login`。
2. 部署本 change；運算子登入並設白名單。
3. 確認 JSONL 有新列後再依賴 digest。
Rollback：停收訊 task 或還原 binary；既有 JSONL 保留。

## Open Questions

- 無（session 檔名以 login change 定案為準）。
