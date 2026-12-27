## Context

以 `main` 的 2256c42 讀到的現況：

- 主場是 `chat.group_id` 加可選的 `chat.home_thread_id`。擁有者現在用跟 bot 的私聊當主場。
- 主動訊息都送 `(GroupID, HomeThreadID)`：開機問候與收件匣登入失效（`services/supervisor`）、工作室通知與心跳（`services/brain`）、確認清單、建議、自動詢問、追蹤、習慣（`services/inbox`）、同事轉問（`services/coworker`）、沒指定話題的主場排程（`services/scheduler`，經 `ResolveThread`）。
- 對話以 `(chat_id, thread_id)` 分 session。`isHomeConversation` 判斷是不是主場；只有主場的訊息有 `H-` 編號、能轉交工作室、收得到工作室通知。所以現在在別的話題打字，會是另一段對話。
- 建議存了送出當下的主場（`HomeChatID`、`HomeThreadID`），主場不一樣就當成過期。
- `getMe` 的 `has_topics_enabled` 已經讀得到，`Preflight` 對這種私聊回 `PrivateTopicsReady`。`main` 上沒有呼叫 `createForumTopic` 的正式程式碼。
- 群組摘要只寫到 `summaries/<chat>/<thread>/<period>.md`，不送 Telegram。

Telegram 那邊查到的（2026-12-26 查）：

- Bot API 9.4（2026-02-09）起，bot 可以在開了主題模式的私聊用 `createForumTopic`。
- tdlib/telegram-bot-api issue 905（2026-09-29 開）：剛建好的主題有時一開始就寫不進去，錯誤是 `message thread not found`；用了 31 小時的主題也會突然變成這樣。擁有者在這種主題打的字，bot 照樣收得到，帶同一個編號。連續快速建兩個時，兩個都壞過。
- issue 944（2026-11-09 開，讀到的是當天 19:02 UTC 的內容，當時未解決）：`createForumTopic` 全面回 `BOT_TOPIC_WRONG_HOME`；有人回報每次被拒都會留下一個已刪除的主題。之後有沒有修好，沒有查到。

## Goals / Non-Goals

**做的（in scope）**：私聊主場的五個主題；啟動時建立與補建；分流；退路；主題裡打字接到同一段對話；群組摘要訊息。

**不做的（out of scope）**：群組主場；自訂主題；搬訊息；清掉壞主題；新的設定項；決定改到 Mini App。

## Decisions

### 五個主題是主場的一部分

**Supersedes**: coordinator-studio-tools / 主場訊息編號（`home-message-ids`）

翻掉的是「話題裡的訊息沒有編號、不能從話題轉交」，而且只對這五個主題。擁有者自己開的話題照舊各自一段對話。

- 對話的鍵不變：還是 `(group_id, home_thread_id 或無)`。所以升級後「跟協調者聊天」接著現在這段對話，不重開；建議存的主場也不變，不會因為分流就過期。
- 收到訊息時，把五個主題（含已經換掉的舊編號）與一般聊天的 thread 換成主場的鍵，另外記下「在哪裡打的」。之後的 session、`H-` 編號、`send_message`、待送檔案都用主場的鍵，只有真的送出去那一步看「在哪裡打的」。
- 舊編號要留著：issue 905 那種主題，擁有者打的字還會進來。

### 誰決定送到哪個主題

- 送訊息的地方只說這則是哪一種（五種之一），不自己算編號。一個元件 `HomeTopics` 把種類換成編號，並處理補建與退路。它包在 `chat.Messenger`、`chat.FileSender` 與 `telegram.Client` 的 `SendMessage`、`SendInlineKeyboard`、`SendReply` 外面。
- 只有收件者是主場的訊息才換。明確指定其他聊天或其他話題的，原樣送出。
- 沒標種類的主場訊息送到「跟協調者聊天」。
- 編輯、刪除訊息與按鈕只看訊息編號，不受影響。
- 建議的討論與後續更新要「回覆」原本那則。送的時候帶 `allow_sending_without_reply`，原訊息在別的主題或已刪除時，仍會送到。

### 資料

