<tl;dr>

- **何時要想起這則：** 歸檔含 MODIFIED 區塊的變更，且該區塊會覆寫主規格中已有的文字時；多個變更堆疊（後一個依賴前一個，或兩者改同一個 capability）要一起歸檔時。
- **不要做：**
  - 看到 MODIFIED 區塊有文字被刪，就直接判定為錯誤並把它放回去。被刪本身不代表錯誤，要先查來源。
  - 堆疊變更不依相依順序歸檔，或先把後面的變更拿去歸檔。
  - 第一個變更歸檔後，沿用歸檔前寫好的第二個變更去歸檔，不重新模擬。
- **要做：**
  - 逐字 diff 每個 MODIFIED 區塊，列出所有被刪的片語，逐一判斷是否為刻意移除。
  - 判斷時對每個被刪片語檢查 (a) proposal 是否宣告移除（例如 BREAKING）；(b) `git log -S '<文字>' -- openspec/specs/<cap>/spec.md` 的加入時間是否早於 delta 的最後一次 commit。只有「加入時間晚於 delta 撰寫、且未宣告移除」才是覆寫，必須放回 delta。
  - 依相依順序歸檔；第一個歸檔後對主規格重新模擬第二個變更，再跑 `spectra validate <change>`，通過後才勾選排序相關任務。
- **意圖：** 可靠性／正確性。主規格中已存在的文字不可因歸檔被靜默刪除，除非使用者明確宣告移除。
- **自問：** 這段被刪的文字，是 proposal 寫明要移除的，還是 delta 寫好之後才有人加進主規格的？

</tl;dr>

本則延伸 [race-condition: archive overwrites concurrent main-spec edit](../2026-12-24/race-condition.md)。該篇處理「變更開著時他人改了主規格」；本則處理「MODIFIED 區塊刪掉的文字，到底是刻意移除還是覆寫」，以及堆疊變更的歸檔順序。

## 使用者為何希望這樣改（意圖）

主規格是唯一的事實來源。主規格中已存在的文字不可因歸檔被靜默刪除；只有使用者明確宣告移除，才能刪。

## 問題描述

2026-12-27 歸檔三個堆疊的 Spectra 變更：`coordinator-stops-studio-tasks`、`01-telegram-home-topics`、`02-studio-decisions-in-mini-app`。

逐字 diff MODIFIED 區塊時，會看到大量被刪的片語。以 `02-studio-decisions-in-mini-app` 的 MODIFIED「PM opens tasks」為例，它刪掉一整條規則（主場對話中的文字不再算回答工作室的問題）與兩個 scenario。

## 原因

- 逐字 diff 只會列出「被刪了什麼」，不會說明「為什麼被刪」。被刪本身不代表錯誤，也不代表正確。
- MODIFIED 是整段 requirement 取代，所以每個被刪片語都要獨立判斷。
- 堆疊變更的 MODIFIED 是對主規格當時的內容寫的。第一個變更歸檔後主規格已改變，第二個變更若不重新模擬，就無法確認它的 MODIFIED／REMOVED 仍對得上。

## 解法

對被刪片語逐一判斷。以 `02-studio-decisions-in-mini-app` 的「PM opens tasks」為例，經兩項檢查確認是刻意移除：

1. 該變更的 proposal 標示 **BREAKING**（「主場打字不再算回答工作室的問題」）。
2. 對被刪文字做 `git log -S` 顯示它來自較早的歸檔（2026-12-21），寫於本 delta（2026-12-26）之前，所以沒有覆寫後來的編輯。

結論：此刪除是刻意的，不放回。

堆疊順序：

- 依相依順序歸檔。第一個歸檔後，對主規格重新模擬第二個變更。
- 第二個變更中有 `[after: 01-telegram-home-topics]` 這類任務，因此必須依序歸檔。
- 勾選這類排序任務前，先跑 `spectra validate <change>`。

## 避免方法

- 歸檔含 MODIFIED 的變更時，對每個被刪片語分別檢查：
  - (a) proposal 是否宣告移除（BREAKING 或明確寫出）；
  - (b) `git log -S '<文字>' -- openspec/specs/<cap>/spec.md` 顯示的加入時間，與 delta 最後一次 commit 比對。
  - 只有「加入時間晚於 delta 撰寫、且 proposal 未宣告移除」才是覆寫，放回 delta。
- 堆疊變更依相依順序歸檔；第一個歸檔後重新模擬第二個。
- 勾選排序任務前跑 `spectra validate <change>`。
