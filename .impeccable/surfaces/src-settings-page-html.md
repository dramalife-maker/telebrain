---
version: 1
slug: "src-settings-page-html"
primary_target: "src/settings/page.html"
related_targets: []
---

# Surface brief: settings page (src/settings/page.html)

Mode: Operate. Scope: whole settings page (all tool tabs share the shell); 聊天 is the reference section.
Audience: open-source users setting telebrain up for the first time; occasional returns. 繁體中文.
Constraints: single page.html; CDN/font files allowed; element ids and JS untouched; simple-setup mode (`.simple-setup`, `[data-advanced]`) keeps behavior.

## Direction contract

THESIS: A settings page set like a product catalogue — quiet, one wine-red accent, hairline rows instead of cards; refuses the dark card-grid console.
OWN-WORLD: Warm grey ground #f2f0ec, ink #2b2926, muted #6f6a62, hairline #d9d5ce, single accent wine-red #7d1d1d; white inputs; CJK-friendly sans (Microsoft JhengHei / Noto Sans TC) with wide tracking on the wordmark and page titles; no cards, no shadows; rows divided by hairlines.
STORY: A first-time user sees which section they are in, what each group is for, and which required field is still empty ("待填") within seconds, then saves.
FIRST VIEWPORT: Left 260px text nav (wordmark TELEBRAIN, six sections, current = bold + 2px wine underline). Right: title 聊天 at top-left, 儲存 button wine-filled top-right, one-line lead, then groups (Bot 連線, 家用群組) as small heading + description + hairline field rows (label 200px / input / status text right-aligned).
FORM: Catalogue (無印目錄), pick card, seed:d2d92ac65511c224.
FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance
