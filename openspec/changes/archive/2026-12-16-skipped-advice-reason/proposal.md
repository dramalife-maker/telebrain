## Why

「略過」已拆成「已處理」「不需要」（advice-dismiss-reason），但初次分析看到的「最近略過」區塊仍只寫「擁有者略過了」，分不出原因。擁有者 2026-12-15 決定把原因也給初次分析：

- 「不需要」：擁有者判斷這件事不用處理，對方只是延續同一件事就應該 skip。
- 「已處理」：事情已經在別處處理掉。對方只是道謝、確認就 skip；但對方針對處理結果提出新要求、新問題或說處理有問題時，應該 suggest。

## What Changes

- 「最近略過」清單的每一列在 id 後面標出原因：`handled`、`not_needed` 或 `unknown`。原因取該建議最新一筆 dismiss／restore／memo 決定紀錄，最新一筆是 dismiss 時讀它的 detail（和還原時帶回原因的讀法相同）；改版前或沒帶原因的略過、知會建議「記下來」順帶結束的，都是 `unknown`。
- 區塊說明改成三種原因各自的判斷規則；`unknown` 照舊用原本「只是延續就 skip」的規則。
- 未結案清單、重新評估、`duplicate_of` 只能指未結案清單的規則都不變。

## Non-Goals

- 不加欄位、不寫 migration：原因照舊只存在決定紀錄的 detail。
- 不改每日習慣整理（已在 advice-dismiss-reason 處理）。
- 不改重新評估與群組重新評估的 prompt。

## Impact

- Affected specs: inbox-proactive-advice（MODIFIED: Initial analysis knows recently skipped Advice）
- Affected code: `domain/inbox/advice.go`（`OpenSuggestion.Reason`）、`domain/inbox/advice_analysis.go`（略過區塊與說明）、`database/repository/inbox_advice.go`（`ListRecentlyDismissed` 讀原因）
