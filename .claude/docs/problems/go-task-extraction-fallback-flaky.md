# Go 版 Test_Task_ExtractionFallback 偶發失敗

- 狀態：根因已查明；helper 修正在 `contract-tests-helper-race`（`commandReply` 只取同 thread 的第一個 `sendMessage`）
- 症狀：
  - go-schedules 時五號的基線跑過一次失敗；go-schedule-add-guard 時五號第一輪又失敗一次。
  - 單跑都無法重現：五號 25 次、15 次，pm2 20 次，皆 0 失敗。
  - 只在整套連跑時偶發。
- 相關：`go-fresh-session-layers-flaky.md`，同樣是 `/task` 相關的時序問題，已解決。根因是背景工作比指令回覆先送出。

## 第 1 輪：go-sync-decouple 1.2

- 假設：`/task` 擷取失敗後走的退回路徑，可能也有「背景工作與指令回覆順序不固定」的同類競態；上次的 `chat.AfterReply` 修正沒有涵蓋到這條路徑。
- 實際根因：假設錯誤，Go 程式沒有競態，問題出在測試 helper。
  - `commandReply` 會拿「快照後第一個 `sendMessage` 或 `editMessageText`」當回覆。
  - 上一個 `/task` 背景回合會先送出「…」，1–4 ms 後再把它編輯成「（沒有回應）」。
  - 下一個指令的快照如果剛好落在這兩個請求之間，就會讀到上一回合的編輯。
- 重現方式：10 份同時跑、每份 `-count=8`，約 80 次失敗 6 次。讓 Go 的最終編輯延後 60 ms，就 5/5 必失敗。
- 改動：交給 main 的 `contract-tests-helper-race`（一號），改成取同 thread 的第一個 `sendMessage`。
- 預期：Go 整套連跑 5 次 0 失敗，Rust 照樣通過。
- 實際：`contract-tests-helper-race` 後以決定性測試為證（不以連跑次數）：
  - 測試：`Test_CommandReplyTextAfter_IgnoresBackgroundEdit`（另：`…_NoThread`）
  - 舊 helper（快照後第一個 `sendMessage|editMessageText`）→ `commandReplyTextAfter = "（沒有回應）", want "已開啟任務話題 #"` → FAIL
  - 新 helper（同 chat／thread 第一個 `sendMessage`）→ PASS；在 `TELEBRAIN_BIN`=Rust／Go 下各跑一次亦 PASS
  - 整套 `go test ./...`：Rust／Go 各至少一次全綠（先前多跑的次數不作修正依據）

## 教訓

- 「快照後第一個請求」這種 helper 遇到背景回合的延遲編輯，會抓錯請求。取回覆時要限定請求種類，也要限定聊天與 thread。
- 偶發失敗不一定出在受測程式：先拿延遲注入做出決定性重現，再判斷錯在哪一邊。

## Test_FailedResume_OpensFreshSessionSilently（單次失敗調查）

- 來源：五號整套連跑 5 次中出現 1 次；單跑與加壓未重現。
- 使用的 helper：`converse`（等 `pong` 計數增加）、`ListResumes`／`ListPromptedSessions`、掃過整份 `ListDelivered` 找遺失／lost 字樣。
- 結論：沒有「快照後第一個 sendMessage｜editMessageText」這類取值。`converse` 依子字串計數，`FailedResume` 的斷言掃全部 delivered 而非取第一筆；與 `commandReply` 的競態不是同類。未改程式；此單次失敗仍屬未重現的觀察項。

## 下一輪前先檢查

- 單跑重現不了時，用 `-count`、並行與 CPU 壓力提高重現率。
- 若根因在測試的等待方式，要改 main 的 `contract-tests/`，並確認 Rust 版也照樣通過。
