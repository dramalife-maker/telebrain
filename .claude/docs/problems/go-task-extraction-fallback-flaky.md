# Go 版 Test_Task_ExtractionFallback 偶發失敗

- 狀態：已找到根因並修正（2026-11-25，task-extraction-flake-repro，待驗收）；第 1 輪與第 2 輪是兩個不同的 harness 問題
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
- 預期：決定性時序測試在舊 helper 下必紅、新 helper 下必綠，Rust 與 Go 都通過。
- 實際：`contract-tests-helper-race` 後以決定性測試為證（不以連跑次數）：
  - 測試：`Test_CommandReplyTextAfter_IgnoresBackgroundEdit`（另：`…_NoThread`）
  - 舊 helper（快照後第一個 `sendMessage|editMessageText`）→ `commandReplyTextAfter = "（沒有回應）", want "已開啟任務話題 #"` → FAIL
  - 新 helper（同 chat／thread 第一個 `sendMessage`）→ PASS；在 `TELEBRAIN_BIN`=Rust／Go 下各跑一次亦 PASS
  - 整套 `go test ./...`：Rust／Go 各至少一次全綠（先前多跑的次數不作修正依據）

## 第 2 輪：復發（2026-11-25）

- 現象：helper 修正（commandReplyTextAfter，只取同 thread 的 sendMessage）之後再次偶發，失敗訊息沒有保留下來。
- 假設：還有其他時序路徑沒有被 helper 修正涵蓋，例如 /task 擷取 agent 的回應時機、topic 建立與確認回覆的順序，或其他 helper。（實際：都不是；見下方根因。）
- 改動：先讓失敗時保留完整訊息；用假 agent／假 Bot API 注入延遲、控制訊息到達順序，找出能決定性重現的時序，再修。
- 預期：決定性重現測試在修正前必紅、修正後必綠。
- 實際（根因：測試 harness，Go 實作沒有問題）：
  - 失敗訊息（整套連跑 8 次中第 6 次抓到，上一輪加的時間序列讓它留了下來）：
    `task_routing_test.go:99: replace script: rename …\agent-script.json.tmp …\agent-script.json: Access is denied.`
    也就是失敗在第二次 `SetScript`，不在 `/task` 的任何斷言。
  - 機制：`FakeAgent.SetScript` 用「寫暫存檔再 `os.Rename` 覆寫」換腳本。Windows 不能 rename 覆寫別的行程開著的檔案（Go 的 `os.Open` 不帶 `FILE_SHARE_DELETE`）。假 agent 每收到一個 prompt 就 `ReadScript` 一次，讀的期間檔案是開著的。
  - 時序：第一個 `/task` 的回覆送出後，背景回合（原句）立刻送進新 session；測試拿到回覆後馬上第二次 `SetScript`。兩者落在同一個毫秒時，rename 就失敗。失敗那次的序列：+105.1 ms 回覆與佔位訊息，+105.7 ms 假 agent 收到原句（開始讀腳本），緊接著測試換腳本。整套連跑時排程抖動讓重疊出現；單跑 80 次（含加壓）都沒有重疊。
  - 為什麼只有這個測試：只有它在「背景回合剛啟動」的瞬間換腳本。`chat.AfterReply` 讓背景回合在回覆之後立刻開始，正好貼在測試的下一步前面。
- 決定性重現（`contract-tests`）：
  - `Test_FakeAgent_ReplaceScript_WaitsForAReader`（harness 單元）：腳本檔被另一個 handle 開著 300 ms 時換腳本。修正前 `Access is denied`（紅），修正後等到放開才成功（綠）。
  - `Test_Task_ReplacingTheScriptDuringTheBackgroundTurn`（契約）：假 agent 加 `--hold-script-ms`，每次讀腳本都開著檔案 3 秒；第一個 `/task` 的原句進到背景 session 後立刻換腳本。修正前每次都 `replace script: … Access is denied`（紅），修正後等讀完才換成功（綠）。
- 改動：`FakeAgent.replaceScript` 在 rename 失敗時每 5 ms 重試，最久 10 秒（讀的人放開就成功）。另外：測試失敗時印出時間序列（使用者更新、假 Bot API 呼叫、假 agent 紀錄，含相對毫秒）；`ClearLog` 清掉的紀錄仍留在序列裡。
- 後續觀察：
  - 其他在背景回合附近換腳本的測試有同樣的潛在窗口，現在換腳本統一走重試，不需要逐一改。
  - 之前沒有留下訊息的失敗是否都是這一個，無法證明；若再復發，失敗輸出現在會帶完整序列。

## 教訓

- Windows 上「寫暫存檔再 rename 覆寫」會在對方開著檔案時失敗；多行程共用的檔案（腳本、紀錄）要在寫入端重試，或讓讀的一方用共享刪除模式開檔。
- 「快照後第一個請求」這種 helper 遇到背景回合的延遲編輯，會抓錯請求。取回覆時要限定請求種類，也要限定聊天與 thread。
- 偶發失敗不一定出在受測程式：先拿延遲注入做出決定性重現，再判斷錯在哪一邊。

## Test_FailedResume_OpensFreshSessionSilently（單次失敗調查）

- 來源：五號整套連跑 5 次中出現 1 次；單跑與加壓未重現。
- 使用的 helper：`converse`（等 `pong` 計數增加）、`ListResumes`／`ListPromptedSessions`、掃過整份 `ListDelivered` 找遺失／lost 字樣。
- 結論：沒有「快照後第一個 sendMessage｜editMessageText」這類取值。`converse` 依子字串計數，`FailedResume` 的斷言掃全部 delivered 而非取第一筆；與 `commandReply` 的競態不是同類。未改程式；此單次失敗仍屬未重現的觀察項。

## 下一輪前先檢查

- 單跑重現不了時，用 `-count`、並行與 CPU 壓力提高重現率。
- 若根因在測試的等待方式，要改 main 的 `contract-tests/`，並確認 Rust 版也照樣通過。
