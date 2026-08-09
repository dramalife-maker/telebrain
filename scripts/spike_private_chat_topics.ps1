#Requires -Version 5.1
<#
.SYNOPSIS
  Spike: bot 能否在「私聊」自行 createForumTopic，並對該 thread 送訊息。

.DESCRIPTION
  不讀 config.yaml。憑證只從環境變數或參數來。

  必要：
    TELEGRAM_BOT_TOKEN  BotFather token
    TELEGRAM_CHAT_ID    私聊對方的 user id（正整數，例如 975702961）

  可選：
    TELEGRAM_API_BASE   預設 https://api.telegram.org

  驗收（全部通過才 RESULT PASS）：
    1) getMe 成功，並印出 has_topics_enabled / allows_users_to_create_topics
    2) createForumTopic(chat_id) 成功，取得 message_thread_id
    3) sendMessage 帶 message_thread_id 成功
    4) （可選清理）closeForumTopic 成功或明確略過

  用法：
    $env:TELEGRAM_BOT_TOKEN = '<token>'
    $env:TELEGRAM_CHAT_ID = '975702961'
    pwsh -File scripts/spike_private_chat_topics.ps1
#>

$ErrorActionPreference = 'Stop'

function Redact([string]$s) {
    if ([string]::IsNullOrEmpty($s)) { return $s }
    if ($s.Length -le 8) { return '***' }
    return ($s.Substring(0, 4) + '…' + $s.Substring($s.Length - 4))
}

function Invoke-Tg {
    param(
        [string]$Method,
        [hashtable]$Body
    )
    $uri = "$ApiBase/bot$Token/$Method"
    $json = $Body | ConvertTo-Json -Compress -Depth 6
    try {
        $resp = Invoke-RestMethod -Uri $uri -Method Post -Body $json -ContentType 'application/json; charset=utf-8'
        return $resp
    }
    catch {
        $msg = $_.Exception.Message
        if ($_.ErrorDetails -and $_.ErrorDetails.Message) {
            $msg = $_.ErrorDetails.Message
        }
        # 常見：Telegram 把錯誤 JSON 放在 response body
        try {
            $raw = $_.ErrorDetails.Message
            if ($raw) {
                $errObj = $raw | ConvertFrom-Json
                if ($errObj.description) { $msg = "$($errObj.error_code): $($errObj.description)" }
            }
        }
        catch { }
        throw "API $Method failed: $msg"
    }
}

$Token = $env:TELEGRAM_BOT_TOKEN
$ChatId = $env:TELEGRAM_CHAT_ID
$ApiBase = if ($env:TELEGRAM_API_BASE) { $env:TELEGRAM_API_BASE.TrimEnd('/') } else { 'https://api.telegram.org' }

Write-Host "=== spike_private_chat_topics ==="
Write-Host "api_base=$ApiBase"
Write-Host "token=$(Redact $Token)"
Write-Host "chat_id=$ChatId"

if ([string]::IsNullOrWhiteSpace($Token) -or [string]::IsNullOrWhiteSpace($ChatId)) {
    Write-Host @"

RESULT FAIL: missing credentials
Set env then re-run:
  `$env:TELEGRAM_BOT_TOKEN = '<from BotFather>'
  `$env:TELEGRAM_CHAT_ID = '<private user id>'
  pwsh -File scripts/spike_private_chat_topics.ps1

Do NOT pass config.yaml path to this script.
"@
    exit 2
}

$steps = [ordered]@{}
$threadId = $null

try {
    Write-Host "`n[1] getMe"
    $me = Invoke-Tg -Method 'getMe' -Body @{}
    if (-not $me.ok) { throw "getMe not ok: $($me | ConvertTo-Json -Compress)" }
    $bot = $me.result
    $hasTopics = [bool]$bot.has_topics_enabled
    $allowsUser = $null
    if ($null -ne $bot.allows_users_to_create_topics) {
        $allowsUser = [bool]$bot.allows_users_to_create_topics
    }
    Write-Host ("  username=@{0} id={1}" -f $bot.username, $bot.id)
    Write-Host ("  has_topics_enabled={0}" -f $hasTopics)
    Write-Host ("  allows_users_to_create_topics={0}" -f $(if ($null -eq $allowsUser) { '(absent)' } else { $allowsUser }))
    $steps['getMe'] = 'PASS'
    if (-not $hasTopics) {
        $steps['getMe_topics_flag'] = 'FAIL'
        throw "has_topics_enabled is false/absent — enable forum topic mode for this bot in BotFather Mini App before createForumTopic can work in private chats."
    }
    $steps['getMe_topics_flag'] = 'PASS'

    $title = "spike-$(Get-Date -Format 'HHmmss')"
    Write-Host "`n[2] createForumTopic name=$title"
    $created = Invoke-Tg -Method 'createForumTopic' -Body @{
        chat_id = [int64]$ChatId
        name    = $title
    }
    if (-not $created.ok) { throw "createForumTopic not ok: $($created | ConvertTo-Json -Compress)" }
    $threadId = $created.result.message_thread_id
    if (-not $threadId) { throw "createForumTopic returned no message_thread_id: $($created.result | ConvertTo-Json -Compress)" }
    Write-Host ("  message_thread_id={0} name={1}" -f $threadId, $created.result.name)
    $steps['createForumTopic'] = 'PASS'

    Write-Host "`n[3] sendMessage into thread"
    $sent = Invoke-Tg -Method 'sendMessage' -Body @{
        chat_id           = [int64]$ChatId
        message_thread_id = [int]$threadId
        text              = "telebrain spike: private-chat topic ok ($title)"
    }
    if (-not $sent.ok) { throw "sendMessage not ok: $($sent | ConvertTo-Json -Compress)" }
    Write-Host ("  message_id={0}" -f $sent.result.message_id)
    $steps['sendMessage'] = 'PASS'

    Write-Host "`n[4] closeForumTopic (cleanup)"
    try {
        $closed = Invoke-Tg -Method 'closeForumTopic' -Body @{
            chat_id           = [int64]$ChatId
            message_thread_id = [int]$threadId
        }
        if ($closed.ok) {
            Write-Host "  closed"
            $steps['closeForumTopic'] = 'PASS'
        }
        else {
            Write-Host "  close not ok (non-fatal): $($closed | ConvertTo-Json -Compress)"
            $steps['closeForumTopic'] = 'SKIP'
        }
    }
    catch {
        Write-Host "  close failed (non-fatal): $($_.Exception.Message)"
        $steps['closeForumTopic'] = 'SKIP'
    }

    Write-Host "`n--- steps ---"
    $steps.GetEnumerator() | ForEach-Object { Write-Host ("{0}={1}" -f $_.Key, $_.Value) }
    Write-Host "`nRESULT PASS"
    Write-Host "IMPLICATION: bot can self-create private-chat topics; telebrain /task on group_id=DM is feasible if has_topics_enabled."
    exit 0
}
catch {
    Write-Host "`n--- steps ---"
    $steps.GetEnumerator() | ForEach-Object { Write-Host ("{0}={1}" -f $_.Key, $_.Value) }
    Write-Host ("ERROR: {0}" -f $_.Exception.Message)
    if ($threadId) {
        Write-Host "NOTE: topic message_thread_id=$threadId may still exist in the chat; close manually if needed."
    }
    Write-Host "`nRESULT FAIL"
    Write-Host "IMPLICATION: do not implement private-chat /task until BotFather topics mode + API succeed here."
    exit 1
}
