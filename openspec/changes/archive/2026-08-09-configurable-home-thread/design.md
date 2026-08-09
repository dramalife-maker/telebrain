## Context

telebrain 把「主對話」硬編碼成 `thread_id == None`（Forum General 正規化後亦為 `None`）。開機 hello 固定送到 `(chat.group_id, None)`。當 `group_id` 指向的 chat 實際互動都在某個固定 topic（沒有可用的 `None` 主場）時，啟動通知與 memory／summary／notify 等 main-only 行為會錯位。

`group_id` 現況用途僅：開機 `preflight`、hello。`/task` 開在下指令當下的 chat，不強制等於 `group_id`。

## Goals / Non-Goals

**Goals:**

- 可選設定主場 thread，讓 hello 與 `group_id` 的 main-only 行為對齊實際家用 thread。
- 省略設定時行為與今日完全一致。
- 以單一主場判定取代散落的 `thread_id.is_none()`（僅影響 `group_id` 在設了 home 時的語意；其他 chat 仍以 `None` 為主場）。

**Non-Goals:**

- 不為每個 `allowed` chat 各自設定 home。
- 不放寬或改寫 `preflight`／forum 權限假設；私聊若無法開 topic 仍啟動失敗。
- 不改 `/task` 開 topic 的 chat 範圍。
- 不改 Telegram `message_thread_id` 正規化規則（`1`／缺省仍 → 內部 `None`）。
- 不做自動遷移既有 `(group_id, None)` session 列到新 home key。

## Decisions

### 設定欄位：`chat.home_thread_id`

可選 `i64`；省略或 YAML `null` = 主場內部 thread 為 `None`。禁止字面 `1`（與 `thread_ids` 相同：General 請用 null／省略）。非 `1` 的正整數寫入後，內部主場 key 為該 id 的十進位字串。

備選：每 chat 的 `home_thread_id` — 拒絕，YAGNI。備選：獨立 `hello_thread_id` 與 `home_thread_id` — 拒絕，討論已決定兩範圍同一值。

### 主場判定 helper

語意（概念名可為 `is_main_chat(chat_id, thread_id)`）：

- 若已設定非空 `home_thread_id` 且 `chat_id == group_id`：當且僅當 `thread_id` 等於該 home 字串時為主場。
- 否則：當且僅當 `thread_id` 為 `None` 時為主場。

`Brain` 需能讀到 `group_id` 與 `home_thread_id`（建構時傳入或持有 `ChatConfig` 片段），避免再散落判斷。

### hello 目標

`App::run` 送 hello 時使用 `group_id` + 解析後的主場 `thread_id`（`None` 或 `Some(home)`），不再硬寫 `None`。

### main-only 路徑一律改吃 helper

含：新建 session 的 briefing／memory／summary 注入、`notify_memory_added`、TTL 與 `/reset` 關閉前摘要。設了 home 後，`(group_id, None)` 與其他 topic 同等：不跑这些 main-only 行為。

### preflight 維持不變

仍只對 `group_id` 做 forum／manage topics 檢查；本 change 不因 home thread 跳過。

## Implementation Contract

**Behavior**

- 未設定 `home_thread_id`：與今日相同（hello → `(group_id, None)`；任一 chat 的 `thread_id=None` 為主場）。
- 設定 `home_thread_id: 42` 且 `group_id = G`：hello → `(G, "42")`；僅 `(G, "42")` 吃 memory／summary／notify／briefing 主場路徑；`(G, None)` 與 `(G, other)` 不吃。
- 其他 chat `C != G`：不論是否設定 home，仍以 `thread_id=None` 為該 chat 主場。
- `home_thread_id: 1` 或非法值：設定載入失敗。

**Interface / data shape**

- `ChatConfig.home_thread_id: Option<i64>`（serde 可選）。
- 內部 session／send API 仍用 `Option<&str>` thread id；home 的 Some 分支為 `home_thread_id.to_string()`。
- 範本：`config.example.yaml` 的 `chat.home_thread_id` 一行註解說明用途。

**Failure modes**

- 設定驗證失敗 → 啟動拒絕（既有 `ConfigError::Validation`）。
- hello／主場路徑失敗語意不變（既有 soft-fail／錯誤處理）。
- 不自動搬移舊 `(G, None)` 的 `sessions` 列；改 home 後視為新 key。

**Acceptance criteria**

- 單元測試：config 接受 null／省略／非 1 整數；拒絕字面 1。
- 單元測試：主場判定真值表（有／無 home × group／非 group × None／home／其他 thread）。
- 單元測試或既有 brain 測試調整：設 home 時 memory notify／summary 只打 home key；hello 組字串邏輯可測則測，送出目標以可測 seam 驗證。
- `cargo test` 通過。

**Scope boundaries**

- In：config、hello 目標、brain main-only 判定、example／README、對應 openspec delta。
- Out：preflight 放寬、per-chat home、session 列遷移、改 `/task` 目標 chat。

## Risks / Trade-offs

- [Risk] 傳統 forum 群誤設 `home_thread_id` → General 失去主場行為 → Mitigation：預設省略；README／example 註明僅在「沒有 None 主場」時設定。
- [Risk] 改 home 後舊 `(G, None)` summary／session 遺留 → Mitigation：Non-Goal 明示不遷移；文件一句話即可。
- [Risk] Brain 未持有 group／home 導致判定不一致 → Mitigation：建構時注入，測試鎖真值表。

## Migration Plan

1. 部署含本 change 的二進位；預設不設 `home_thread_id`，行為不變。
2. 需要時在 `config.yaml` 加上 `home_thread_id` 並重啟。
3. Rollback：移除該欄並重啟即可回到 `None` 主場。

## Open Questions

（無 — 討論已收斂。）

