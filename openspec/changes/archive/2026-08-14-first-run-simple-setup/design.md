## Context

`GET /settings/api/config` 在缺檔／讀不到時回 `source: "template"` 與 `Config::first_run_template()`（空 token、空 allowed、已產 MCP token、claude-code agent）。設定頁一律渲染四分類；使用者仍須手填 allowlist，否則驗證失敗（`group_id` 必須在 `allowed`、`admin_id` 必須在某 chat 的 `user_ids`）。

## Goals / Non-Goals

**Goals:**

- template 來源預設只問 token／admin_id／group_id
- 儲存時自動寫入可通過驗證的 `allowed` 一筆
- 可切「進階設定」用完整表單
- 已有設定檔（`source: file`）介面不變

**Non-Goals:**

- 不做多步驟 wizard（下一步／上一步）
- 不自動向 Telegram API 查 chat id
- 不隱藏狀態／紀錄工具
- 不改 first_run_template 的 mcp／brain／agents 預設值本身（只改 UI 與提交時的 allowed）
- 不在進階模式拿掉既有 allowlist 編輯器

## Decisions

### 觸發：僅 source === template

`load()` 若 `source === "template"` 進入簡易模式（隱藏四分類側欄與 allowlist／brain／agents／system，只顯示三欄 + 儲存／套用 + 「進階設定」）。`source === "file"` 一律完整模式。

損壞檔也是 template：同樣簡易，避免一進來就被完整表單淹沒。

### 儲存時合成 allowed

簡易模式 `collect()`：從範本／隱藏欄位保留 mcp、brain、agents、database、scheduler、permissions；`chat.token`／`admin_id`／`group_id` 取自三欄；`home_thread_id` 省略；

```
chat.allowed = {
  [group_id]: { user_ids: [admin_id], require_mention: false }
}
```

不另外加私聊 chat 列（需要時進階設定再加）。PUT 驗證邏輯不變。

### 進階設定

「進階設定」按鈕切到完整四分類，並把三欄值寫回完整表單欄位；allowlist 若仍空則預填一列 `chat_id=group_id`、`user_ids=admin_id`。切回簡易僅在仍為 template 且尚未成功存成 file 前有意義——存檔並 reload 成 file 後只走完整模式。本 change 不提供「從完整退回簡易」於 file 來源。

## Implementation Contract

**行為**

- 全新安裝進設定：只見三欄；填完儲存可通過驗證並寫檔（其餘為範本預設）。
- 按進階設定：見既有四分類。
- 之後再開（已有檔）：完整四分類，無簡易模式。

**介面**

- 前端依 `source` 分支；API 形狀不變（仍 PUT 完整 Config JSON）。
- 可選：不加後端新端點。

**失敗模式**

- 三欄缺漏／驗證失敗：既有逐欄位錯誤；簡易模式把錯誤對應到可見欄位。

**驗收方式**

- `PAGE_HTML` 測試：含簡易模式標記／三欄與「進階設定」；template 路徑說明。
- 單元或文件化：合成 allowed 規則（可用純 JS 難測則以 HTML 註解 + 手動／後端 PUT 測：只送三欄+自動 allowed 的 JSON 應 200——若合成只在前端，測試斷言 PAGE_HTML 含合成邏輯關鍵字，並加一則 handlers 測試「最小合法 config 含單一 allowed」已存在可複用）。
- 手動：刪 config → setup → 只填三項 → 儲存套用成功。

**範圍邊界**

- In scope：`page.html` 簡易／完整切換與 collect 合成；測試。
- Out of scope：Telegram 查 id、多步 wizard、改 template 預設 agent 組合。

## Risks / Trade-offs

- [風險] 只有家用群組一筆 allowed，私聊 bot 需再加 → 進階設定可加；文件／notice 可一句「之後可在設定裡加其他聊天」。
- [風險] 使用者在進階改壞 allowed 再存 → 與今日相同，驗證擋下。

## Migration Plan

已有 config 不受影響。回退：拿掉簡易分支。

## Open Questions

（無）

