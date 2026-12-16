## Why

初次分析的提示把判斷規則和語言規則都放在「IMPORTANT SECURITY RULES」底下，安全規則反而不顯眼。schema 的 `kind` 是必填，但沒說 skip 和 duplicate 要填什麼。「所有欄位總字數少於 4000」模型數不準，超過時整次分析失敗。沒有範例，fyi 和 action 的界線全靠文字描述。

## What Changes

- 初次分析的提示分成角色、安全、判斷標準、欄位規則、範例、輸出格式六段，原有規則一條不少，只換位置。
- 補三個虛構對話的範例（skip、fyi、action），action 範例示範擁有者要填的空格。
- 「總字數」改成各欄位的建議長度，加起來在程式的 4000 字上限內。
- 寫明 skip 和 duplicate 的 `kind` 填 `action`（程式本來就忽略）。
- 靜態指令在前、動態資料（未結案清單、略過清單、擁有者、習慣、訊息）在後的順序不變。

## Non-Goals

- 不改驗證規則與 4000 字上限。
- 不改重新評估、群組重新評估與建議討論的提示。
- 不換分析用的模型。

## Impact

- Affected specs: inbox-proactive-advice（ADDED 一條）
- Affected code: `domain/inbox/advice_analysis.go`（`advicePromptHead`）