- 新表 `home_topics`：`id`、`chat_id`、`kind`（`coordinator`、`summaries`、`studio`、`todos`、`inbox`）、`thread_id`（建立被拒時為 NULL）、`status`（`active`、`retired`、`refused`）、`created_at`。同一個 `(chat_id, kind)` 最多一筆 `active`，用部分唯一索引擋。
- `retired` 是寫不進去或被刪掉的舊主題。`refused` 是被 Telegram 拒絕的建立，只用來算下次什麼時候能再試，每種只留最近一次。
- 換了主場聊天就是另一組主題，舊的留著不用。
- 需要 dev:dba 先審。

### 建立與補建

- 啟動時在開機問候之前補齊缺的主題，一個接一個。每建好一個就馬上送一則不響的開場白，送得進去才記成 `active`。一個建不起來，這一輪就不再建其他的，等各自要送訊息時再試。
- 整輪最多等 30 秒，超過就先往下走，剩的之後補。
- 要送訊息時遇到主題錯誤：舊的記成 `retired`，建一個新的，送過去。新的又寫不進去就記成 `retired`，走退路。
- 同一種主題最近一次建立失敗（被拒，或建好就寫不進去）後 6 小時內不再建。這個時間存在資料庫，重啟不會歸零。
- 30 秒與 6 小時都是選的，不是量出來的。6 小時的理由是 issue 944 說每次被拒會留下一個已刪除的主題：全天都壞時，五種各最多 4 次，一天最多 20 個。上線後看日誌裡被拒的次數再調。

### 什麼算主題錯誤

HTTP 400，而且說明含 `message thread not found`、`TOPIC_DELETED`、`TOPIC_CLOSED` 或 `TOPIC_ID_INVALID`。其他錯誤（連不上、429、5xx、內容格式）照各呼叫端現在的方式處理，不換主題也不走退路，因為換地方也一樣會失敗。

### 退路

- 改送主聊天，也就是私聊裡不帶 `message_thread_id`。開頭加一行 `（「工作室回報」主題暫時送不進去，先送到這裡）`。
- 純文字、HTML、帶按鈕的訊息把這一行放在內文最前面；檔案放在說明文字；`rich_message` 沒辦法安全地插字，加了這一行就超過長度上限的文字也不該因此被截，這兩種都先單獨送這一行，再送原訊息。
- 帶著這一行送出的訊息，之後編輯時留著它（只記在記憶體，重啟後的編輯就沒有）。
- 主聊天也送不進去，才算這則送出失敗。

### 群組摘要訊息

- 用整理時已經產生的「其他動態」，不多跑 AI。
- 在整理的結果寫進資料庫之後送，跟確認清單同一個時間點。送失敗不重送，檔案還在。
- 不交給協調者的對話，因為內容來自別人；協調者要用時照舊以 `inbox_summary_get` 讀。

### 對規格的影響範圍

其他規格寫「送到主場」「主對話」「存下的主場聊天與話題」的地方，由新能力的分流表決定實際落在哪個主題，不逐份改寫。只有字面上跟這個變更衝突的五份規格寫 MODIFIED。

## Risks / Trade-offs

- [Telegram 的私聊主題再壞一次] → 退路讓訊息照送；6 小時的間隔避免一直建出空主題。
- [正式啟用前沒有在擁有者的帳號上試過] → `scripts/spike_private_chat_topics.ps1` 會真的建一個主題並送一則。擁有者說部署後自己測，列成最後一個任務。
- [主題變多，擁有者漏看] → 只有群組摘要不響，其他照現在的響法。
- [兩個主題同時打字] → 同一段對話一次跑一個回合，後到的排隊，跟現在連發兩則一樣。
- [契約測試的假 bot 一律回報有主題模式] → 測試工具加開關，既有測試預設不建主題，才不會每個測試都多出五個主題的請求。

## Migration Plan

- 新 migration 只加表 `home_topics`，不動既有資料。
- 第一次啟動：私聊有開主題模式就建五個主題；沒開就完全照舊。
- 退版：舊版不讀這張表，訊息回到主場聊天。擁有者在主題裡打字，舊版會當成別的話題，各自一段對話。

## Open Questions

（無。五個主題、放在私聊、啟動時建好、送不進去改送主聊天，擁有者 2026-12-26 都已決定。）
