# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

即將開源給一般使用者（目前實際使用者為作者本人）。首次設定體驗重要：需要填 Bot token、管理員 ID、群組 ID 才能開始；之後偶爾回來調整設定、查看狀態與日誌。

## Product Purpose

telebrain 是以聊天軟體（Telegram）為前端的個人 agent gateway：記待辦、排程、透過 `/task` 把工作交給 agent CLI。設定頁（`src/settings/page.html`）是本機控制台，用來設定聊天、收件匣、大腦、Agent、模型、系統，並檢視狀態、日誌、記憶、專案、Session、排程、模板。

## Capabilities and Constraints

- 設定頁是單一 `page.html`（內嵌 CSS/JS，無建置步驟），由 Rust 執行檔提供，亦在 Tauri 桌面視窗中顯示。
- 設定頁有「簡易設定」模式（`#view-settings.simple-setup`，僅顯示 `data-advanced` 以外欄位）與完整模式。
- 介面語言為繁體中文；暫無多語系需求（未確認）。
- 本次範圍：整個設定頁一起重新設計（以「聊天」分頁為起點）；痛點為整體視覺過於陽春。

## Brand Commitments

名稱 telebrain；副標「個人 Agent 控制台」。其餘品牌承諾尚未確認。

## Product Principles

- 一個人用的工具，不是多租戶服務；設定頁應讓首次使用者幾分鐘內跑起來。
- 簡易模式是第一印象，進階欄位不應干擾它。
- 不捏造功能或數據；只呈現實際可設定的欄位。

## Accessibility & Inclusion

未建立特定標準；現有程式已有 focus-visible、`prefers-reduced-motion`、窄螢幕斷點，重新設計時應保留。
