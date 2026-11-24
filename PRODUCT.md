# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

即將開源給一般使用者（目前實際使用者為作者本人）。首次設定體驗重要：需要填 Bot token、管理員 ID、群組 ID 才能開始；之後偶爾回來調整設定、查看狀態與日誌。

## Product Purpose

telebrain 是以聊天軟體（Telegram）為前端的個人 agent gateway：記待辦、排程、透過 `/task` 把工作交給 agent CLI。網頁控制台（`views/`）是坐在電腦前的第二入口（Telegram 是外出時的入口），兩邊都能操作。導覽為：總覽、行事曆、收件匣、排程、情境（記憶／專案／對話紀錄，依情境分類）、設定（聊天、收件匣規則、大腦、Agent、模型、系統、日誌）。

## Capabilities and Constraints

- 控制台是 `views/` 下的原生 HTML／CSS／JS（無建置步驟，結構見 `docs/design/frontend.md`），內嵌於 Go 執行檔並由它提供，亦在 Wails 桌面視窗（WebView2）中顯示。
- 設定頁有「簡易設定」模式（`#view-settings.simple-setup`，僅顯示 `data-advanced` 以外欄位）與完整模式。
- 介面語言為繁體中文；暫無多語系需求（未確認）。
- 設計規範見 `docs/design/console.md`（2026-11 定案：E 總覽＋D「清單 → 詳情」）。新增或修改頁面前先讀它，並在慣例改變時同步更新。
- 網頁聊天室為**延後**功能，不是排除；收件匣建議的討論面板（與 Telegram 同一串）是第一步。

## Brand Commitments

名稱 telebrain；副標「個人 Agent 控制台」。其餘品牌承諾尚未確認。

## Product Principles

- 一個人用的工具，不是多租戶服務；設定頁應讓首次使用者幾分鐘內跑起來。
- 簡易模式是第一印象，進階欄位不應干擾它。
- 不捏造功能或數據；只呈現實際可設定的欄位。
- 打開控制台應該像看一份屬於自己的每日總覽，不像填後台表單：設定先以閱讀狀態呈現目前值，需要時才就地編輯。
- 需要重啟才生效的設定（◇）與立即生效的操作（●）必須分得出來。

## Accessibility & Inclusion

文字對比至少 4.5:1、正文不小於 12px；支援鍵盤操作與清楚的 focus-visible；尊重 `prefers-reduced-motion`；1440／1024／390 寬度都要可用。細節見 `docs/design/console.md`。
