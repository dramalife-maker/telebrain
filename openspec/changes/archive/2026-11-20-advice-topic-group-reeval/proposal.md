## Problem

同一件事仍會在主動建議開出兩則。2026-11-20 實例：私訊 998298415 的建議 #96（遊戲系統安全事件、約 Archer 開會）送出後，對方傳「秝安來來…」，再判斷判為 separate，該訊息另開 #97；之後「再約 Archer 嘍」「可以來了」「會議室」全部併進 #97，#96 與 #97 變成講同一件事。

## Root Cause

- 同話題只有「最新送出的一則」（merge target）接收對方追加訊息；一旦因 separate 另開新建議，新建議成為 merge target，之後屬於原事項的訊息也只能併進新建議，無法回到原建議。
- separate 的訊息先「釋放」到一般選批（`message_id <= watermark` 才可成批），下一輪才另開，中間沒有機會與既有建議比對。
- 再判斷一次只看一則建議，模型無法在多則未結案建議之間選擇；判斷指示也未要求簡短回應、行程確認等接續訊息一律併入，模型容易判 separate。

## Proposed Solution

- **話題群組**：同 chat／topic 中 sent、未略過、未結案、watermark 非空、24 小時內送出的建議，取最新 5 則組成群組。
- **群組再判斷**：群組存在時，該話題所有未指派的非空 inbound 與比群組最低 watermark 新的 operator outbound，一次交給模型（每次最多 20 則 inbound，其餘下一輪）。模型回傳：
  - 每則 inbound 的歸屬：某則群組建議的 id，或 null（明確的新事項）。
  - 每則群組建議的結果：unchanged、update（新內容）或 resolved。
- 指示改為：寒暄、行程確認、簡短回應等接續對話的訊息必須歸屬既有建議；拿不準時歸給最相關的那則；只有明確提出新請求或新問題才給 null。
- 群組存在時不再從該話題選新批次；歸屬為 null 的訊息在提交時立刻建立一個 pending_analysis 批次並取得所有權（之後走一般分析，含 duplicate 檢查）。
- 保留：只由對方訊息觸發（無 operator outbound）時不得 resolved；update 的格式限制；dismiss 期間結果作廢；三次失敗後放行（未歸屬的 inbound 另開批次）；有對方訊息歸屬的 update 送「有新進展」短訊。
- 超過 24 小時、不在群組內的未結案建議，維持只由 operator outbound 觸發的單則再判斷（resolved／update）。

## Non-Goals

- 合併或清理已存在的重複建議（如 #96／#97）。
- 跨話題的建議歸屬（初次分析的 duplicate 檢查維持）。
- 控制台介面變更。

## Success Criteria

- 同話題兩則未結案建議時，屬於舊建議事項的對方訊息會歸屬並更新舊建議，不併進新建議。
- 判為新事項的訊息在同一次提交中另開 pending_analysis 批次，不經「釋放後下一輪再選」。
- 只有對方訊息時，任何群組成員都不得被 resolved。
- `cargo test --lib` 新增案例通過，既有 Advice 測試依新語意更新後通過。

## Impact

- Affected specs: inbox-proactive-advice
- Affected code:
  - Modified: src/inbox/advice.rs, src/inbox/advice_store.rs
  - New: none
  - Removed: none
