## Why

`__main__.py` 的 `_route()`（`_route_in_thread()`）目前只在「這個 thread 還沒有已知 session」時才檢查 `require_mention`；一旦某個 thread 曾經開過 session（不管是手動 @ 過一次、還是 `/task` 開的 topic），之後在那個 thread 裡的任何訊息都會直接送進大腦，完全不再檢查有沒有 @ bot。這跟 `require_mention` 想達成的目的（避免使用者其實是在跟別人聊天、不是在跟機器人說話，卻被誤判成對話）不一致——使用者的預期是只要 `require_mention=true`，不管那個 thread 有沒有 session，都應該一致地要求 @。

## Problem

在群組裡，`require_mention=true` 的保護只對「還沒開過 session 的 thread」有效；同一個 thread 一旦開過 session，之後所有訊息（包含跟機器人完全無關的閒聊）都會被當成對話送進大腦處理，沒有機會被 mention 規則擋下。

## Root Cause

`_route()`（`__main__.py:320-330`）的順序是：先呼叫 `_route_in_thread(msg)`（`msg.thread_id` 非空時），若該 thread 的 `knows_session()` 為真就直接 `await self._brain.handle(msg)` 並回傳，函式提前結束；`require_mention` 的檢查在這之後才出現，只有在 `_route_in_thread` 回傳 `False`（沒有已知 session）時才會執行到。這代表 mention 檢查的執行與否，取決於「這個 thread 有沒有 session」這個跟 mention 規則的原始語意（防止誤判閒聊）無關的條件。

## Proposed Solution

把 `require_mention` 的檢查移到 `_route_in_thread()`（以及一般對話）分派之前，讓它對所有非指令訊息一視同仁地生效——不管該 `(chat_id, thread_id)` 有沒有已知 session、是不是 `/task` 開的 topic。`_route()` 改成：指令判斷 → mention 檢查（`is_group` 且未 mention 且 `require_mention_for` 為真就丟棄）→ 有 `thread_id` 就走 `_route_in_thread` → 否則走一般對話 `_brain.handle()`。`_route_in_thread` 本身的 busy 檢查與既有轉送邏輯不變，只是現在只有通過 mention 檢查的訊息才會進到這裡。

## Non-Goals

- 不改變指令（`/` 開頭）的處理——指令一律不受 `require_mention` 影響，這是既有行為，本次不動。
- 不改變 `require_mention_for()` 本身依 `chat_id` 決定要不要啟用的邏輯，只改「什麼時候套用這個檢查」的時機。
- 不新增「這個 thread 是不是 `/task` 開的」這種區分；`/task` topic 跟手動建的 thread 這次一視同仁都套用 mention 規則。
- 不改變私聊（`msg.is_group` 為 false）的行為——mention 規則本來就只套用在群組。

## Success Criteria

- `require_mention=true` 的群組裡，一個已經開過 session 的 thread（不管是手動 @ 過一次、還是 `/task` 開的 topic），使用者不 @ bot 直接發言，該則訊息被靜默丟棄、不送進大腦，即使目前有已知 session。
- 同樣情境下，使用者 @ bot 發言，訊息正常送進既有 session 處理，行為跟修正前一致。
- `require_mention=false`（或該 chat 未設定）的既有行為完全不變。
- 指令（`/` 開頭）的處理不受本次變更影響。

## Capabilities

### New Capabilities

- `mention-gate`: 群組裡 `require_mention=true` 時，非指令訊息一律要求 @ bot 才會進入大腦，不論該 `(chat_id, thread_id)` 是否已有已知 session。

## Impact

- Affected code:
  - Modified: src/telebrain/__main__.py（`_route()`）
