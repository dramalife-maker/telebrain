## Problem

主動建議（Advice）在主場反覆推播同一件事。2026-11-18 讀取本機 `telebrain.db` 實測：同一話題的 DNG_AGG 登入錯誤產生建議 #63、#67、#70；5452 錯誤碼產生 #52–#55；DM 內的 CMS 維運歸屬產生 #16、#18、#19。對方每追加一句，主場就多一則幾乎相同的建議。

## Root Cause

- 新批次選取（`select_advice_batches`）只以「來源訊息是否已被指派」去重：同一 chat／topic 只要出現未指派的新 inbound，就另開批次，不檢查該話題是否已有已送出、未結案的建議。
- 再判斷只由 operator 的 outbound 觸發；對方追加的 inbound 依現行規格「仍可進入一般新批次」，於是被當成新事項。
- 初次分析 prompt 看不到任何既有未結案建議，模型無從判斷「這件事已經提醒過」。

## Proposed Solution

1. **同話題併入（規則）**：同一 chat／topic 已有未結案建議（pending_analysis、ready，或 sent 且未 dismissed／resolved、送出時間在 24 小時內）時，對方新 inbound 不另開批次。sent 建議改由這些 inbound 觸發再判斷，結果為 update 或 resolved 時取得這些 inbound 的來源所有權並編輯原主場通知；再判斷新增 `separate` 結果，表示新訊息是另一件事，此時釋放這些 inbound 給一般新批次。
2. **跨話題語意去重（模型）**：初次分析 prompt 附上近期未結案建議清單（id、來源標題、摘要），分析器可回傳 `duplicate` 並指出 `duplicate_of`；系統將批次記為 ignored，不推播。

## Non-Goals

- 收件匣摘要候選（Digest candidates）與主動建議之間的跨功能重複。
- 合併或刪除既有已重複的歷史建議資料。
- 為 inbound 觸發的 update 另發新的主場推播訊息（沿用編輯原通知）。

## Success Criteria

- 同話題已有 24 小時內送出的未結案建議時，對方追加訊息不再產生新的主場建議；原通知被編輯為更新內容或結案通知。
- 再判斷回傳 `separate` 時，那些 inbound 在後續 tick 形成新批次。
- 初次分析回傳 `duplicate` 且 `duplicate_of` 屬於提供清單時，批次為 ignored，主場不收到訊息；`duplicate_of` 不在清單內視為分析失敗。
- `cargo test --lib` 全數通過，新增案例涵蓋上述三點。

## Impact

- Affected specs: inbox-proactive-advice
- Affected code:
  - Modified: src/inbox/advice.rs, src/inbox/advice_store.rs
  - New: none
  - Removed: none
