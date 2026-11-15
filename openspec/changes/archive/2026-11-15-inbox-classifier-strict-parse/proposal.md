## Problem

收件匣分類器（`src/inbox/classifier.rs` 的 `parse_yes_no`）以子字串判斷回答：含 `yes` 判為是、否則含 `no` 判為否。拒答或附帶說明的回答（例如 `I cannot access that`，`cannot` 含 `no`）會被當成「不是請求」，候選被默默漏掉且沒有任何紀錄。2026-11-14 18:00 與 2026-11-15 09:15 兩次摘要皆為 0 筆候選，無法排除此原因。

## Root Cause

`parse_yes_no` 用 `contains` 比對，沒有要求回答本身就是 yes 或 no，也沒有在無法判讀時留下紀錄。

## Proposed Solution

- 回答正規化：去除前後空白、引號、反引號、星號與句尾標點，轉小寫後只接受 `yes`、`no`（以及 `是`、`否`）；其他一律視為無法判讀。
- 無法判讀時以全新 session 重問同一則訊息一次；仍無法判讀則回傳錯誤，走既有的「分析失敗」流程（不標記、通知主場），並在 log 記下截斷至 200 字的回答。
- 判讀結果每則以 debug log 記錄（訊息 id 與 yes／no），不記訊息內容。

## Non-Goals (optional)

- 不改分類 prompt 的語意或分類模型。
- 不改摘要挑選候選的其他條件（未回覆、白名單）。
- 不新增摘要結果的 info log（使用者已決定先不做）。

## Success Criteria

- `parse_yes_no` 單元測試：`yes`、`Yes.`、`**no**`、`"no"`、`是`、`否` 正確；`I cannot access that`、`no idea, maybe yes`、空字串判為無法判讀。
- 分類器以假 backend 測試：第一次無法判讀、第二次 `yes` → 判為是且開了兩次 session；兩次都無法判讀 → 回傳錯誤。
- 既有 inbox 與 classifier 測試期望值不變；`cargo test`、`clippy`、`fmt` 通過。

## Impact

- Affected specs: `inbox-digest`
- Affected code:
  - Modified: src/inbox/classifier.rs

