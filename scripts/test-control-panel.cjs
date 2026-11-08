const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');

const staticDir = path.join(__dirname, '../src/static');
const source = fs.readFileSync(path.join(staticDir, 'index.html'), 'utf8');
const output = process.env.UI_REVIEW_DIR || fs.mkdtempSync(path.join(os.tmpdir(), 'telebrain-ui-'));
fs.mkdirSync(output, { recursive: true });
const config = {
  chat: { platform: 'telegram', token: 'fixture-token', admin_id: 123, group_id: -456 },
  mcp: { host: '127.0.0.1', port: 8765 },
  brain: { agent: 'claude-code' },
  scheduler: { timezone: 'Asia/Taipei' },
  agents: {},
};
const schedule = {
  id: 1, kind: 'static', title: '測試提醒', prompt: '測試內容',
  chat_id: '123', sphere: 'personal', status: 'active',
};

async function fixture(browser, options = {}) {
  const context = await browser.newContext({ viewport: { width: 1280, height: 800 }, ...(options.reducedMotion ? { reducedMotion: options.reducedMotion } : {}) });
  const page = await context.newPage();
  const calls = [];
  const errors = [];
  const reads = [];
  const externalRequests = [];
  context.on('request', request => {
    if (new URL(request.url()).origin !== 'http://telebrain.test') externalRequests.push(request.url());
  });
  let serverPending = !!options.pendingApply;
  page.on('pageerror', e => { console.error('PAGE ERROR:', e); errors.push(e.message); });
  if (process.env.DEBUG_PAGE_CONSOLE) page.on('console', m => console.log('PAGE CONSOLE:', m.type(), m.text()));
  page.on('dialog', dialog => dialog.accept());
  await context.route('http://telebrain.test/**', async route => {
    const request = route.request();
    const url = new URL(request.url());
    if (url.pathname === '/settings' || url.pathname === '/') {
      return route.fulfill({ contentType: 'text/html', body: source });
    }
    if (url.pathname.startsWith('/static/')) {
      const relPath = url.pathname.slice('/static/'.length);
      const filePath = path.join(staticDir, relPath);
      if (!filePath.startsWith(staticDir) || !fs.existsSync(filePath) || fs.statSync(filePath).isDirectory()) {
        return route.fulfill({ status: 404, body: 'Not Found' });
      }
      const ext = path.extname(filePath);
      const contentType = ext === '.css' ? 'text/css' : ext === '.js' ? 'application/javascript' : ext === '.html' ? 'text/html' : 'application/octet-stream';
      return route.fulfill({
        status: 200,
        contentType,
        headers: { 'Cache-Control': 'no-cache' },
        body: fs.readFileSync(filePath),
      });
    }
    if (request.method() !== 'GET') {
      calls.push({ path: url.pathname, method: request.method(), body: request.postDataJSON() });
      if (options.write) {
        const origFulfill = route.fulfill.bind(route);
        route.fulfill = async response => {
          const status = (response && response.status) || 200;
          if (status >= 200 && status < 300) {
            if (url.pathname === '/settings/api/config') serverPending = true;
            if (url.pathname === '/settings/api/apply') serverPending = false;
          }
          return origFulfill(response);
        };
        return options.write(route, calls);
      }
      if (url.pathname === '/settings/api/config') serverPending = true;
      if (url.pathname === '/settings/api/apply') serverPending = false;
      return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
    }
    reads.push(url.pathname);
    let body = { ok: true };
    if (url.pathname === '/settings/api/config') body = { config: options.config || config, source: options.firstRun ? 'template' : 'store', defaults: { brain_briefing: '預設工作指示' }, secret_hints: { 'chat.token': 'a1B2', 'inbox.user_client_api_hash': 'h1H2', 'inbox.todo_mcp_token': 't1T2' } };
    if (url.pathname === '/api/status') body = { ok: true, mode: 'running', version: 'review fixture', uptime_seconds: 3600, settings_pending_apply: serverPending };
    if (url.pathname === '/api/brain') body = { ok: true, agent: 'cursor', model: 'cursor-model', source: 'session' };
    if (url.pathname === '/api/todos') body = { ok: true, today: '2026-11-06', timezone: 'Asia/Taipei', todos: options.planning ? Array.from({ length: 24 }, (_, i) => ({ id: i + 1, content: '待辦 ' + (i + 1) + '：整理今日工作與確認後續安排', status: 'open', due_at: i === 23 ? null : '2026-11-06', due_date: i === 23 ? null : '2026-11-06' })) : [] };
    if (url.pathname === '/api/calendar') body = { ok: true, items: [], skipped_schedules: 0 };
    if (url.pathname === '/api/followups') body = { ok: true, followups: [] };
    if (url.pathname === '/api/projects') body.projects = [];
    if (url.pathname === '/api/memories') body.memories = [];
    if (url.pathname === '/api/sessions') body.sessions = [];
    if (url.pathname === '/api/schedules') body.schedules = options.schedules ? [schedule] : [];
    if (url.pathname === '/api/schedules/1') body.schedule = schedule;
    if (url.pathname === '/api/schedule-templates') body.templates = [];
    if (url.pathname === '/api/models') body.models = options.models ? [{ id: 'fixture-model', label: '測試模型', source: 'fixture', enabled: true }] : [];
    if (url.pathname === '/settings/api/user-client/status') body = { ok: true, connected: !!options.userClientConnected, user_client_configured: !!options.userClientConfigured || !!options.userClientConnected, receive_active: !!options.userClientConnected };
    if (url.pathname === '/settings/api/inbox/recent-dialogs') body = { ok: true, connected: !!options.userClientConnected, dialogs: options.recentDialogs || [] };
    await route.fulfill({ contentType: 'application/json', body: JSON.stringify(body) });
  });
  await page.goto('http://telebrain.test/settings');
  await page.waitForFunction(() => document.getElementById('f-chat.token').value === 'fixture-token');
  await page.waitForTimeout(100);
  return { context, page, calls, errors, reads, externalRequests };
}

async function modifyField(page, selector, value) {
  const input = page.locator(selector);
  const row = page.locator('.readfirst-row').filter({ has: input });
  if (await row.count() > 0) {
    const editBtn = row.locator('.readfirst-edit');
    if (await editBtn.isVisible()) {
      await editBtn.click();
    }
    if (typeof value === 'boolean') {
      await input.setChecked(value);
    } else {
      await input.fill(String(value));
    }
    await row.locator('.readfirst-confirm').click();
  } else {
    if (typeof value === 'boolean') {
      await input.setChecked(value);
    } else {
      await input.fill(String(value));
    }
  }
}

async function check(name, body) {
  if (process.env.UI_TEST_FILTER && !name.includes(process.env.UI_TEST_FILTER)) return;
  await body();
  console.log(`PASS ${name}`);
}

(async () => {
  const browser = await chromium.launch({ headless: true, ...(process.env.CHROMIUM_EXECUTABLE ? { executablePath: process.env.CHROMIUM_EXECUTABLE } : {}) });
  try {
    await check('readfirst chat rows confirm cancel replace and open validation errors', async () => {
      const { context, page, calls } = await fixture(browser);
      const admin = page.locator('[id="f-chat.admin_id"]');
      const row = admin.locator('xpath=..').locator('xpath=..');
      assert(!await admin.isVisible(), 'admin id input starts hidden');
      const adminRow = page.locator('.readfirst-row').filter({ has: admin });
      await adminRow.locator('.readfirst-edit').click();
      await admin.fill('456');
      await adminRow.locator('.readfirst-cancel').click();
      assert.equal(await admin.inputValue(), '123');
      assert(!await page.locator('#settings-save-bar').isVisible());
      await adminRow.locator('.readfirst-edit').click();
      await admin.fill('456');
      await adminRow.locator('.readfirst-confirm').click();
      assert(!await admin.isVisible());
      assert.match(await adminRow.locator('.readfirst-value').textContent(), /456/);
      const tokenRow = page.locator('.readfirst-row').filter({ has: page.locator('[id="f-chat.token"]') });
      assert.match(await tokenRow.locator('.readfirst-value').textContent(), /••••a1B2 · 已鎖定/);
      await page.locator('#save').click();
      await page.waitForFunction(() => document.getElementById('settings-save-bar').hidden);
      assert.equal(calls.at(-1).body.chat.token, 'fixture-token', 'unchanged secret keeps its received placeholder');
      await tokenRow.locator('.readfirst-edit').click();
      assert.equal(await page.locator('[id="f-chat.token"]').getAttribute('type'), 'password');
      await page.locator('[id="f-chat.token"]').fill('new-token-1234');
      await tokenRow.locator('.readfirst-confirm').click();
      assert.match(await tokenRow.locator('.readfirst-value').textContent(), /新值（待儲存）/);
      await page.locator('#save').click();
      await page.waitForFunction(() => document.getElementById('settings-save-bar').hidden);
      assert.equal(calls.at(-1).body.chat.token, 'new-token-1234');
      assert.match(await tokenRow.locator('.readfirst-value').textContent(), /••••1234 · 已鎖定/);
      assert.notEqual(await page.evaluate(() => document.activeElement?.tagName.toLowerCase()), 'body', 'focus not on body after save');
      await adminRow.locator('.readfirst-edit').click();
      await admin.fill('789');
      await adminRow.locator('.readfirst-confirm').click();
      await context.route('**/settings/api/config', route => route.fulfill({ status: 400, json: { ok: false, errors: [{ field: 'chat.admin_id', message: '管理員錯誤' }] } }));
      await page.locator('#save').click();
      await page.locator('.validation-error').waitFor();
      assert(await admin.isVisible(), 'validation reopens field');
      assert.equal(await admin.inputValue(), '789');
      await context.close();
    });

    await check('readfirst pending notice tracks this tab and apply dialog guards requests and focus', async () => {
      const { context, page, calls } = await fixture(browser);
      assert.equal(await page.locator('#settings-pending-notice').count(), 1, 'sidebar contains pending notice');
      await modifyField(page, '[id="f-chat.admin_id"]', '456');
      await page.locator('#save').click();
      await page.locator('#settings-pending-notice').waitFor();
      assert.match(await page.locator('#settings-pending-text').textContent(), /聊天/);
      await page.locator('#apply').click();
      const dialog = page.locator('#settings-apply-dialog');
      assert(await dialog.isVisible());
      assert.equal(await dialog.getAttribute('role'), 'alertdialog');
      assert.match(await dialog.textContent(), /Telegram 的新訊息會在啟動後處理.*最多等待 60 秒後中斷/);
      assert(await dialog.evaluate(e => e.contains(document.activeElement)));
      await page.keyboard.press('Shift+Tab');
      assert(await dialog.evaluate(e => e.contains(document.activeElement)));
      await page.keyboard.press('Escape');
      assert(!await dialog.isVisible());
      assert(await page.locator('#apply').evaluate(e => e === document.activeElement));
      assert(!calls.some(c => c.path === '/settings/api/apply'));
      await page.reload();
      await page.locator('#settings-pending-notice').waitFor();
      assert.equal(await page.locator('#settings-pending-text').textContent(), '已儲存的變更要重啟才會生效');
      await modifyField(page, '[id="f-chat.admin_id"]', '789');
      await page.locator('#apply').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => !document.getElementById('reconnect-notice').hidden);
      assert.deepEqual(calls.slice(-2).map(c => c.path), ['/settings/api/config', '/settings/api/apply']);
      assert.equal(calls.at(-2).body.chat.admin_id, 789);
      await context.close();
    });

    await check('shared confirmation dialog supports custom title, escape restores focus, and alternative callback', async () => {
      const { context, page } = await fixture(browser);
      const btn = page.locator('#settings-search');
      await btn.focus();
      await page.evaluate(() => {
        window.__altCalled = false;
        window.__confirmCalled = false;
        openConfirmDialog({
          title: '刪除 agent「小幫手」？',
          body: '儲存後才會真正刪除。',
          confirmLabel: '刪除',
          danger: true,
          alternative: {
            label: '改為停用',
            onClick: () => { window.__altCalled = true; },
          },
          onConfirm: () => { window.__confirmCalled = true; },
        });
      });
      const dialog = page.locator('#settings-apply-dialog');
      assert(await dialog.isVisible(), 'dialog is visible');
      assert.equal(await dialog.getAttribute('role'), 'alertdialog');
      assert.equal(await page.locator('#settings-apply-title').textContent(), '刪除 agent「小幫手」？');
      const altBtn = page.locator('#alternative-settings-apply');
      assert(await altBtn.isVisible(), 'alternative button is visible');
      assert.equal(await altBtn.textContent(), '改為停用');
      const confirmBtn = page.locator('#confirm-settings-apply');
      assert(await confirmBtn.evaluate(e => e.classList.contains('danger')), 'confirm button has danger class');

      // Test Escape restores focus to triggering element
      await page.keyboard.press('Escape');
      assert(!await dialog.isVisible(), 'dialog closed after Escape');
      assert(await btn.evaluate(e => e === document.activeElement), 'focus returned to triggering element');

      // Reopen and test alternative click
      await btn.focus();
      await page.evaluate(() => {
        openConfirmDialog({
          title: '刪除 agent「小幫手」？',
          body: '儲存後才會真正刪除。',
          confirmLabel: '刪除',
          danger: true,
          alternative: {
            label: '改為停用',
            onClick: () => { window.__altCalled = true; },
          },
        });
      });
      await altBtn.click();
      assert(!await dialog.isVisible(), 'dialog closed after alternative click');
      assert.equal(await page.evaluate(() => window.__altCalled), true, 'alternative callback was called');
      await context.close();
    });

    await check('allowed chat list shows collapsed summary, cancel deletion keeps chat, confirm deletion removes from payload', async () => {
      const allowedConfig = {
        ...config,
        chat: {
          ...config.chat,
          allowed: {
            '-456': { label: '工作群', user_ids: [123, 456], thread_ids: [null, 42] },
          },
        },
      };
      const { context, page, calls } = await fixture(browser, { config: allowedConfig });
      await page.locator('[data-tool="settings"]').click();
      const row = page.locator('#allowed-rows .item-row').first();
      const summary = row.locator('.allowed-summary');
      assert(await summary.isVisible(), 'collapsed summary is visible');
      assert.match(await summary.textContent(), /工作群/);
      assert.match(await summary.textContent(), /-456/);
      assert.match(await summary.textContent(), /2 位使用者/);
      assert.match(await summary.textContent(), /null, 42/);

      // Cancel deletion
      await row.locator('.remove-row').first().click();
      const dialog = page.locator('#settings-apply-dialog');
      assert(await dialog.isVisible(), 'confirm dialog is visible on delete');
      assert.match(await page.locator('#settings-apply-title').textContent(), /工作群/);
      await page.keyboard.press('Escape');
      assert(!await dialog.isVisible(), 'dialog closed after cancel');
      assert.equal(await page.locator('#allowed-rows .item-row').count(), 1, 'row remains after cancel');
      assert.equal(await page.evaluate(() => settingsDirty()), false, 'no unsaved edits after cancelling delete');

      // Confirm deletion
      await row.locator('.remove-row').first().click();
      await page.locator('#confirm-settings-apply').click();
      assert.equal(await page.evaluate(() => settingsDirty()), true, 'dirty after confirm delete');
      await page.locator('#save').click();
      await page.waitForFunction(() => document.getElementById('shell-settings').textContent === '已儲存待套用');
      const lastSave = calls.find(c => c.path === '/settings/api/config');
      assert.deepEqual(lastSave?.body?.chat?.allowed, {}, 'payload does not contain deleted chat');
      await context.close();
    });

    await check('inbox whitelist section supports tabs with counts, add from recent marks new and saves, shows hint when disconnected', async () => {
      const whitelistConfig = {
        ...config,
        inbox: {
          ...config.inbox,
          dm_whitelist: [{ chat_id: 111, label: '小美' }],
          group_whitelist: [{ chat_id: 222, label: '工作組' }],
        },
      };
      const recentDialogs = [
        { chat_id: 333, title: '讀書會', is_group: true },
        { chat_id: 444, title: '阿明', is_group: false },
      ];
      const { context, page, calls } = await fixture(browser, {
        config: whitelistConfig,
        userClientConnected: true,
        recentDialogs,
      });

      // 1. Go to whitelist via section=whitelist
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="whitelist"]').click();
      assert(await page.locator('[data-section-panel="whitelist"]').isVisible(), 'whitelist section is visible');

      // 2. Tabs and counts
      const dmTab = page.locator('#tab-wl-dm');
      const grpTab = page.locator('#tab-wl-grp');
      assert.match(await dmTab.textContent(), /私訊.*1/);
      assert.match(await grpTab.textContent(), /群組.*1/);

      // Edit existing whitelist item label
      const xiaomeiRow = page.locator('#dm-whitelist-rows .item-row', { hasText: '小美' });
      await xiaomeiRow.locator('.edit-row').click();
      const labelInput = xiaomeiRow.locator('[data-f="label"]');
      assert(await labelInput.isVisible(), 'label input visible in editor');
      await labelInput.fill('小美（同事）');
      await xiaomeiRow.locator('.edit-done').click();
      assert.equal(await xiaomeiRow.locator('.whitelist-name').textContent(), '小美（同事）');

      // 3. Switch to group tab
      await grpTab.click();
      assert.equal(await grpTab.getAttribute('aria-selected'), 'true');
      assert(await page.locator('#group-whitelist-panel').isVisible());
      assert(!await page.locator('#dm-whitelist-panel').isVisible());

      // 4. Recent dialogs shows only groups not yet whitelisted (讀書會)
      const recentBox = page.locator('#inbox-recent-dialogs');
      await recentBox.locator('button', { hasText: '讀書會' }).waitFor();
      assert.match(await recentBox.textContent(), /讀書會/);
      assert(!await recentBox.locator('button', { hasText: '阿明' }).isVisible(), 'DM is not listed in group tab recent');

      // 5. Add 讀書會 from recent
      await recentBox.locator('button', { hasText: '讀書會' }).click();
      const newEntry = page.locator('#group-whitelist-rows .item-row', { hasText: '讀書會' });
      assert(await newEntry.isVisible(), '讀書會 added to group whitelist');
      assert(await newEntry.locator('.badge-new').isVisible(), 'marked as newly added');
      assert.match(await grpTab.textContent(), /群組.*2/, 'count incremented');
      assert(!await recentBox.locator('button', { hasText: '讀書會' }).isVisible(), 'removed from recent list');

      // 6. Save payload contains the new entry
      await page.locator('#save').click();
      await page.waitForFunction(() => document.getElementById('shell-settings').textContent === '已儲存待套用');
      const lastSave = calls.find(c => c.path === '/settings/api/config');
      assert.deepEqual(
        lastSave?.body?.inbox?.group_whitelist,
        [{ chat_id: 222, label: '工作組' }, { chat_id: 333, label: '讀書會' }],
        'saved payload contains new group whitelist entry'
      );
      assert.deepEqual(
        lastSave?.body?.inbox?.dm_whitelist,
        [{ chat_id: 111, label: '小美（同事）' }],
        'saved payload contains updated whitelist item label'
      );

      // 7. Check disconnected hint
      await context.route('**/settings/api/user-client/status', route => route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ ok: true, connected: false, user_client_configured: false })
      }));
      await context.route('**/settings/api/inbox/recent-dialogs', route => route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ ok: true, connected: false, dialogs: [] })
      }));
      await page.locator('#inbox-refresh-dialogs').click();
      await page.waitForTimeout(100);
      assert.match(await page.locator('#inbox-dialogs-hint').textContent(), /需先連線.*個人帳號/);

      // 8. Test Inbox Rules links to whitelist
      await page.locator('[data-section="inbox"]').click();
      await page.locator('#go-whitelist').click();
      assert(await page.locator('[data-section-panel="whitelist"]').isVisible(), 'go-whitelist navigated to whitelist section');

      await context.close();
    });

    await check('recent dialogs drops stale concurrent responses and avoids duplicates on tab switch, not fetched when in inbox section', async () => {
      let recentCallCount = 0;
      const recentDialogs = [
        { chat_id: 501, title: '對話一', is_group: false },
        { chat_id: 502, title: '對話二', is_group: false },
      ];
      const { context, page } = await fixture(browser, {
        userClientConnected: true,
        recentDialogs,
      });

      await context.route('**/settings/api/inbox/recent-dialogs', async route => {
        recentCallCount++;
        await new Promise(r => setTimeout(r, 120));
        return route.fulfill({
          contentType: 'application/json',
          body: JSON.stringify({
            ok: true,
            connected: true,
            dialogs: [
              { chat_id: 501, title: '對話一', is_group: false },
              { chat_id: 502, title: '對話二', is_group: false },
            ]
          })
        });
      });

      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="whitelist"]').click();

      const dmTab = page.locator('#tab-wl-dm');
      const grpTab = page.locator('#tab-wl-grp');
      await grpTab.click();
      await dmTab.click();

      await page.waitForTimeout(350);
      const rows = page.locator('#inbox-recent-dialogs .recent-dialog-row');
      const chatIds = await rows.locator('button').evaluateAll(btns => btns.map(b => b.dataset.chatId));
      assert(chatIds.length > 0, 'dialogs displayed');
      assert.equal(new Set(chatIds).size, chatIds.length, `no duplicate chat_ids, found: ${JSON.stringify(chatIds)}`);

      const countBeforeInbox = recentCallCount;
      await page.locator('[data-section="inbox"]').click();
      await page.waitForTimeout(100);
      assert.equal(recentCallCount, countBeforeInbox, 'recent-dialogs not called when navigating to inbox section');

      await context.close();
    });

    await check('personal account row displays connected, needs re-login, or not configured, expands and collapses login steps', async () => {
      // 1. Not configured
      const { context, page } = await fixture(browser, {
        userClientConnected: false,
        userClientConfigured: false,
      });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="inbox"]').click();

      const accountRow = page.locator('#user-client-account-row');
      assert(await accountRow.isVisible(), 'account row is visible');
      assert.equal(await accountRow.locator('#user-client-account-value').textContent(), '未設定');
      const loginBtn = accountRow.locator('#user-client-account-btn');
      assert.equal(await loginBtn.textContent(), '登入');
      const steps = page.locator('#user-client-steps');
      assert(!await steps.isVisible(), 'steps hidden initially');

      // Click 登入 to reveal steps
      await loginBtn.click();
      assert(await steps.isVisible(), 'steps revealed after clicking login');

      // Click cancel to collapse
      await page.locator('#uc-cancel').click();
      assert(!await steps.isVisible(), 'steps collapsed after clicking cancel');

      // 2. Needs re-login
      await context.route('**/settings/api/user-client/status', route => route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ ok: true, connected: false, user_client_configured: true })
      }));
      await page.evaluate(() => refreshUserClientStatus());
      assert.equal(await accountRow.locator('#user-client-account-value').textContent(), '需要重新登入');
      assert.equal(await loginBtn.textContent(), '重新登入');

      // 3. Connected
      await context.route('**/settings/api/user-client/status', route => route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ ok: true, connected: true, user_client_configured: true, receive_active: true })
      }));
      await page.evaluate(() => refreshUserClientStatus());
      assert.equal(await accountRow.locator('#user-client-account-value').textContent(), '已連線');
      assert.equal(await loginBtn.textContent(), '重新登入');
      assert(!await steps.isVisible(), 'steps remain hidden when connected');

      await context.close();
    });

    await check('agent list supports search, expand, disable, delete alternative, add, and session effect', async () => {
      const { context, page, calls } = await fixture(browser, {
        config: {
          ...config,
          agents: {
            '審查': { profile: 'claude-code', model: 'claude-3-7-sonnet', effort: 'high', enabled: true, good_at: 'code review' },
            '翻譯': { profile: 'kiro', model: null, effort: null, enabled: true, good_at: '中英翻譯' },
          }
        }
      });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="agents"]').click();

      // 1. Effect notice
      assert.equal(await page.locator('#settings-effect').textContent(), '◇ 儲存後，下次開啟工作階段生效');

      // 2. Search by skill
      const search = page.locator('#agent-search');
      await search.fill('review');
      const rows = page.locator('#agent-rows .item-row');
      assert.equal(await rows.filter({ hasText: '審查' }).count(), 1);
      assert(await rows.filter({ hasText: '審查' }).isVisible());
      assert(!await rows.filter({ hasText: '翻譯' }).isVisible());
      await search.fill('');
      assert(await rows.filter({ hasText: '翻譯' }).isVisible());

      // 3. Expand row
      const reviewRow = rows.filter({ hasText: '審查' });
      const reviewBtn = reviewRow.locator('.agent-row-head');
      assert.equal(await reviewBtn.getAttribute('aria-expanded'), 'false');
      assert(!await reviewRow.locator('.agent-row-detail').isVisible());
      await reviewBtn.click();
      assert.equal(await reviewBtn.getAttribute('aria-expanded'), 'true');
      assert(await reviewRow.locator('.agent-row-detail').isVisible());

      // 4. Disable agent
      const toggleBtn = reviewRow.locator('.agent-toggle-btn');
      assert.equal(await toggleBtn.textContent(), '停用');
      await toggleBtn.click();
      assert.equal(await toggleBtn.textContent(), '啟用');
      assert.equal(await reviewRow.locator('.agent-status').textContent(), '停用');
      assert.match(await page.locator('#settings-change-count').textContent(), /^1 項未儲存/);

      // Re-enable
      await toggleBtn.click();
      assert.equal(await toggleBtn.textContent(), '停用');
      assert.equal(await reviewRow.locator('.agent-status').textContent(), '啟用');
      assert(await page.locator('#settings-save-bar').isHidden());

      // 5. Delete dialog, cancel and alternative
      const translateRow = rows.filter({ hasText: '翻譯' });
      await translateRow.locator('.agent-row-head').click();
      const deleteBtn = translateRow.locator('.agent-delete-btn');
      await deleteBtn.click();

      const overlay = page.locator('#settings-apply-overlay');
      assert(await overlay.isVisible());
      assert.equal(await page.locator('#settings-apply-title').textContent(), '刪除 agent「翻譯」？');

      // Cancel delete
      await page.locator('#cancel-settings-apply').click();
      assert(!await overlay.isVisible());
      assert(await translateRow.isVisible());
      assert(await page.locator('#settings-save-bar').isHidden());

      // Delete with alternative "改為停用"
      await deleteBtn.click();
      assert(await overlay.isVisible());
      await page.locator('#alternative-settings-apply').click();
      assert(!await overlay.isVisible());
      assert(await translateRow.isVisible());
      assert.equal(await translateRow.locator('.agent-status').textContent(), '停用');
      assert.match(await page.locator('#settings-change-count').textContent(), /^1 項未儲存/);

      // 6. Add new agent
      await page.locator('#add-agent').click();
      const firstRow = page.locator('#agent-rows .item-row').first();
      await firstRow.locator('[data-f="name"]').fill('助手');
      await firstRow.locator('[data-f="good_at"]').fill('整理筆記');

      // Save
      await page.locator('#save').click();
      await page.waitForFunction(() => document.getElementById('settings-save-bar').hidden);
      const lastCall = calls.at(-1).body;
      assert.equal(lastCall.agents['助手'].good_at, '整理筆記');
      assert.equal(lastCall.agents['助手'].enabled, true);
      assert.equal(lastCall.agents['翻譯'].enabled, false);

      await context.close();
    });

    await check('keyboard delete agent confirms and restores focus without dropping to body', async () => {
      const { context, page } = await fixture(browser, {
        config: {
          ...config,
          agents: {
            '翻譯': { profile: 'kiro', model: null, effort: null, enabled: true, good_at: '中英翻譯' },
          }
        }
      });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="agents"]').click();

      const translateRow = page.locator('#agent-rows .item-row', { hasText: '翻譯' });
      await translateRow.locator('.agent-row-head').click();
      const deleteBtn = translateRow.locator('.agent-delete-btn');

      // 1. Esc test: focus returns to deleteBtn
      await deleteBtn.focus();
      await page.keyboard.press('Enter');
      const overlay = page.locator('#settings-apply-overlay');
      assert(await overlay.isVisible());
      await page.keyboard.press('Escape');
      assert(!await overlay.isVisible());
      assert(await deleteBtn.evaluate(e => e === document.activeElement), 'Esc restores focus to trigger');

      // 2. Alternative "改為停用" test: focus returns to deleteBtn
      await deleteBtn.focus();
      await page.keyboard.press('Enter');
      assert(await overlay.isVisible());
      await page.locator('#alternative-settings-apply').click();
      assert(!await overlay.isVisible());
      assert(await deleteBtn.evaluate(e => e === document.activeElement), 'alternative restores focus to trigger');

      // 3. Confirm delete test: row is removed, focus does NOT drop to body
      await deleteBtn.focus();
      await page.keyboard.press('Enter');
      assert(await overlay.isVisible());
      const confirmBtn = page.locator('#confirm-settings-apply');
      await confirmBtn.focus();
      await page.keyboard.press('Enter');
      assert(!await overlay.isVisible());
      assert.equal(await page.locator('#agent-rows .item-row', { hasText: '翻譯' }).count(), 0);
      const activeTag = await page.evaluate(() => document.activeElement ? document.activeElement.tagName.toLowerCase() : null);
      assert.notEqual(activeTag, 'body', 'focus should not drop to body after deleting row');

      await context.close();
    });

    await check('agent search filter is retained after discard refills form and when adding new agent', async () => {
      const { context, page } = await fixture(browser, {
        config: {
          ...config,
          agents: {
            '審查': { profile: 'claude-code', model: 'claude-3-7-sonnet', effort: 'high', enabled: true, good_at: 'code review' },
            '翻譯': { profile: 'kiro', model: null, effort: null, enabled: true, good_at: '中英翻譯' },
          }
        }
      });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="agents"]').click();

      // 1. Search "審查"
      const search = page.locator('#agent-search');
      await search.fill('審查');
      const rows = page.locator('#agent-rows .item-row');
      assert(await rows.filter({ hasText: '審查' }).isVisible());
      assert(!await rows.filter({ hasText: '翻譯' }).isVisible());

      // 2. Make an edit to trigger dirty state and show save bar
      const reviewRow = rows.filter({ hasText: '審查' });
      await reviewRow.locator('.agent-row-head').click();
      await reviewRow.locator('.agent-toggle-btn').click();
      assert(await page.locator('#settings-save-bar').isVisible());

      // 3. Discard: calls fillForm, which refills agents
      await page.locator('#discard-settings').click();
      assert(!await page.locator('#settings-save-bar').isVisible());

      // 4. Verify only matching row is visible (翻譯 should still be hidden!)
      assert(await rows.filter({ hasText: '審查' }).isVisible(), '審查 row visible after discard');
      assert(!await rows.filter({ hasText: '翻譯' }).isVisible(), '翻譯 row still hidden by search after discard');

      await context.close();
    });

    await check('models section displays profile tabs, default enabled filter, search, refresh, toggle flash, and error retention', async () => {
      const requests = [];
      const { context, page } = await fixture(browser);

      let kiroModels = [
        { id: 'kiro-enabled', label: '啟用模型', source: 'cli', enabled: true },
        { id: 'kiro-disabled', label: '停用模型', source: 'cli', enabled: false },
      ];
      let kiroShouldFail = false;

      await context.route('**/api/models*', async route => {
        const url = new URL(route.request().url());
        const profile = url.searchParams.get('profile');
        const refresh = url.searchParams.get('refresh');
        requests.push({ profile, refresh });

        if (profile === 'claude-code') {
          return route.fulfill({
            contentType: 'application/json',
            body: JSON.stringify({ ok: true, models: [{ id: 'claude-haiku', label: 'Haiku', source: 'seed', enabled: true }] })
          });
        }
        if (profile === 'kiro') {
          if (kiroShouldFail) {
            return route.fulfill({
              contentType: 'application/json',
              body: JSON.stringify({ ok: false, error: '自訂指令失敗' })
            });
          }
          return route.fulfill({
            contentType: 'application/json',
            body: JSON.stringify({ ok: true, models: kiroModels })
          });
        }
        return route.fulfill({
          contentType: 'application/json',
          body: JSON.stringify({ ok: true, models: [] })
        });
      });

      let togglePayload = null;
      await context.route('**/api/models/toggle', async route => {
        togglePayload = JSON.parse(route.request().postData());
        return route.fulfill({
          contentType: 'application/json',
          body: JSON.stringify({ ok: true })
        });
      });

      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="models"]').click();

      // 1. Claude Code loads automatically, kiro does not fetch
      await page.waitForSelector('.models-tablist');
      assert(requests.some(r => r.profile === 'claude-code' && !r.refresh), 'claude-code fetched without refresh');
      assert(!requests.some(r => r.profile === 'kiro'), 'kiro not fetched yet');

      // 2. Select kiro tab
      const kiroTab = page.locator('[data-model-profile-tab="kiro"]');
      await kiroTab.click();
      const kiroCard = page.locator('.model-catalog-card[data-model-profile="kiro"]');
      assert(!await kiroCard.isHidden());
      assert(await kiroCard.locator('.model-catalog-empty').isVisible());
      assert(!requests.some(r => r.profile === 'kiro'), 'kiro still not fetched');

      // 3. Refresh kiro models
      const refreshBtn = kiroCard.locator('[data-refresh-profile="kiro"]');
      await refreshBtn.click();
      assert(requests.some(r => r.profile === 'kiro' && r.refresh === '1'), 'kiro refresh requested');

      // 4. Default: only enabled model is listed
      await kiroCard.locator('.model-item-row').filter({ hasText: 'kiro-enabled' }).waitFor();
      assert(await kiroCard.locator('.model-item-row').filter({ hasText: 'kiro-enabled' }).isVisible());
      assert(!await kiroCard.locator('.model-item-row').filter({ hasText: 'kiro-disabled' }).isVisible());
      assert.equal(await kiroTab.locator('.models-tab-count').textContent(), '1');
      assert.match(await kiroCard.locator('.model-summary').textContent(), /1 \/ 2/);

      // 5. Show all toggle
      const showAllBtn = kiroCard.locator('.model-show-all');
      await showAllBtn.click();
      assert(await kiroCard.locator('.model-item-row').filter({ hasText: 'kiro-enabled' }).isVisible());
      const disabledRow = kiroCard.locator('.model-item-row').filter({ hasText: 'kiro-disabled' });
      assert(await disabledRow.isVisible());
      assert.match(await disabledRow.textContent(), /停用/);

      // 6. Search
      await showAllBtn.click(); // turn off show all
      assert(!await disabledRow.isVisible());
      const searchInput = kiroCard.locator('.model-search');
      await searchInput.fill('disabled');
      assert(await disabledRow.isVisible());
      assert(!await kiroCard.locator('.model-item-row').filter({ hasText: 'kiro-enabled' }).isVisible());
      await searchInput.fill('');

      // 7. Toggle model and flash "已生效"
      await showAllBtn.click(); // turn on show all
      const checkbox = disabledRow.locator('input[type="checkbox"]');
      await checkbox.click();
      await disabledRow.locator('.model-flash').waitFor({ state: 'visible' });
      assert.deepEqual(togglePayload, { profile: 'kiro', model_id: 'kiro-disabled', enabled: true });
      assert(await disabledRow.locator('.model-flash').isVisible());
      assert.equal(await disabledRow.locator('.model-flash').textContent(), '已生效');
      assert.equal(await kiroTab.locator('.models-tab-count').textContent(), '2');

      // 8. Failed refresh keeps previous list and displays error
      kiroShouldFail = true;
      await refreshBtn.click();
      await kiroCard.locator('.model-catalog-error').waitFor({ state: 'visible' });
      assert(await disabledRow.isVisible(), 'previous list retained on failure');
      assert(await kiroCard.locator('.model-catalog-error').isVisible());
      assert.match(await kiroCard.locator('.model-catalog-error').textContent(), /自訂指令失敗/);

      // 9. Second refresh succeeds: error block is cleared/hidden and list updates
      kiroShouldFail = false;
      kiroModels = [
        { id: 'kiro-new', label: '新模型', source: 'cli', enabled: true },
      ];
      await refreshBtn.click();
      await kiroCard.locator('.model-item-row').filter({ hasText: 'kiro-new' }).waitFor();
      assert(!await kiroCard.locator('.model-catalog-error').isVisible(), 'error hidden on successful refresh');
      assert.equal(await kiroCard.locator('.model-catalog-error').textContent(), '');

      // 10. Failed toggle restores checkbox and shows error
      let toggleShouldFail = true;
      await context.route('**/api/models/toggle', async route => {
        if (toggleShouldFail) {
          return route.fulfill({
            contentType: 'application/json',
            body: JSON.stringify({ ok: false, error: '勾選模型失敗' })
          });
        }
        return route.fulfill({
          contentType: 'application/json',
          body: JSON.stringify({ ok: true })
        });
      });
      const newRow = kiroCard.locator('.model-item-row').filter({ hasText: 'kiro-new' });
      const newCheckbox = newRow.locator('input[type="checkbox"]');
      assert.equal(await newCheckbox.isChecked(), true);
      await newCheckbox.click();
      await kiroCard.locator('.model-catalog-error').waitFor({ state: 'visible' });
      assert.equal(await newCheckbox.isChecked(), true, 'checkbox restored to true on toggle failure');
      assert.match(await kiroCard.locator('.model-catalog-error').textContent(), /勾選模型失敗/);

      await context.close();
    });

    await check('readfirst save bar counts fields across groups and discards or saves all', async () => {
      const { context, page, calls } = await fixture(browser);
      assert.equal(await page.locator('#settings-save-bar').count(), 1, 'detail column includes a conditional save bar');
      assert(!await page.locator('#settings-save-bar').isVisible());
      await modifyField(page, '[id="f-chat.admin_id"]', '456');
      await page.locator('[data-section="system"]').click();
      await modifyField(page, '[id="f-mcp.port"]', '9876');
      assert.match(await page.locator('#settings-change-count').textContent(), /^2 項未儲存/);
      assert.equal(await page.locator('[data-section="chat"] .settings-badge').textContent(), '未儲存');
      assert.equal(await page.locator('[data-section="system"] .settings-badge').textContent(), '未儲存');
      await page.locator('#discard-settings').click();
      assert.equal(await page.locator('[id="f-chat.admin_id"]').inputValue(), '123');
      assert.equal(await page.locator('[id="f-mcp.port"]').inputValue(), '8765');
      assert(!await page.locator('#settings-save-bar').isVisible());
      await modifyField(page, '[id="f-mcp.port"]', '9876');
      await page.locator('#save').click();
      await page.waitForFunction(() => document.getElementById('settings-save-bar').hidden);
      assert.equal(calls.at(-1).body.mcp.port, 9876);
      assert.equal(calls.at(-1).body.chat.admin_id, 123);
      await context.close();
    });

    await check('readfirst groups have summaries, ordered headings, search, and effects', async () => {
      const { context, page, errors } = await fixture(browser, {
        config: {
          ...config,
          chat: { ...config.chat, allowed: { '-456': { label: '主要群組' } } },
          agents: { '審查員': { profile: 'claude-code', model: null, effort: null, enabled: true, good_at: 'code review' } },
        }
      });
      assert.deepEqual(await page.locator('.settings-group-heading').allTextContents(), ['Telegram', '大腦與 Agent', '系統']);
      assert.deepEqual(await page.locator('#view-settings nav.side [data-section]').evaluateAll(nodes => nodes.map(e => e.dataset.section)), ['chat', 'inbox', 'whitelist', 'brain', 'agents', 'models', 'system', 'logs']);
      assert.match(await page.locator('[data-section="chat"] .settings-summary').textContent(), /主場 -456/);
      assert.match(await page.locator('[data-section="whitelist"] .settings-summary').textContent(), /0 個私訊 · 0 個群組/);
      assert.match(await page.locator('[data-section="system"] .settings-summary').textContent(), /127.0.0.1:8765.*Asia\/Taipei/);

      // Search field name
      await page.locator('#settings-search').fill('摘要時間');
      assert.deepEqual(await page.locator('#view-settings nav.side [data-section]:visible').evaluateAll(nodes => nodes.map(e => e.dataset.section)), ['inbox']);
      await page.locator('[data-section="inbox"]').click();
      assert(await page.locator('[id="f-inbox.digest_times"]').evaluate(e => e.closest('.row').classList.contains('search-match')));

      // Search allowed chat label
      await page.locator('#settings-search').fill('主要群組');
      assert.deepEqual(await page.locator('#view-settings nav.side [data-section]:visible').evaluateAll(nodes => nodes.map(e => e.dataset.section)), ['chat']);

      // Search agent name
      await page.locator('#settings-search').fill('審查員');
      assert.deepEqual(await page.locator('#view-settings nav.side [data-section]:visible').evaluateAll(nodes => nodes.map(e => e.dataset.section)), ['agents']);

      // Search agent good_at
      await page.locator('#settings-search').fill('review');
      assert.deepEqual(await page.locator('#view-settings nav.side [data-section]:visible').evaluateAll(nodes => nodes.map(e => e.dataset.section)), ['agents']);

      await page.locator('#settings-search').fill('');
      assert.equal(await page.locator('#view-settings nav.side [data-section]:visible').count(), 8);
      await page.locator('[data-section="models"]').click();
      assert.equal(await page.locator('#settings-effect').textContent(), '● 勾選即時生效，不用儲存');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('readfirst inbox rules rows cover select, checkbox, secret hints and edits', async () => {
      const { context, page, calls } = await fixture(browser);
      await page.locator('[data-section="inbox"]').click();
      await page.locator('#user-client-account-btn').click();

      // 1. Secret field: api_hash shows hint and replacement
      const hashRow = page.locator('.readfirst-row').filter({ has: page.locator('[id="f-uc.api_hash"]') });
      assert.match(await hashRow.locator('.readfirst-value').textContent(), /••••h1H2 · 已鎖定/);
      await hashRow.locator('.readfirst-edit').click();
      await page.locator('[id="f-uc.api_hash"]').fill('new-api-hash');
      await hashRow.locator('.readfirst-confirm').click();
      assert.match(await hashRow.locator('.readfirst-value').textContent(), /新值（待儲存）/);

      // 2. Single text field: digest_times
      const digestRow = page.locator('.readfirst-row').filter({ has: page.locator('[id="f-inbox.digest_times"]') });
      await digestRow.locator('.readfirst-edit').click();
      await page.locator('[id="f-inbox.digest_times"]').fill('09:00, 18:00');
      await digestRow.locator('.readfirst-confirm').click();
      assert.equal(await digestRow.locator('.readfirst-value').textContent(), '09:00, 18:00');

      // 3. Select field: todo_destination
      const destRow = page.locator('.readfirst-row').filter({ has: page.locator('[id="f-inbox.todo_destination"]') });
      assert.match(await destRow.locator('.readfirst-value').textContent(), /mytodo/);
      await destRow.locator('.readfirst-edit').click();
      await page.locator('[id="f-inbox.todo_destination"]').selectOption('mcp_agent');
      await destRow.locator('.readfirst-confirm').click();
      assert.match(await destRow.locator('.readfirst-value').textContent(), /mcp_agent/);
      assert(!await page.locator('#todo-mcp-fields').isHidden(), 'mcp fields become visible');

      // 4. Secret field inside mcp fields: todo_mcp_token
      const mcpTokenRow = page.locator('.readfirst-row').filter({ has: page.locator('[id="f-inbox.todo_mcp_token"]') });
      assert.match(await mcpTokenRow.locator('.readfirst-value').textContent(), /••••t1T2 · 已鎖定/);

      // 5. Checkbox field: advice_enabled
      const adviceRow = page.locator('.readfirst-row').filter({ has: page.locator('[id="f-inbox.advice_enabled"]') });
      assert.equal(await adviceRow.locator('.readfirst-value').textContent(), '關閉');
      await adviceRow.locator('.readfirst-edit').click();
      await page.locator('[id="f-inbox.advice_enabled"]').check();
      await adviceRow.locator('.readfirst-confirm').click();
      assert.equal(await adviceRow.locator('.readfirst-value').textContent(), '開啟');

      // Cancel check: edit advice_enabled, uncheck and cancel
      await adviceRow.locator('.readfirst-edit').click();
      await page.locator('[id="f-inbox.advice_enabled"]').uncheck();
      await adviceRow.locator('.readfirst-cancel').click();
      assert.equal(await adviceRow.locator('.readfirst-value').textContent(), '開啟');

      // Verify user-client login and whitelist are not readfirst rows
      assert.equal(await page.locator('.readfirst-row').filter({ has: page.locator('[id="f-uc.api_id"]') }).count(), 0);
      assert.equal(await page.locator('.readfirst-row').filter({ has: page.locator('#dm-whitelist-rows') }).count(), 0);

      // Save and verify calls
      await page.locator('#save').click();
      await page.waitForFunction(() => document.getElementById('settings-save-bar').hidden);
      const lastCall = calls.at(-1).body;
      assert.equal(lastCall.inbox.user_client_api_hash, 'new-api-hash');
      assert.deepEqual(lastCall.inbox.digest_times, ['09:00', '18:00']);
      assert.equal(lastCall.inbox.todo_destination, 'mcp_agent');
      assert.equal(lastCall.inbox.advice_enabled, true);

      await context.close();
    });

    await check('readfirst brain and system rows cover briefing expand, load defaults, heartbeat and system fields', async () => {
      const { context, page, calls } = await fixture(browser, {
        config: {
          ...config,
          brain: { ...config.brain, briefing: '第一行\n第二行\n第三行\n第四行\n第五行' },
          heartbeat: { enabled: true, interval_minutes: 15, active_hours: '09:00-22:00' },
        }
      });

      // 1. Brain section
      await page.locator('[data-section="brain"]').click();
      const briefingRow = page.locator('.readfirst-row').filter({ has: page.locator('[id="f-brain.briefing"]') });

      // Briefing shows first 3 lines when collapsed
      const expandBtn = briefingRow.locator('.readfirst-expand');
      assert(await expandBtn.isVisible(), 'expand button visible for >3 lines');
      assert.equal(await expandBtn.textContent(), '展開');
      assert.equal(await briefingRow.locator('.readfirst-value').textContent(), '第一行\n第二行\n第三行');

      // Click 展開 -> shows full briefing, button becomes 收起
      await expandBtn.click();
      assert.equal(await expandBtn.textContent(), '收起');
      assert.equal(await briefingRow.locator('.readfirst-value').textContent(), '第一行\n第二行\n第三行\n第四行\n第五行');

      // Click 收起 -> collapses back
      await expandBtn.click();
      assert.equal(await expandBtn.textContent(), '展開');
      assert.equal(await briefingRow.locator('.readfirst-value').textContent(), '第一行\n第二行\n第三行');

      // Click 修改 -> 載入預設
      await briefingRow.locator('.readfirst-edit').click();
      await page.locator('#load-brain-briefing-default').click();
      assert.equal(await page.locator('[id="f-brain.briefing"]').inputValue(), '預設工作指示');
      // Confirm briefing edit -> marked as unsaved
      await briefingRow.locator('.readfirst-confirm').click();
      assert.equal(await briefingRow.locator('.readfirst-value').textContent(), '預設工作指示');
      assert(!await briefingRow.locator('.settings-badge').isHidden(), 'marked as unsaved after loading defaults');

      // Heartbeat settings
      const heartbeatRow = page.locator('.readfirst-row').filter({ has: page.locator('[id="f-heartbeat.enabled"]') });
      assert.equal(await heartbeatRow.locator('.readfirst-value').textContent(), '開啟');

      // Verify brain current is distinct and dl is intact
      assert.equal(await page.locator('#brain-current').innerText(), 'cursor / cursor-model');

      // 2. System section
      await page.locator('[data-section="system"]').click();
      const portRow = page.locator('.readfirst-row').filter({ has: page.locator('[id="f-mcp.port"]') });
      assert.equal(await portRow.locator('.readfirst-value').textContent(), '8765');
      await portRow.locator('.readfirst-edit').click();
      await page.locator('[id="f-mcp.port"]').fill('9999');
      await portRow.locator('.readfirst-confirm').click();
      assert.equal(await portRow.locator('.readfirst-value').textContent(), '9999');

      // Save all and check payload
      await page.locator('#save').click();
      await page.waitForFunction(() => document.getElementById('settings-save-bar').hidden);
      const lastCall = calls.at(-1).body;
      assert.equal(lastCall.brain.briefing, '預設工作指示');
      assert.equal(lastCall.mcp.port, 9999);

      await context.close();
    });


    await check('review snapshots preserve overview and calendar layout', async () => {
      const { context, page } = await fixture(browser, { planning: true, reducedMotion: 'reduce' });
      await context.route('**/api/status', route => route.fulfill({ json: { ok: true, mode: 'setup', reason: '設定尚未完成', version: 'fixture', uptime_seconds: 3600 } }));
      await context.route('**/api/calendar**', route => route.fulfill({ json: { ok: true, items: [
        { kind: 'schedule', id: 1, title: '本週排程', date: '2026-11-06', time: '09:00' },
      ], skipped_schedules: 0 } }));
      for (const [width, height] of [[1440, 900], [1024, 768], [390, 844]]) {
        await page.setViewportSize({ width, height });
        for (const view of ['overview', 'calendar']) {
          await page.goto(`http://telebrain.test/?view=${view}`);
          await page.waitForFunction(view => view === 'overview'
            ? document.getElementById('overview-week-days').children.length === 7
            : document.querySelectorAll('#calendar-grid .cal-cell').length === 42, view);
          if (view === 'overview') await page.locator('.overview-schedule-item').waitFor();
          await page.screenshot({ path: path.join(output, `review-${view}-${width}x${height}.png`), animations: 'disabled', caret: 'hide' });
        }
      }
      await context.close();
    });

    await check('review 1: selected past day retains open and doing overdue todos', async () => {
      const { context, page } = await fixture(browser);
      await context.route('**/api/todos', route => route.fulfill({ json: { ok: true, today: '2026-11-06', todos: [
        { id: 901, content: '週一未開始', status: 'open', due_date: '2026-11-02' },
        { id: 902, content: '週一進行中', status: 'doing', due_date: '2026-11-02' },
      ] } }));
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('#overview-overdue-list .todo-row[data-id="901"]').waitFor();
      await page.locator('#overview-week-days [aria-label="2026-11-02"]').click();
      assert.equal(await page.locator('#overview-day-list .todo-row[data-id="901"]').count(), 1, 'Monday open todo remains in selected day');
      const doing = page.locator('#overview-day-list .todo-row[data-id="902"]');
      assert(await doing.evaluate(e => e.classList.contains('is-overdue')));
      assert.match(await doing.textContent(), /◐/);
      assert(!await page.locator('#overview-day-empty').isVisible());
      assert(!await page.locator('#overview-col-overdue').isVisible());
      await context.close();
    });

    for (const today of ['2026-11-06', '2026-11-01']) {
      await check(`review 2: overview requests its own week after calendar month change (${today})`, async () => {
        const { context, page } = await fixture(browser);
        const monday = today === '2026-11-06' ? '2026-11-02' : '2026-10-26';
        const sunday = today === '2026-11-06' ? '2026-11-08' : '2026-11-01';
        const requests = [];
        const start = new Date(monday + 'T00:00:00');
        const items = Array.from({ length: 7 }, (_, i) => ({ kind: 'schedule', id: i + 1, title: '本週排程 ' + i, time: '09:00', date: new Date(start.getFullYear(), start.getMonth(), start.getDate() + i).toLocaleDateString('sv-SE') }));
        await context.route('**/api/todos', route => route.fulfill({ json: { ok: true, today, todos: [] } }));
        await context.route('**/api/calendar**', route => {
          const url = new URL(route.request().url());
          const from = url.searchParams.get('from');
          const to = url.searchParams.get('to');
          requests.push({ from, to });
          return route.fulfill({ json: { ok: true, items: items.filter(i => i.date >= from && i.date <= to) } });
        });
        await page.goto('http://telebrain.test/?view=calendar');
        await page.locator('#calendar-grid .cal-cell').first().waitFor();
        await page.locator('#calendar-next').click();
        await page.waitForFunction(() => document.getElementById('calendar-month-label').textContent.includes('12 月'));
        await page.locator('[data-tool="overview"]').click();
        await page.waitForFunction(() => document.getElementById('overview-week-days').children.length === 7);
        assert.deepEqual(requests.at(-1), { from: monday, to: sunday }, 'overview must fetch exactly Monday through Sunday');
        for (const item of items) {
          assert.match(await page.locator(`#overview-week-days [aria-label="${item.date}"]`).textContent(), /本週排程/);
        }
        assert.match(await page.locator('#overview-day-schedules').textContent(), /本週排程/);
        const calendarResponse = page.waitForResponse(response => response.url().includes('/api/calendar?'));
        await page.locator('[data-tool="calendar"]').click();
        await calendarResponse;
        await page.waitForFunction(() => document.getElementById('calendar-month-label').textContent.includes('12 月'));
        assert.equal(requests.at(-1).from, '2026-11-29', 'calendar keeps its own month');
        await context.close();
      });
    }

    await check('review 3: late failed undo gets its own error lifetime', async () => {
      const { context, page } = await fixture(browser, { planning: true });
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('#overview-day-list .todo-row').first().waitFor();
      await page.clock.install();
      await page.clock.pauseAt(new Date());
      let failUndo;
      const gate = new Promise(resolve => { failUndo = resolve; });
      await context.route('**/api/todos/1', async route => {
        if (route.request().postDataJSON().status === 'open') {
          await gate;
          return route.fulfill({ status: 500, json: { ok: false, error: '復原伺服器錯誤' } });
        }
        return route.fulfill({ json: { ok: true } });
      });
      await page.locator('#overview-day-list [data-id="1"] .todo-checkbox').check();
      await page.locator('#todo-toast').waitFor();
      await page.clock.runFor(5000);
      assert(await page.locator('#todo-toast').isVisible(), 'notice remains visible at 5 seconds');
      await page.locator('#todo-toast-undo').click();
      assert(await page.locator('#todo-toast-undo').isDisabled(), 'undo is disabled while pending');
      await page.clock.runFor(2000);
      failUndo();
      await page.waitForFunction(() => document.getElementById('todo-toast-text').textContent === '復原伺服器錯誤');
      assert(await page.locator('#todo-toast').isVisible(), 'error remains visible past original 6-second deadline');
      await page.clock.runFor(5000);
      assert(await page.locator('#todo-toast').isVisible(), 'error gets at least 5 seconds');
      await page.clock.runFor(1100);
      assert(!await page.locator('#todo-toast').isVisible());
      await context.close();
    });

    for (const fails of [false, true]) {
      await check(`review 3: older undo ${fails ? 'failure' : 'completion'} preserves newer notice`, async () => {
        const { context, page } = await fixture(browser, { planning: true });
        await page.goto('http://telebrain.test/?view=overview');
        await page.locator('#overview-day-list .todo-row').first().waitFor();
        let release;
        const gate = new Promise(resolve => { release = resolve; });
        await context.route('**/api/todos/1', async route => {
          if (route.request().postDataJSON().status === 'open') await gate;
          return route.fulfill({ status: fails && route.request().postDataJSON().status === 'open' ? 500 : 200, json: { ok: !fails || route.request().postDataJSON().status !== 'open', error: 'A 復原失敗' } });
        });
        await page.locator('#overview-day-list [data-id="1"] .todo-checkbox').check();
        await page.locator('#todo-toast').waitFor();
        await page.locator('#todo-toast-undo').click();
        await page.locator('#overview-day-list [data-id="2"] .todo-checkbox').check();
        await page.waitForFunction(() => document.getElementById('todo-toast-text').textContent.includes('待辦 2：'));
        const newerText = await page.locator('#todo-toast-text').textContent();
        release();
        await page.waitForTimeout(100);
        assert(await page.locator('#todo-toast').isVisible(), 'B remains visible after A settles');
        assert.equal(await page.locator('#todo-toast-text').textContent(), newerText, 'A cannot overwrite B');
        await context.close();
      });
    }

    for (const entry of ['quick', 'overview', 'calendar']) {
      await check(`review 4: ${entry} add ignores duplicate Enter during slow POST`, async () => {
        const { context, page } = await fixture(browser);
        await page.goto(`http://telebrain.test/?view=${entry === 'calendar' ? 'calendar' : 'overview'}`);
        await page.locator(entry === 'calendar' ? '#calendar-inline-add' : '#overview-inline-add').waitFor();
        let release;
        const gate = new Promise(resolve => { release = resolve; });
        let posts = 0;
        await context.route('**/api/todos', async route => {
          if (route.request().method() !== 'POST') return route.fallback();
          posts++;
          await gate;
          return route.fulfill({ json: { ok: true, id: 999 } });
        });
        if (entry === 'quick') await page.locator('#quick-add-btn').click();
        const selector = entry === 'quick' ? '#qa-content' : `#${entry}-inline-add`;
        await page.locator(selector).fill('只新增一次');
        await page.locator(selector).evaluate(input => {
          input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
          input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
        });
        await page.waitForTimeout(100);
        assert.equal(posts, 1, 'two Enter presses must produce only one POST');
        release();
        await page.waitForFunction(selector => document.querySelector(selector).value === '', selector);
        await page.locator('#todo-toast').waitFor();
        await context.close();
      });
    }

    await check('review 6: setup banner and schedule use established palette', async () => {
      const { context, page } = await fixture(browser);
      await context.route('**/api/status', route => route.fulfill({ json: { ok: true, mode: 'setup', reason: '設定尚未完成' } }));
      await context.route('**/api/calendar**', route => route.fulfill({ json: { ok: true, items: [ { kind: 'schedule', id: 1, title: '排程', date: '2026-11-06' } ] } }));
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('.overview-schedule-item').waitFor();
      const banner = page.locator('#status-reason-banner');
      const colors = await banner.evaluate(e => {
        const s = getComputedStyle(e);
        return { background: s.backgroundColor, color: s.color, border: s.borderTopColor };
      });
      assert.deepEqual(colors, { background: 'rgb(254, 242, 242)', color: 'rgb(153, 27, 27)', border: 'rgb(180, 35, 24)' });
      const item = page.locator('.overview-schedule-item');
      assert.equal(await item.evaluate(e => getComputedStyle(e).backgroundColor), 'rgb(255, 255, 255)');
      await item.hover();
      assert.equal(await item.evaluate(e => getComputedStyle(e).backgroundColor), 'rgb(244, 244, 245)');
      await context.close();
    });

    await check('regression: calendar items fit actual cell height without shrinking', async () => {
      const { context, page, errors } = await fixture(browser);
      const items = Array.from({ length: 42 }, (_, day) => {
        const date = new Date(2026, 10, 1 + day).toLocaleDateString('sv-SE');
        return Array.from({ length: 5 }, (_, i) => ({ kind: 'todo', id: day * 5 + i + 1, title: '行事曆項目 ' + (i + 1), date, status: 'open' }));
      }).flat();
      await context.route('**/api/calendar**', route => route.fulfill({ json: { ok: true, items, skipped_schedules: 0 } }));
      await page.setViewportSize({ width: 1440, height: 900 });
      await page.goto('http://telebrain.test/?view=calendar');
      await page.waitForFunction(() => document.querySelectorAll('#calendar-grid .cal-bar').length > 0);
      for (const [width, height] of [[1440, 900], [1024, 768], [390, 844], [1440, 900]]) {
        await page.setViewportSize({ width, height });
        await page.waitForTimeout(100);
        const cells = await page.locator('#calendar-grid .cal-cell').evaluateAll(nodes => nodes.map(cell => {
          const rect = cell.getBoundingClientRect();
          return {
            date: cell.getAttribute('aria-label'), top: rect.top, bottom: rect.bottom, left: rect.left, right: rect.right,
            rows: [...cell.querySelectorAll('.cal-bar:not([hidden]), .cal-more:not([hidden])')].map(row => {
              const r = row.getBoundingClientRect();
              return { height: r.height, top: r.top, bottom: r.bottom, left: r.left, right: r.right, text: row.textContent };
            }),
            bars: cell.querySelectorAll('.cal-bar:not([hidden])').length,
            more: cell.querySelector('.cal-more:not([hidden])')?.textContent,
          };
        }));
        assert.equal(cells.length, 42);
        for (const cell of cells) {
          if (width >= 960) assert(cell.top >= 0 && cell.bottom <= height, 'all six weeks fit: ' + JSON.stringify(cell));
          for (const row of cell.rows) {
            assert(row.height >= 18, `${width}x${height}: item height >= 18px: ${JSON.stringify(row)}`);
            assert(row.top >= cell.top && row.bottom <= cell.bottom, 'item stays inside date cell: ' + JSON.stringify({ cell, row }));
            assert(row.left >= cell.left && row.right <= cell.right, 'item stays within date cell width: ' + JSON.stringify({ cell, row }));
          }
          const total = items.filter(item => item.date === cell.date).length;
          if (total > cell.bars) assert.equal(cell.more, `還有 ${total - cell.bars} 項`);
        }
        assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'no document overflow');
        await page.screenshot({ path: path.join(output, `regression-calendar-${width}x${height}.png`) });
      }
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('regression: brain status labels retain HEAD font size and color', async () => {
      const { context, page, errors } = await fixture(browser);
      await page.locator('[data-section="brain"]').click();
      const labels = page.locator('.brain-current-status dt');
      const actual = await labels.evaluateAll(nodes => nodes.map(node => {
        const style = getComputedStyle(node);
        return { fontSize: style.fontSize, color: style.color };
      }));
      const { execFileSync } = require('node:child_process');
      const headCss = execFileSync('git', ['show', 'HEAD:src/static/css/pages.css'], { cwd: path.join(__dirname, '..'), encoding: 'utf8' });
      await page.route('**/static/css/pages.css', route => route.fulfill({ contentType: 'text/css', body: headCss }));
      await page.reload();
      await page.locator('[data-section="brain"]').click();
      const expected = await labels.evaluateAll(nodes => nodes.map(node => {
        const style = getComputedStyle(node);
        return { fontSize: style.fontSize, color: style.color };
      }));
      assert(expected.length > 0);
      console.log('Brain status styles:', JSON.stringify({ actual, expected }));
      assert.deepEqual(actual, expected, 'brain dt font size and color must match HEAD');
      await page.unroute('**/static/css/pages.css');
      await page.reload();
      await page.locator('[data-section="brain"]').click();
      await page.screenshot({ path: path.join(output, 'regression-settings-brain.png') });
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('console top navigation and page actions stay visible while detail scrolls', async () => {
      const { context, page, errors } = await fixture(browser);
      assert(await page.locator('.shell > .top-bar > nav.tools').count(), 'navigation belongs to top bar');
      assert.equal(await page.locator('#brain-indicator').innerText(), '大腦 cursor · cursor-model');

      // Clean state: #save and #apply are hidden
      assert.equal(await page.locator('#save').isVisible(), false);
      assert.equal(await page.locator('#apply').isVisible(), false);

      // Trigger unsaved edits and pending apply so both controls appear
      await modifyField(page, '[id="f-chat.admin_id"]', '456');
      await page.locator('#save').click();
      await page.waitForFunction(() => document.getElementById('settings-save-bar').hidden);
      await modifyField(page, '[id="f-chat.admin_id"]', '789');

      for (const width of [1440, 1024, 390]) {
        await page.setViewportSize({ width, height: 900 });
        await page.locator('[data-section="system"]').click();
        const header = await page.locator('.top-bar').boundingBox();
        const left = await page.locator('#view-settings nav.side').boundingBox();

        if (width >= 800) {
          // Condition 2: save bar is sticky and visible at multiple scroll positions (top, middle, bottom)
          for (const scrollTarget of [0, 0.5, 1]) {
            await page.locator('#view-settings .main-body').evaluate((e, target) => {
              e.scrollTop = e.scrollHeight * target;
            }, scrollTarget);
            const saveBar = await page.locator('#settings-save-bar').boundingBox();
            assert(saveBar, `save bar visible at scroll position ${scrollTarget}`);
            assert(saveBar.y >= header.y + header.height && saveBar.y + saveBar.height <= 900 + 1, `save bar stays visible in right column viewport at ${width}px, scroll ${scrollTarget}`);
          }
        } else {
          // Originally "scrolled to System bottom still sees save"
          await page.evaluate(() => {
            const scroller = document.querySelector('#view-settings .main.list-detail');
            scroller.scrollTop = scroller.scrollHeight;
          });
          const saveBar = await page.locator('#settings-save-bar').boundingBox();
          assert(saveBar, `save bar visible at scroll position bottom for ${width}px`);
          assert(saveBar.y >= header.y + header.height && saveBar.y + saveBar.height <= 900 + 1, `save bar stays visible at ${width}px when scrolled to bottom`);
        }

        assert.equal((await page.locator('.top-bar').boundingBox()).y, header.y);
        if (width >= 800) assert.equal((await page.locator('#view-settings nav.side').boundingBox()).y, left.y);

        // Condition 1: Accessibility for #save and #apply in 1440/1024/390: in viewport, not clipped, width >= 44
        if (width >= 800) {
          for (const id of ['save', 'apply']) {
            const btn = page.locator('#' + id);
            const box = await btn.boundingBox();
            assert(box, `${id} is visible`);
            assert(box.x >= 0 && box.x + box.width <= width + 1, `${id} clipped horizontally at ${width}px: x=${box.x}, w=${box.width}`);
            assert(box.y >= 0 && box.y + box.height <= 901, `${id} clipped vertically at ${width}px: y=${box.y}, h=${box.height}`);
            assert(box.width >= 44, `${id} width ${box.width}px < 44px at ${width}px`);
          }
        } else {
          // At 390, check #save when scrolled to bottom, and #apply when scrolled to top
          const saveBox = await page.locator('#save').boundingBox();
          assert(saveBox, 'save button is visible at 390px scrolled to bottom');
          assert(saveBox.x >= 0 && saveBox.x + saveBox.width <= width + 1, `save clipped at 390px`);
          assert(saveBox.width >= 44, `save width ${saveBox.width}px < 44px at 390px`);

          await page.locator('#settings-pending-notice').scrollIntoViewIfNeeded();
          const applyBox = await page.locator('#apply').boundingBox();
          assert(applyBox, 'apply button is visible at 390px');
          assert(applyBox.x >= 0 && applyBox.x + applyBox.width <= width + 1, `apply clipped at 390px`);
          assert(applyBox.y >= 0 && applyBox.y + applyBox.height <= 901, `apply clipped vertically at 390px: y=${applyBox.y}, h=${applyBox.height}`);
          assert(applyBox.width >= 44, `apply width ${applyBox.width}px < 44px at 390px`);
        }

        // Condition 3: Pending notice at 390 width must not be occluded by bottom-right floating element (#runtime-info)
        if (width === 390) {
          await page.locator('#settings-pending-notice').scrollIntoViewIfNeeded();
          const noticeBox = await page.locator('#settings-pending-notice').boundingBox();
          const runtimeBox = await page.locator('#runtime-info').boundingBox();
          if (noticeBox && runtimeBox) {
            const overlap = !(noticeBox.x + noticeBox.width <= runtimeBox.x ||
                              runtimeBox.x + runtimeBox.width <= noticeBox.x ||
                              noticeBox.y + noticeBox.height <= runtimeBox.y ||
                              runtimeBox.y + runtimeBox.height <= noticeBox.y);
            assert(!overlap, 'pending notice occluded by #runtime-info at 390px');
          }
        }

        assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
      }
      await page.setViewportSize({ width: 390, height: 900 });
      await page.locator('[data-tool="data"]').click();
      const list = await page.locator('#view-data .list-detail-list').boundingBox();
      const body = await page.locator('#view-data .list-detail-body').boundingBox();
      assert(list.y + list.height <= body.y + 1, 'narrow list is above detail');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('console pending status survives reload, respects edits and recovers from failures', async () => {
      const { context, page } = await fixture(browser, { pendingApply: true });
      await page.reload();
      await page.waitForFunction(() => document.getElementById('shell-settings').textContent === '已儲存待套用');
      const tokenRow = page.locator('.readfirst-row').filter({ has: page.locator('[id="f-chat.token"]') });
      await tokenRow.locator('.readfirst-edit').click();
      await page.locator('[id="f-chat.token"]').fill('edited-token');
      await tokenRow.locator('.readfirst-confirm').click();
      assert.equal(await page.locator('#shell-settings').innerText(), '有未儲存變更');
      await page.locator('[data-tool="overview"]').click();
      await page.locator('#shell-settings').click();
      assert(await page.locator('#view-settings').isVisible());
      assert.equal(await page.locator('[id="f-chat.token"]').inputValue(), 'edited-token');
      await tokenRow.locator('.readfirst-edit').click();
      await page.locator('[id="f-chat.token"]').fill('fixture-token');
      await tokenRow.locator('.readfirst-confirm').click();
      await context.route('**/api/status', route => route.abort());
      await page.evaluate(() => refreshStatus());
      assert.equal(await page.locator('#shell-runtime').innerText(), '無法連線');
      assert.equal(await page.locator('#shell-settings').innerText(), '已儲存待套用');
      await context.unroute('**/api/status');
      await context.route('**/api/status', route => route.fulfill({ json: { ok: true, mode: 'setup', version: '0.9.3', uptime_seconds: 60, settings_pending_apply: false } }));
      await page.evaluate(() => refreshStatus());
      assert.equal(await page.locator('#shell-runtime').innerText(), '設定模式');
      assert(!await page.locator('#shell-settings').isVisible());
      await context.close();
    });

    await check('console runtime label follows uptime examples and stays below drawer', async () => {
      const { context, page } = await fixture(browser, { schedules: true });
      const cases = [[0, '不到 1 分鐘'], [59, '不到 1 分鐘'], [60, '1 分'], [720, '12 分'], [3600, '1 小時 0 分'], [15120, '4 小時 12 分'], [86400, '1 天 0 小時'], [273600, '3 天 4 小時']];
      for (const [seconds, text] of cases) {
        await context.route('**/api/status', route => route.fulfill({ json: { ok: true, mode: 'running', version: '0.9.3', uptime_seconds: seconds, settings_pending_apply: false } }));
        await page.evaluate(() => refreshStatus());
        assert.equal(await page.locator('footer[aria-label="運行資訊"]').innerText(), 'v0.9.3 · 已運行 ' + text);
        await context.unroute('**/api/status');
      }
      assert.equal(await page.locator('[role="status"] footer').count(), 0);
      await context.route('**/api/status', route => route.abort());
      await page.evaluate(() => refreshStatus());
      assert.match(await page.locator('footer[aria-label="運行資訊"]').innerText(), /v0.9.3/);
      await page.locator('[data-tool="schedule"]').click();
      await page.getByRole('button', { name: '詳情', exact: true }).click();
      await page.locator('#schedule-drawer').waitFor({ state: 'visible' });
      assert(await page.locator('footer[aria-label="運行資訊"]').evaluate(e => { const b = e.getBoundingClientRect(); return !e.contains(document.elementFromPoint(b.x + b.width / 2, b.y + b.height / 2)); }));
      assert(await page.locator('#page-actions').evaluate(e => e.inert));
      await context.close();
    });

    await check('console initial failure, brain examples and cross-tab pending state', async () => {
      const { context, page, externalRequests } = await fixture(browser);
      await context.route('**/api/status', route => route.abort());
      await page.reload();
      await page.waitForFunction(() => document.getElementById('shell-runtime').textContent === '無法連線');
      assert(!await page.locator('#runtime-info').isVisible());
      await context.unroute('**/api/status');
      for (const [agent, model, expected] of [['claude-code', 'sonnet-4.5', '大腦 claude-code · sonnet-4.5'], ['cursor', null, '大腦 cursor · 預設模型'], [null, null, '大腦未就緒']]) {
        await context.route('**/api/brain', route => route.fulfill({ json: { ok: true, agent, model } }));
        await page.evaluate(() => refreshBrain());
        assert.equal(await page.locator('#brain-indicator').innerText(), expected);
        await context.unroute('**/api/brain');
      }
      const other = await context.newPage();
      await other.goto('http://telebrain.test/?view=schedule');
      await other.waitForFunction(() => document.getElementById('f-chat.token').value === 'fixture-token');
      await modifyField(page, '[id="f-chat.admin_id"]', '456');
      await page.locator('#save').click();
      await other.waitForFunction(() => document.getElementById('shell-settings').textContent === '已儲存待套用', { timeout: 6000 });
      assert.deepEqual(externalRequests, [], 'requests must stay on the panel origin');
      await other.emulateMedia({ reducedMotion: 'reduce' });
      assert.equal(await other.locator('nav.tools button').first().evaluate(e => getComputedStyle(e).transitionDuration), '0s');
      await context.close();
    });

    await check('overview week strip starts on Monday, shows counts and previews, switches selected day, and links to calendar', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await page.goto('http://telebrain.test/?view=overview');

      const weekDays = page.locator('#overview-week-days button.week-day');
      await weekDays.first().waitFor({ state: 'visible' });
      assert.equal(await weekDays.count(), 7, 'must show 7 days');

      const firstDay = weekDays.first();
      assert.equal(await firstDay.getAttribute('data-date'), '2026-11-02');
      assert.match(await firstDay.textContent(), /週一/);

      const lastDay = weekDays.last();
      assert.equal(await lastDay.getAttribute('data-date'), '2026-11-08');
      assert.match(await lastDay.textContent(), /週日/);

      const todayBtn = page.locator('#overview-week-days button[data-date="2026-11-06"]');
      assert.match(await todayBtn.textContent(), /今天/);
      assert.equal(await todayBtn.getAttribute('aria-pressed'), 'true');

      const backToday = page.locator('#overview-back-today');
      assert(!await backToday.isVisible(), 'back to today hidden when viewing today');

      const wedBtn = page.locator('#overview-week-days button[data-date="2026-11-04"]');
      await wedBtn.click();
      assert.equal(await wedBtn.getAttribute('aria-pressed'), 'true');
      assert.equal(await todayBtn.getAttribute('aria-pressed'), 'false');
      assert(await backToday.isVisible(), 'back to today visible when another day is selected');

      await backToday.click();
      assert.equal(await todayBtn.getAttribute('aria-pressed'), 'true');
      assert(!await backToday.isVisible(), 'back to today hidden after returning');

      const calLink = page.locator('#overview-goto-calendar');
      assert(await calLink.isVisible());
      await calLink.click();
      assert.equal(await page.locator('#view-calendar').isVisible(), true, 'clicking link navigates to calendar');

      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('overview columns group overdue, selected day, and undated with inline add and status controls', async () => {
      const { context, page, calls, errors } = await fixture(browser, { planning: true });
      await context.route('**/api/todos', async route => {
        if (route.request().method() === 'GET') {
          return route.fulfill({
            contentType: 'application/json',
            body: JSON.stringify({
              ok: true,
              today: '2026-11-06',
              timezone: 'Asia/Taipei',
              todos: [
                { id: 201, content: '逾期進行中待辦', status: 'doing', due_at: '2026-11-05', due_date: '2026-11-05' },
                { id: 202, content: '今日進行中待辦', status: 'doing', due_at: '2026-11-06', due_date: '2026-11-06' },
                { id: 203, content: '今日待辦', status: 'open', due_at: '2026-11-06', due_date: '2026-11-06' },
                { id: 204, content: '奇怪日期的待辦', status: 'open', due_at: '下週二下午', due_date: null }
              ]
            })
          });
        }
        calls.push({ path: '/api/todos', method: route.request().method(), body: route.request().postDataJSON() });
        return route.fulfill({ contentType: 'application/json', body: '{"ok":true,"id":301}' });
      });

      await page.goto('http://telebrain.test/?view=overview');

      const overdueCol = page.locator('#overview-col-overdue');
      await overdueCol.waitFor({ state: 'visible' });
      assert(await overdueCol.isVisible(), 'overdue column is visible on today');
      const overdueRow = overdueCol.locator('.todo-row[data-id="201"]');
      assert(await overdueRow.isVisible());
      assert.match(await overdueRow.textContent(), /◐/);
      assert.match(await overdueRow.textContent(), /逾期進行中待辦/);

      const dayCol = page.locator('#overview-col-day');
      const row202 = dayCol.locator('.todo-row[data-id="202"]');
      assert.match(await row202.textContent(), /◐/);
      assert.match(await row202.textContent(), /今日進行中待辦/);

      const undatedCol = page.locator('#overview-col-undated');
      const undatedToggle = page.locator('#overview-undated-toggle');
      assert.equal(await undatedToggle.getAttribute('aria-expanded'), 'false');
      await undatedToggle.click();
      assert.equal(await undatedToggle.getAttribute('aria-expanded'), 'true');
      const row204 = undatedCol.locator('.todo-row[data-id="204"]');
      assert(await row204.isVisible());
      assert.match(await row204.textContent(), /下週二下午/);

      const inlineInput = page.locator('#overview-inline-add');
      await inlineInput.fill('測試頁內 Enter 新增');
      await inlineInput.press('Enter');
      await page.waitForFunction(() => document.getElementById('overview-inline-add').value === '');
      assert.deepEqual(calls.at(-1), {
        path: '/api/todos',
        method: 'POST',
        body: { content: '測試頁內 Enter 新增', due_at: '2026-11-06' }
      });

      const wedBtn = page.locator('#overview-week-days button[data-date="2026-11-04"]');
      await wedBtn.click();
      assert(!await overdueCol.isVisible(), 'overdue column is hidden when not viewing today');

      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('overview displays setup reason banner at top when mode is setup with reason', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await context.route('**/api/status', route => {
        return route.fulfill({
          contentType: 'application/json',
          body: JSON.stringify({
            ok: true,
            mode: 'setup',
            reason: '資料庫升級中需要設定',
            version: '0.9.3',
            uptime_seconds: 120,
            settings_pending_apply: false
          })
        });
      });

      await page.goto('http://telebrain.test/?view=overview');
      const banner = page.locator('#status-reason-banner');
      await banner.waitFor({ state: 'visible' });
      assert.match(await banner.textContent(), /資料庫升級中需要設定/);
      assert.equal(await page.locator('.overview-status').count(), 0, 'overview-status is removed');

      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('calendar displays status bars for open, doing, done, overdue, schedules, and legend', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await context.route('**/api/calendar**', async route => {
        return route.fulfill({
          contentType: 'application/json',
          body: JSON.stringify({
            ok: true,
            today: '2026-11-06',
            skipped_schedules: 0,
            items: [
              { kind: 'todo', id: 11, title: '未開始任務', content: '未開始任務', status: 'open', date: '2026-11-06' },
              { kind: 'todo', id: 12, title: '進行中任務', content: '進行中任務', status: 'doing', date: '2026-11-06' },
              { kind: 'todo', id: 13, title: '已完成任務', content: '已完成任務', status: 'done', date: '2026-11-06' },
              { kind: 'todo', id: 14, title: '第四項待辦', content: '第四項待辦', status: 'open', date: '2026-11-06' },
              { kind: 'todo', id: 15, title: '逾期待辦', content: '逾期待辦', status: 'open', date: '2026-11-05' },
              { kind: 'schedule', id: 1, title: '每日提醒', time: '09:00', date: '2026-11-06' }
            ]
          })
        });
      });

      await page.goto('http://telebrain.test/?view=calendar');

      const legend = page.locator('#calendar-legend');
      await legend.waitFor({ state: 'visible' });
      assert.match(await legend.textContent(), /○.*未開始/);
      assert.match(await legend.textContent(), /◐.*進行中/);
      assert.match(await legend.textContent(), /✓.*已完成/);
      assert.match(await legend.textContent(), /逾期/);
      assert.match(await legend.textContent(), /◷.*排程/);

      const cellToday = page.locator('#calendar-grid button[aria-label="2026-11-06"]');
      await cellToday.waitFor({ state: 'visible' });

      const bars = cellToday.locator('.cal-bar');
      assert.equal(await bars.count(), 3, 'displays max 3 bars');
      assert(await cellToday.locator('.cal-more').isVisible(), 'shows 還有 N 項');
      const visibleBars = await cellToday.locator('.cal-bar:not([hidden])').count();
      assert.equal(await cellToday.locator('.cal-more').textContent(), `還有 ${5 - visibleBars} 項`);

      const cellOverdue = page.locator('#calendar-grid button[aria-label="2026-11-05"]');
      const overdueBar = cellOverdue.locator('.cal-bar.overdue, .cal-bar[data-status="overdue"]');
      assert.equal(await overdueBar.count(), 1);
      assert.match(await cellOverdue.textContent(), /逾期待辦/);

      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('calendar status control cycles open doing done open, inline add posts, and schedule opens drawer', async () => {
      const { context, page, calls, errors } = await fixture(browser, { planning: true, schedules: true });
      await context.route('**/api/calendar**', async route => {
        return route.fulfill({
          contentType: 'application/json',
          body: JSON.stringify({
            ok: true,
            today: '2026-11-06',
            skipped_schedules: 0,
            items: [
              { kind: 'todo', id: 501, title: '可切換狀態待辦', content: '可切換狀態待辦', status: 'open', date: '2026-11-06' },
              { kind: 'schedule', id: 1, title: '每日晨會', time: '09:00', date: '2026-11-06' }
            ]
          })
        });
      });
      await context.route('**/api/todos', async route => {
        if (route.request().method() === 'GET') {
          return route.fulfill({
            contentType: 'application/json',
            body: JSON.stringify({
              ok: true,
              today: '2026-11-06',
              timezone: 'Asia/Taipei',
              todos: [
                { id: 501, content: '可切換狀態待辦', status: 'open', due_at: '2026-11-06', due_date: '2026-11-06' },
                { id: 502, content: '未排日期項目', status: 'open', due_at: null, due_date: null }
              ]
            })
          });
        }
        calls.push({ path: route.request().url().replace('http://telebrain.test', ''), method: route.request().method(), body: route.request().postDataJSON() });
        return route.fulfill({ contentType: 'application/json', body: '{"ok":true,"id":503}' });
      });

      await page.goto('http://telebrain.test/?view=calendar');

      const statusBtn = page.locator('#calendar-day-detail .todo-row[data-id="501"] .status-cycle-btn');
      await statusBtn.waitFor({ state: 'visible' });
      assert.match(await statusBtn.textContent(), /○.*未開始/);

      // Cycle 1: open -> doing
      await statusBtn.click();
      await page.waitForFunction(() => document.querySelector('#calendar-day-detail .todo-row[data-id="501"] .status-cycle-btn').textContent.includes('◐'));
      assert.deepEqual(calls.at(-1), {
        path: '/api/todos/501',
        method: 'PATCH',
        body: { status: 'doing' }
      });

      // Cycle 2: doing -> done
      await statusBtn.click();
      await page.waitForFunction(() => document.querySelector('#calendar-day-detail .todo-row[data-id="501"] .status-cycle-btn').textContent.includes('✓'));
      assert.deepEqual(calls.at(-1), {
        path: '/api/todos/501',
        method: 'PATCH',
        body: { status: 'done' }
      });

      // Cycle 3: done -> open
      await statusBtn.click();
      await page.waitForFunction(() => document.querySelector('#calendar-day-detail .todo-row[data-id="501"] .status-cycle-btn').textContent.includes('○'));
      assert.deepEqual(calls.at(-1), {
        path: '/api/todos/501',
        method: 'PATCH',
        body: { status: 'open' }
      });

      // Test failure preserves status
      await context.route('**/api/todos/501', route => {
        return route.fulfill({ status: 500, contentType: 'application/json', body: '{"ok":false,"error":"狀態變更失敗"}' });
      });
      await statusBtn.click();
      const err = page.locator('#calendar-error');
      await err.waitFor({ state: 'visible' });
      assert.match(await err.textContent(), /狀態變更失敗/);
      assert.match(await statusBtn.textContent(), /○.*未開始/);
      await context.unroute('**/api/todos/501');

      // Test inline add on calendar
      const inlineAdd = page.locator('#calendar-inline-add');
      await inlineAdd.fill('行事曆頁內待辦');
      await inlineAdd.press('Enter');
      await page.waitForFunction(() => document.getElementById('calendar-inline-add').value === '');
      assert.deepEqual(calls.at(-1), {
        path: '/api/todos',
        method: 'POST',
        body: { content: '行事曆頁內待辦', due_at: '2026-11-06' }
      });

      // Test clicking schedule opens drawer
      const schBtn = page.locator('#calendar-day-detail .schedule-row, #calendar-day-detail button:has-text("開啟"), #calendar-day-detail button:has-text("詳情")').first();
      await schBtn.click();
      await page.waitForFunction(() => !document.getElementById('schedule-drawer').hidden);

      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('planning keeps a large calendar beside independently scrolling day items', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      for (const [width, height] of [[1440, 900], [1024, 768], [1440, 600], [390, 844], [780, 600]]) {
        await page.setViewportSize({ width, height });
        for (const tool of ['calendar']) {
          await page.locator(`[data-tool="${tool}"]`).click();
          const grid = page.locator('#calendar-grid');
          const list = page.locator('#calendar-day-detail');
          await page.waitForFunction(() => document.getElementById('calendar-grid').querySelectorAll('.cal-cell').length === 42);
          const calendar = await grid.boundingBox();
          const items = await list.boundingBox();
          assert(calendar.height >= 6 * 44, 'date cells must remain usable');
          if (width >= 960) {
            assert(items.x >= calendar.x + calendar.width, 'day items must be right of calendar');
            if (height >= 768) assert(calendar.y + calendar.height <= height, 'all weeks must fit in viewport: ' + JSON.stringify({ tool, width, height, calendar }));
            const pane = list.locator('xpath=..');
            assert(await pane.evaluate(e => e.scrollHeight > e.clientHeight), 'long day list must scroll independently');
            await pane.evaluate(e => { e.scrollTop = e.scrollHeight; });
            assert.equal((await grid.boundingBox()).y, calendar.y, 'scrolling items must leave calendar in place');
            await pane.evaluate(e => { e.scrollTop = 0; });
          } else assert(items.y >= calendar.y + calendar.height, 'narrow layout must put items below calendar');
          assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'no document overflow');
          await page.screenshot({ path: path.join(output, `planning-${tool}-${width}x${height}.png`) });
        }
      }
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('page actions do not show add todo control and quick add defaults to selected date', async () => {
      const { context, page, calls } = await fixture(browser, { planning: true });
      for (const tool of ['overview', 'calendar']) {
        await page.goto(`http://telebrain.test/?view=${tool}`);
        assert.equal(await page.locator('#add-todo-action').count(), 0, 'add-todo-action is not in document');
        assert.equal(await page.locator(`#${tool}-add-todo`).count(), 0, `${tool}-add-todo form is not in document`);
        assert(!await page.locator('#page-actions').isVisible(), 'page actions hidden on overview and calendar');

        const testDate = tool === 'overview' ? '2026-11-04' : '2026-11-10';
        const dateRoot = tool === 'overview' ? '#overview-week-days' : '#calendar-grid';
        await page.locator(`${dateRoot} [aria-label="${testDate}"]`).click();
        await page.locator('#quick-add-btn').click();
        assert(await page.locator('#quick-add-card').isVisible());
        const selectedDateOption = page.locator('#qa-dates button.selected');
        assert.equal(await selectedDateOption.getAttribute('data-date'), testDate);
        await page.locator('#qa-cancel').click();
      }
      assert.equal(await page.locator('#calendar-undated-group').evaluate(e => e.open), false);
      assert.match(await page.locator('#calendar-undated-group summary').textContent(), /1/);
      await context.close();
    });

    await check('planning submits the selected date and keeps keyboard access to undated items', async () => {
      const { context, page, calls, errors } = await fixture(browser, { planning: true });
      await page.setViewportSize({ width: 390, height: 844 });
      for (const tool of ['overview', 'calendar']) {
        await page.goto(`http://telebrain.test/?view=${tool}`);
        const testDate = tool === 'overview' ? '2026-11-04' : '2026-11-10';
        const gridSel = tool === 'overview' ? '#overview-week-days' : '#calendar-grid';
        await page.locator(`${gridSel} [aria-label="${testDate}"]`).click();
        await page.locator('#quick-add-btn').click();
        await page.locator('#qa-content').fill('新增日期測試');
        await page.locator('#qa-submit').click();
        await page.waitForFunction(() => !document.getElementById('quick-add-card') || document.getElementById('quick-add-card').hidden);
        assert.deepEqual(calls.at(-1).body, { content: '新增日期測試', due_at: testDate });
      }
      const undated = page.locator('#calendar-undated-group summary');
      await undated.focus();
      await page.keyboard.press('Enter');
      assert(await page.locator('#calendar-undated .todo-row').isVisible());
      await page.locator('#calendar-undated .todo-row').scrollIntoViewIfNeeded();
      assert(await page.locator('#calendar-undated .todo-row').evaluate(e => e.getBoundingClientRect().bottom <= innerHeight + 1), 'undated item must fit after scrolling: ' + JSON.stringify(await page.locator('#calendar-undated .todo-row').boundingBox()));
      await page.screenshot({ path: path.join(output, 'planning-calendar-mobile-details.png') });
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('quick add todo supports keyboard navigation, four date options, and preserves input on failure', async () => {
      const { context, page, calls, errors } = await fixture(browser, { planning: true });
      for (const tool of ['overview', 'calendar']) {
        await page.goto(`http://telebrain.test/?view=${tool}`);
        const btn = page.locator('#quick-add-btn');
        const card = page.locator('#quick-add-card');
        const textarea = page.locator('#qa-content');
        const submitBtn = page.locator('#qa-submit');

        assert(await btn.isVisible(), `quick add button is visible in ${tool}`);
        assert(!await card.isVisible(), `quick add card initially hidden in ${tool}`);

        await btn.click();
        assert(await card.isVisible(), `card opens on click in ${tool}`);
        assert(await textarea.evaluate(e => e === document.activeElement), 'content textarea focused');

        await textarea.fill('買貓砂');
        await page.keyboard.down('Shift');
        await page.keyboard.press('Enter');
        await page.keyboard.up('Shift');
        assert.equal(await textarea.inputValue(), '買貓砂\n');
        assert(!calls.some(c => c.url === '/api/todos' && c.method === 'POST'), 'shift+enter does not submit');

        await page.keyboard.press('Escape');
        assert(!await card.isVisible(), 'escape closes card');
        await btn.click();
        assert.equal(await textarea.inputValue(), '買貓砂\n', 'draft is preserved across close');

        const dateRadios = page.locator('#qa-dates button');
        const radioTexts = await dateRadios.allTextContents();
        assert(radioTexts.includes('今天'), 'has today option');
        assert(radioTexts.includes('明天'), 'has tomorrow option');
        const selectedRadio = page.locator('#qa-dates button[aria-checked="true"]');
        assert((await selectedRadio.textContent()).includes('11/06') || (await selectedRadio.textContent()).includes('2026-11-06') || (await selectedRadio.textContent()).includes('今天'), 'today or selected day is chosen');

        await context.route('**/api/todos', route => {
          if (route.request().method() === 'POST') {
            return route.fulfill({ status: 400, contentType: 'application/json', body: '{"ok":false,"error":"新增待辦失敗測試"}' });
          }
          return route.continue();
        });
        await textarea.fill('這筆會失敗');
        await submitBtn.click();
        await page.locator('#qa-error').waitFor({ state: 'visible' });
        assert.equal(await page.locator('#qa-error').textContent(), '新增待辦失敗測試');
        assert(await card.isVisible(), 'card stays open on failure');

        await context.unroute('**/api/todos');
      }
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('undoable todo actions show toast for 6 seconds, restore doing on undo, and report failure', async () => {
      const { context, page, calls, errors } = await fixture(browser, { planning: true });
      await context.route('**/api/todos', async route => {
        if (route.request().method() === 'GET') {
          return route.fulfill({
            contentType: 'application/json',
            body: JSON.stringify({
              ok: true,
              today: '2026-11-06',
              timezone: 'Asia/Taipei',
              todos: [
                { id: 101, content: '進行中任務', status: 'doing', due_at: '2026-11-06', due_date: '2026-11-06' },
                { id: 102, content: '第二筆待辦', status: 'open', due_at: '2026-11-06', due_date: '2026-11-06' }
              ]
            })
          });
        }
        calls.push({ path: '/api/todos', method: route.request().method(), body: route.request().postDataJSON() });
        return route.fulfill({ contentType: 'application/json', body: '{"ok":true,"id":301}' });
      });

      await page.goto('http://telebrain.test/?view=overview');
      const toast = page.locator('#todo-toast');
      const toastText = page.locator('#todo-toast-text');
      const undoBtn = page.locator('#todo-toast-undo');

      assert(!await toast.isVisible(), 'toast initially hidden');

      const completeBtn = page.locator('#view-overview .todo-row[data-id="101"] input[type="checkbox"]');
      await completeBtn.click();
      await toast.waitFor({ state: 'visible' });

      assert(await toast.isVisible(), 'toast appears after completing');
      assert.equal(await toastText.textContent(), '已完成「進行中任務」');
      assert(await undoBtn.isVisible(), 'undo button is visible');

      await undoBtn.click();
      await toast.waitFor({ state: 'hidden' });
      assert.deepEqual(calls.at(-1), {
        path: '/api/todos/101',
        method: 'PATCH',
        body: { status: 'doing' }
      });
      assert(!await toast.isVisible(), 'toast closes after successful undo');

      await completeBtn.click();
      await toast.waitFor({ state: 'visible' });
      assert(await toast.isVisible());

      await context.route('**/api/todos/101', route => {
        return route.fulfill({ status: 500, contentType: 'application/json', body: '{"ok":false,"error":"伺服器錯誤"}' });
      });

      await undoBtn.click();
      await page.waitForFunction(() => document.getElementById('todo-toast').classList.contains('is-error'));
      assert(await toast.isVisible(), 'toast remains visible on undo error');
      assert(await toast.evaluate(e => e.classList.contains('is-error') || e.textContent.includes('伺服器錯誤')), 'shows error on failure');

      await context.unroute('**/api/todos/101');
      const cancelRowBtn = page.locator('#view-overview .todo-row[data-id="102"] button', { hasText: '取消' });
      await page.clock.install();
      await page.clock.pauseAt(new Date());
      await cancelRowBtn.click();
      await toast.waitFor({ state: 'visible' });
      await page.waitForFunction(() => document.getElementById('todo-toast-text').textContent === '已取消「第二筆待辦」');
      assert(await toast.isVisible(), 'toast shows on cancel');
      await page.clock.runFor(5000);
      assert(await toast.isVisible(), 'toast remains visible at ~5s');
      await page.clock.runFor(2000);
      assert(!await toast.isVisible(), 'toast auto-hides after ~6s');

      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('overview todo row at 390 width keeps checkbox and title on the same line with checkbox on left', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await context.route('**/api/todos', route => {
        if (route.request().method() === 'GET') {
          return route.fulfill({
            contentType: 'application/json',
            body: JSON.stringify({
              ok: true,
              today: '2026-11-06',
              timezone: 'Asia/Taipei',
              todos: [
                { id: 201, content: '逾期待辦任務測試標題', status: 'open', due_at: '2026-11-05', due_date: '2026-11-05' },
                { id: 202, content: '今天待辦任務測試標題', status: 'open', due_at: '2026-11-06', due_date: '2026-11-06' }
              ]
            })
          });
        }
        return route.continue();
      });
      await page.setViewportSize({ width: 390, height: 844 });
      await page.goto('http://telebrain.test/?view=overview');

      const row = page.locator('#overview-col-day .todo-row[data-id="202"]');
      await row.waitFor({ state: 'visible' });
      const cb = row.locator('.todo-checkbox');
      const title = row.locator('.todo-content');

      const cbBox = await cb.boundingBox();
      const titleBox = await title.boundingBox();
      assert(cbBox && titleBox, 'checkbox and title bounding boxes must exist');
      assert(cbBox.x < titleBox.x, `checkbox (x=${cbBox.x}) must be to the left of title (x=${titleBox.x})`);
      assert(Math.abs(cbBox.y - titleBox.y) < 12, `checkbox (y=${cbBox.y}) and title (y=${titleBox.y}) top must be close (diff=${Math.abs(cbBox.y - titleBox.y)})`);

      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('cancel button transition is disabled under prefers-reduced-motion: reduce', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await page.emulateMedia({ reducedMotion: 'reduce' });
      await page.goto('http://telebrain.test/?view=overview');
      await page.locator('#overview-col-day .todo-row').first().waitFor({ state: 'visible' });
      const cancelBtn = page.locator('.todo-cancel-btn').first();
      const duration = await cancelBtn.evaluate(el => window.getComputedStyle(el).transitionDuration);
      assert(duration === '0s', `cancel button transition duration should be 0s with reduced motion, got ${duration}`);
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('overview page description states what to do today without mentioning runtime status', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await page.goto('http://telebrain.test/?view=overview');
      const desc = await page.locator('#view-overview .page-description').textContent();
      assert.equal(desc.trim(), '今天要做什麼。');
      assert(!desc.includes('運行狀態'), 'must not mention runtime status');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('overview undated column shows undated with arrow and count, and undatedPeek when collapsed', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await context.route('**/api/todos', route => {
        if (route.request().method() === 'GET') {
          return route.fulfill({
            contentType: 'application/json',
            body: JSON.stringify({
              ok: true,
              today: '2026-11-06',
              timezone: 'Asia/Taipei',
              todos: [
                { id: 201, content: '未排待辦一', status: 'open', due_at: null, due_date: null },
                { id: 202, content: '未排待辦二', status: 'open', due_at: null, due_date: null },
                { id: 203, content: '未排待辦三', status: 'open', due_at: null, due_date: null },
                { id: 204, content: '未排待辦四', status: 'open', due_at: null, due_date: null }
              ]
            })
          });
        }
        return route.continue();
      });
      await page.goto('http://telebrain.test/?view=overview');
      const toggle = page.locator('#overview-undated-toggle');
      await toggle.waitFor({ state: 'visible' });
      const toggleText = await toggle.textContent();
      assert(!toggleText.includes('·'), `toggle should not format as '0 · ▸', got ${toggleText}`);
      assert.match(toggleText, /未排日期\s*▸/);
      const count = page.locator('#overview-undated-count');
      assert.equal((await count.textContent()).trim(), '4');

      const peek = page.locator('#overview-undated-preview');
      assert(await peek.isVisible(), 'undatedPeek must be visible when collapsed');
      assert.equal(await peek.textContent(), '未排待辦一、未排待辦二、未排待辦三…');

      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('overview and calendar have scroll padding at 390 width so content scrolls clear of quick add button', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await page.setViewportSize({ width: 390, height: 844 });
      for (const view of ['overview', 'calendar']) {
        await page.goto(`http://telebrain.test/?view=${view}`);
        const container = page.locator(`#view-${view}`);
        await container.waitFor({ state: 'visible' });
        const paddingBottom = await container.evaluate(el => parseInt(window.getComputedStyle(el).paddingBottom, 10));
        assert(paddingBottom >= 80, `view-${view} padding-bottom at 390px should be >= 80px, got ${paddingBottom}px`);
      }
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('calendar grid 6th week fits within 1440x900 viewport without cut off', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      await page.setViewportSize({ width: 1440, height: 900 });
      await page.goto('http://telebrain.test/?view=calendar');
      await page.locator('#calendar-grid .cal-cell').first().waitFor({ state: 'visible' });

      const lastCell = page.locator('#calendar-grid .cal-cell').last();
      const lastCellBox = await lastCell.boundingBox();
      assert(lastCellBox, 'last calendar cell bounding box must exist');
      const cellBottom = lastCellBox.y + lastCellBox.height;
      assert(cellBottom <= 900, `calendar 6th week cell bottom (${cellBottom}) must be inside 1440x900 viewport (<= 900)`);

      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('shell restores URL sections, legacy views and first-run routing', async () => {
      const { context, page, errors } = await fixture(browser);
      const rows = [
        ['/', 'overview', null], ['/settings', 'settings', 'chat'],
        ['/?view=status', 'overview', null], ['/?view=logs', 'settings', 'logs'],
        ['/?view=memory', 'data', 'memory'], ['/?view=project', 'data', 'project'],
        ['/?view=session', 'data', 'session'], ['/?view=template', 'schedule', null],
        ['/?view=data&section=nope', 'data', 'memory'], ['/?view=nope', 'overview', null],
        ['/settings?section=whitelist', 'settings', 'whitelist'],
        ['/settings?view=nope', 'settings', 'chat'],
      ];
      for (const [url, tool, section] of rows) {
        await page.goto('http://telebrain.test' + url);
        await page.waitForFunction(() => document.getElementById('f-chat.token').value === 'fixture-token');
        assert(await page.locator(`[data-tool-panel="${tool}"]`).isVisible(), url);
        assert.equal(new URL(page.url()).searchParams.get('view'), tool);
        assert.equal(new URL(page.url()).searchParams.get('section'), section);
        if (section) assert(await page.locator(`[data-${tool === 'data' ? 'data' : 'section'}-panel="${section}"]`).isVisible());
      }
      await page.locator('#brain-indicator').click();
      assert(await page.locator('[data-section-panel="brain"]').isVisible());
      await page.reload();
      await page.waitForFunction(() => document.getElementById('f-chat.token').value === 'fixture-token');
      assert(await page.locator('[data-section-panel="brain"]').isVisible());
      const historyLength = await page.evaluate(() => history.length);
      await page.locator('[data-tool="data"]').click();
      await page.locator('[data-data-section="project"]').click();
      assert.equal(await page.evaluate(() => history.length), historyLength);
      assert.deepEqual(errors, []);
      await context.close();
      const first = await fixture(browser, { firstRun: true });
      await first.page.goto('http://telebrain.test/');
      await first.page.waitForSelector('#view-settings.simple-setup');
      assert(await first.page.locator('#simple-setup').isVisible());
      await first.page.goto('http://telebrain.test/?view=schedule');
      await first.page.waitForSelector('#view-schedule:visible');
      await first.context.close();
    });

    await check('brain settings distinguish current session from editable defaults', async () => {
      const { context, page, calls, errors } = await fixture(browser);
      await page.locator('#brain-indicator').click();
      assert.equal(await page.locator('#brain-current').count(), 1);
      assert.equal(await page.locator('label[for="f-brain.agent"]').innerText(), '預設 Agent');
      await page.waitForFunction(() => document.getElementById('brain-current').textContent === 'cursor / cursor-model');
      assert.equal(await page.locator('[id="f-brain.agent"]').inputValue(), 'claude-code');
      assert.equal(await page.evaluate(() => settingsDirty()), false);
      let snapshot = { ok: true, agent: 'kiro', model: null, source: 'session' };
      let fail = false;
      await context.route('**/api/brain', route => fail ? route.abort() : route.fulfill({
        contentType: 'application/json', body: JSON.stringify(snapshot),
      }));
      await page.waitForFunction(() => document.getElementById('brain-current').textContent === 'kiro / 預設模型');
      assert.equal(await page.evaluate(() => settingsDirty()), false);
      await modifyField(page, '[id="f-brain.agent"]', 'local-choice');
      snapshot = { ok: true, agent: 'cursor', model: 'next-model', source: 'session' };
      await page.waitForFunction(() => document.getElementById('brain-current').textContent === 'cursor / next-model');
      assert.equal(await page.locator('[id="f-brain.agent"]').inputValue(), 'local-choice');
      assert.equal(await page.evaluate(() => settingsDirty()), true);
      fail = true;
      await page.evaluate(() => refreshBrain());
      assert.equal(await page.locator('#brain-current').innerText(), '大腦未就緒');
      fail = false;
      snapshot = { ok: true, agent: null, model: null, source: null };
      await page.evaluate(() => refreshBrain());
      assert.equal(await page.locator('#brain-current').innerText(), '大腦未就緒');
      snapshot = { ok: true, agent: 'kiro', model: 'claude-haiku-5.5', source: 'session' };
      await page.evaluate(() => refreshBrain());
      assert.equal(await page.locator('#brain-current').innerText(), 'kiro / claude-haiku-5.5');
      await page.locator('#save').click();
      await page.waitForFunction(() => !document.getElementById('save').disabled);
      assert.equal(calls[0].body.brain.agent, 'local-choice');
      assert.equal(Object.hasOwn(calls[0].body.brain, 'current'), false);
      await page.setViewportSize({ width: 390, height: 844 });
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
      await page.screenshot({ path: path.join(output, 'brain-current-390.png'), fullPage: true });
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('shell polling recovers and logs stop on leaving their section', async () => {
      const { context, page, reads } = await fixture(browser);
      await page.locator('[data-tool="schedule"]').click();
      await page.waitForFunction(() => document.getElementById('brain-indicator').textContent.includes('cursor-model'));
      assert.match(await page.locator('#shell-status').innerText(), /運行中/);
      assert.equal(await page.locator('#save').isVisible(), false);
      await page.evaluate(() => {
        window.runtimeAnnouncements = 0;
        new MutationObserver(() => window.runtimeAnnouncements++)
          .observe(document.getElementById('shell-runtime'), { childList: true });
      });
      await page.waitForTimeout(3200);
      assert.equal(await page.evaluate(() => window.runtimeAnnouncements), 0);
      await context.route('**/api/status', route => route.fulfill({ status: 500, body: '{}' }));
      await context.route('**/api/brain', route => route.abort());
      await page.waitForFunction(() => document.getElementById('shell-runtime').textContent === '無法連線');
      assert.match(await page.locator('#brain-indicator').innerText(), /大腦未就緒/);
      assert(await page.locator('#view-schedule').isVisible());
      await context.unroute('**/api/status');
      await context.unroute('**/api/brain');
      await page.waitForFunction(() => document.getElementById('brain-indicator').textContent.includes('cursor-model'));
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="logs"]').click();
      await page.waitForFunction(() => document.getElementById('log-text').textContent === '');
      await page.waitForTimeout(100);
      assert(reads.includes('/api/logs'));
      await page.locator('[data-section="chat"]').click();
      const count = reads.filter(p => p === '/api/logs').length;
      await page.waitForTimeout(3200);
      assert.equal(reads.filter(p => p === '/api/logs').length, count);
      await context.close();
    });

    await check('settings remain usable at desktop, tablet and narrow widths', async () => {
      const { context, page, errors } = await fixture(browser);
      assert.equal(await page.locator('nav.tools [data-tool]').count(), 5);
      assert.equal(await page.locator('#save').isVisible(), false);
      assert.equal(await page.locator('#apply').isVisible(), false);
      for (const width of [1440, 1024, 390]) {
        await page.setViewportSize({ width, height: 800 });
        for (const selector of ['#brain-indicator', '#shell-status']) {
          const box = await page.locator(selector).boundingBox();
          assert(box.x >= 0 && box.x + box.width <= width + 1, `${selector} clipped at ${width}px`);
          assert(box.width >= 44, `${selector} unusably narrow at ${width}px`);
        }
        assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `horizontal overflow at ${width}`);
        await page.screenshot({ path: path.join(output, `settings-${width}.png`), fullPage: true });
      }
      await page.setViewportSize({ width: 1280, height: 800 });
      assert.deepEqual(await page.locator('nav.tools [data-tool]').evaluateAll(nodes => nodes.map(e => e.dataset.tool)), ['overview', 'calendar', 'schedule', 'data', 'settings']);
      assert.deepEqual(await page.locator('#view-settings [data-section]').evaluateAll(nodes => nodes.map(e => e.dataset.section)), ['chat', 'inbox', 'whitelist', 'brain', 'agents', 'models', 'system', 'logs']);
      for (const section of ['chat', 'inbox', 'whitelist', 'brain', 'agents', 'models', 'system', 'logs']) {
        await page.locator(`[data-section="${section}"]`).click();
        await page.waitForTimeout(100);
        const missing = await page.locator('input:visible,textarea:visible,select:visible').evaluateAll(nodes => nodes.filter(e => !e.labels?.length && !e.getAttribute('aria-label') && !e.getAttribute('aria-labelledby')).map(e => e.id));
        assert.deepEqual(missing, [], `unlabelled fields in ${section}`);
        await page.screenshot({ path: path.join(output, `${section}-1280.png`), fullPage: true });
      }
      for (const tool of ['project', 'memory', 'session', 'schedule']) {
        await page.locator(`[data-tool="${tool === 'schedule' ? 'schedule' : 'data'}"]`).click();
        if (tool !== 'schedule') await page.locator(`[data-data-section="${tool}"]`).click();
        await page.waitForTimeout(100);
        assert.match(await page.locator(`#view-${tool}`).innerText(), /尚無|還沒有|目前沒有/);
        assert.equal(await page.locator(`[data-tool="${tool === 'schedule' ? 'schedule' : 'data'}"]`).getAttribute('aria-current'), 'page');
      }
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="system"]').click();
      const before = await page.locator('.top-bar').boundingBox();
      await page.locator('#view-settings .main-body').evaluate(e => { e.scrollTop = e.scrollHeight; });
      assert.deepEqual(await page.locator('.top-bar').boundingBox(), before);
      assert.deepEqual(errors, []);
      await context.close();
    });
    if (process.argv.includes('--layout')) return;

    await check('first-run setup retains its simple form', async () => {
      const { context, page } = await fixture(browser, { firstRun: true });
      assert(await page.locator('#simple-setup').isVisible());
      assert.equal(await page.locator('#view-settings nav.side').isVisible(), false);
      assert(await page.locator('label[for="f-chat.token"]').isVisible(), 'chat.token label visible in first-run');
      assert(await page.locator('label[for="f-chat.admin_id"]').isVisible(), 'chat.admin_id label visible in first-run');
      assert(await page.locator('label[for="f-chat.group_id"]').isVisible(), 'chat.group_id label visible in first-run');
      assert.equal(await page.locator('#view-settings input:visible').count(), 3, 'first-run shows exactly three inputs');
      await page.locator('#advanced-settings').click();
      assert(await page.locator('#view-settings nav.side').isVisible());

      // Test Item 2: first run -> advanced -> brain -> edit agent -> cancel retains original value without dirty changes
      await page.locator('[data-section="brain"]').click();
      const agentInput = page.locator('[id="f-brain.agent"]');
      const agentRow = page.locator('.readfirst-row').filter({ has: agentInput });
      const origVal = await agentRow.locator('.readfirst-value').innerText();
      await agentRow.locator('.readfirst-edit').click();
      await agentInput.fill('temporary-agent');
      await agentRow.locator('.readfirst-cancel').click();
      assert.equal(await agentRow.locator('.readfirst-value').innerText(), origVal);
      assert(await page.locator('#settings-save-bar').isHidden(), 'save bar hidden after cancel');
      assert.equal(await page.locator('[data-section="brain"] .settings-badge').isHidden(), true);

      await context.close();
    });

    await check('brain shortcut preserves first-run home allowlist', async () => {
      const { context, page } = await fixture(browser, { firstRun: true });
      await page.locator('#brain-indicator').click();
      assert(await page.locator('[data-section-panel="brain"]').isVisible());
      assert.deepEqual(await page.evaluate(() => collect().chat.allowed), {
        '-456': { user_ids: [123], require_mention: false },
      });
      await modifyField(page, '[id="f-brain.agent"]', 'custom-agent');
      await page.locator('#save').click();
      await page.waitForFunction(() => !document.getElementById('save').disabled);
      assert.equal(await page.locator('[data-section="brain"] .settings-badge').innerText(), '待套用');
      assert.match(await page.locator('#settings-pending-text').innerText(), /重啟才會生效/);
      await context.close();
    });

    await check('populated model catalog has accessible toggles', async () => {
      const { context, page } = await fixture(browser, { models: true });
      await page.locator('[data-section="models"]').click();
      await page.waitForSelector('[data-toggle-model]');
      const missing = await page.locator('[data-toggle-model]').evaluateAll(nodes => nodes.filter(e => !e.labels?.length && !e.getAttribute('aria-label')).length);
      assert.equal(missing, 0);
      await context.close();
    });

    await check('programmatic defaults mark settings dirty and navigation preserves edits', async () => {
      const { context, page } = await fixture(browser);
      await page.locator('[data-section="brain"]').click();
      await page.locator('.readfirst-row').filter({ has: page.locator('[id="f-brain.briefing"]') }).locator('.readfirst-edit').click();
      await page.locator('#load-brain-briefing-default').click();
      assert.match(await page.locator('#settings-change-count').innerText(), /未儲存/);
      assert.equal(await page.locator('[data-section="brain"] .settings-badge').innerText(), '未儲存');
      await page.locator('[data-tool="overview"]').click();
      await page.locator('[data-tool="settings"]').click();
      assert(await page.locator('[data-section-panel="chat"]').isVisible());
      await page.locator('[data-section="brain"]').click();
      assert(await page.locator('[data-section-panel="brain"]').isVisible());
      assert.equal(await page.locator('[id="f-brain.briefing"]').inputValue(), '預設工作指示');
      await context.close();
    });

    await check('other tabs receive save notification without losing local edits', async () => {
      const { context, page } = await fixture(browser);
      const second = await context.newPage();
      await second.goto('http://telebrain.test/settings');
      await second.waitForFunction(() => document.getElementById('f-chat.token').value === 'fixture-token');
      await modifyField(second, '[id="f-chat.admin_id"]', '999');
      await modifyField(page, '[id="f-chat.admin_id"]', '124');
      await page.locator('#save').click();
      await second.waitForFunction(() => !document.getElementById('settings-conflict').hidden);
      assert.equal(await second.locator('[id="f-chat.admin_id"]').inputValue(), '999');
      await context.close();
    });

    await check('reload protects the form while waiting for configuration', async () => {
      const { context, page } = await fixture(browser);
      let release;
      const gate = new Promise(resolve => { release = resolve; });
      await context.route('http://telebrain.test/settings/api/config', async route => {
        await gate;
        return route.fulfill({ contentType: 'application/json', body: JSON.stringify({ config, source: 'store' }) });
      });
      await page.evaluate(() => { document.getElementById('settings-conflict').hidden = false; });
      await page.locator('#reload-settings').click();
      assert(await page.locator('#save').isDisabled());
      assert(await page.locator('#form').evaluate(e => e.inert));
      release();
      await page.waitForFunction(() => !document.getElementById('save').disabled);
      assert.equal(await page.locator('#form').evaluate(e => e.inert), false);
      await context.close();
    });

    await check('save, pending application, apply order and concurrent request guard', async () => {
      let release;
      const gate = new Promise(resolve => { release = resolve; });
      const { context, page, calls, errors } = await fixture(browser, { write: async (route, requests) => {
        if (requests.length === 1) await gate;
        return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
      } });
      await modifyField(page, '[id="f-chat.admin_id"]', '124');
      assert.match(await page.locator('#settings-change-count').innerText(), /未儲存/);
      assert.equal(await page.locator('[data-section="chat"] .settings-badge').innerText(), '未儲存');
      assert(await page.evaluate(() => { const e = new Event('beforeunload', { cancelable: true }); dispatchEvent(e); return e.defaultPrevented; }));
      await page.locator('#save').click();
      await page.waitForFunction(() => document.getElementById('save').disabled);
      assert(await page.locator('#apply').isDisabled());
      await modifyField(page, '[id="f-chat.admin_id"]', '125');
      release();
      await page.waitForFunction(() => !document.getElementById('save').disabled);
      assert.match(await page.locator('#settings-change-count').innerText(), /未儲存/);
      assert.equal(await page.locator('[data-section="chat"] .settings-badge').innerText(), '未儲存');
      assert.equal(calls.length, 1);
      assert.equal(calls[0].body.chat.admin_id, 124);
      await page.locator('#apply').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => !document.getElementById('apply').disabled);
      assert.deepEqual(calls.map(c => c.method), ['PUT', 'PUT', 'POST']);
      assert.equal(calls[1].body.chat.admin_id, 125);
      assert.equal(calls[2].path, '/settings/api/apply');
      assert(await page.locator('#reconnect-link').isVisible());
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('validation, network and apply errors preserve edits and recover controls', async () => {
      let failure = 'validation';
      const { context, page, calls, errors } = await fixture(browser, { pendingApply: true, write: route => {
        if (failure === 'network') return route.abort();
        if (failure === 'validation') return route.fulfill({ status: 422, contentType: 'application/json', body: '{"ok":false,"errors":[{"field":"chat.admin_id","message":"管理員 ID 無效"}]}' });
        if (route.request().url().endsWith('/apply')) return route.fulfill({ status: 500, contentType: 'application/json', body: '{"ok":false,"error":"套用測試失敗"}' });
        return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
      } });
      await modifyField(page, '[id="f-chat.admin_id"]', '124');
      await page.locator('#apply').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => !document.getElementById('apply').disabled);
      assert.equal(calls.length, 1);
      assert.equal(await page.locator('[id="f-chat.admin_id"]').getAttribute('aria-invalid'), 'true');
      failure = 'network';
      await page.locator('#save').click();
      await page.waitForFunction(() => !document.getElementById('save').disabled);
      assert.match(await page.locator('#banner').innerText(), /連線|網路|失敗/);
      assert.equal(await page.locator('[id="f-chat.admin_id"]').inputValue(), '124');
      failure = 'apply';
      await page.locator('#apply').click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForFunction(() => !document.getElementById('apply').disabled);
      assert.match(await page.locator('#banner').innerText(), /套用測試失敗/);
      assert.equal(await page.locator('[data-section="brain"] .settings-badge').innerText(), '待套用');
      assert.match(await page.locator('#settings-pending-text').innerText(), /重啟才會生效/);
      await page.locator('[data-tool="overview"]').click();
      assert.match(await page.locator('#shell-settings').innerText(), /待套用/);
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-tool="overview"]').click();
      await page.locator('[data-tool="settings"]').click();
      assert.equal(await page.locator('[id="f-chat.admin_id"]').inputValue(), '124');
      assert.deepEqual(errors, []);
      await context.close();
    });

    await check('schedule drawer contains keyboard focus and restores trigger', async () => {
      const { context, page } = await fixture(browser, { schedules: true });
      await page.locator('[data-tool="schedule"]').click();
      const trigger = page.getByRole('button', { name: '詳情', exact: true });
      await trigger.click();
      await page.waitForFunction(() => !document.getElementById('schedule-drawer').hidden);
      assert(await page.evaluate(() => document.getElementById('schedule-drawer').contains(document.activeElement)));
      for (const selector of ['nav.tools', '.top-bar', '#shell-status']) assert(await page.locator(selector).evaluate(e => e.inert));
      for (let i = 0; i < 15; i++) {
        await page.keyboard.press('Tab');
        assert(await page.evaluate(() => document.getElementById('schedule-drawer').contains(document.activeElement)));
      }
      await page.keyboard.press('Escape');
      assert(await trigger.evaluate(e => e === document.activeElement));
      await trigger.click();
      await page.waitForFunction(() => !document.getElementById('schedule-drawer').hidden);
      await page.locator('#schedule-drawer-save').click();
      await page.waitForFunction(() => document.getElementById('schedule-drawer').hidden);
      await page.waitForTimeout(100);
      assert(await trigger.evaluate(e => e === document.activeElement), 'Save must focus the refreshed detail control');
      await context.close();
    });

    await check('console status text contrast and status pills follow tokens', async () => {
      const { context, page } = await fixture(browser);
      await page.locator('[data-tool="settings"]').click();
      await modifyField(page, '[id="f-chat.admin_id"]', '9999');
      const badgeColor = await page.locator('[data-section="chat"] .settings-badge').evaluate(e => getComputedStyle(e).color);
      assert.equal(badgeColor, 'rgb(124, 45, 18)', 'unsaved badge text resolves to rgb(124, 45, 18)');

      await page.locator('#save').click();
      await page.waitForFunction(() => document.getElementById('shell-settings').textContent === '已儲存待套用');
      await page.waitForTimeout(150);
      await page.evaluate(() => {
        document.documentElement.style.setProperty('--pending-bg', 'rgb(240, 240, 240)');
      });
      await page.waitForTimeout(150);
      const pillBg = await page.locator('#shell-settings').evaluate(e => getComputedStyle(e).backgroundColor);
      assert.equal(pillBg, 'rgb(240, 240, 240)', 'status pill background follows --pending-bg override');
      await context.close();
    });

    await check('model selects in brain, agent rows and schedule drawer use monospace font', async () => {
      const { context, page } = await fixture(browser, { schedules: true });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('[data-section="brain"]').click();
      const brainFont = await page.locator('[id="f-brain.model"]').evaluate(e => getComputedStyle(e).fontFamily);
      assert.match(brainFont, /JetBrains Mono/, 'Brain model select resolves to monospace font');

      await page.locator('[data-section="agents"]').click();
      await page.locator('#add-agent').click();
      const agentFont = await page.locator('#agent-rows [data-f="model"]').first().evaluate(e => getComputedStyle(e).fontFamily);
      assert.match(agentFont, /JetBrains Mono/, 'Agent row model select resolves to monospace font');

      await page.locator('[data-tool="schedule"]').click();
      await page.getByRole('button', { name: '詳情', exact: true }).click();
      await page.waitForFunction(() => !document.getElementById('schedule-drawer').hidden);
      const scheduleFont = await page.locator('#schedule-drawer-agent-model').evaluate(e => getComputedStyle(e).fontFamily);
      assert.match(scheduleFont, /JetBrains Mono/, 'Schedule drawer model select resolves to monospace font');
      await context.close();
    });

    await check('scrolling respects reduced motion when adding todo', async () => {
      const { context: reduceContext, page: reducePage } = await fixture(browser, { reducedMotion: 'reduce' });
      await reducePage.locator('[data-tool="overview"]').click();
      await reducePage.evaluate(() => {
        window.scrollCalls = [];
        const orig = Element.prototype.scrollIntoView;
        Element.prototype.scrollIntoView = function(opts) {
          window.scrollCalls.push(opts);
          return orig.apply(this, arguments);
        };
      });
      await reducePage.locator('#quick-add-btn').click();
      const reduceCalls = await reducePage.evaluate(() => window.scrollCalls);
      assert.equal(reduceCalls.length, 1);
      assert.equal(reduceCalls[0].behavior, 'auto', 'reduced motion scroll behavior is auto');
      await reduceContext.close();

      const { context: defaultContext, page: defaultPage } = await fixture(browser, { reducedMotion: 'no-preference' });
      await defaultPage.locator('[data-tool="overview"]').click();
      await defaultPage.evaluate(() => {
        window.scrollCalls = [];
        const orig = Element.prototype.scrollIntoView;
        Element.prototype.scrollIntoView = function(opts) {
          window.scrollCalls.push(opts);
          return orig.apply(this, arguments);
        };
      });
      await defaultPage.locator('#quick-add-btn').click();
      const defaultCalls = await defaultPage.evaluate(() => window.scrollCalls);
      assert.equal(defaultCalls.length, 1);
      assert.equal(defaultCalls[0].behavior, 'smooth', 'no-preference scroll behavior is smooth');
      await defaultContext.close();
    });

    await check('thread_ids [null] survives save unchanged and displays null', async () => {
      const allowedConfig = {
        ...config,
        chat: {
          ...config.chat,
          allowed: {
            '-456': { label: '工作群', user_ids: [123], thread_ids: [null] },
          },
        },
      };
      const { context, page, calls } = await fixture(browser, { config: allowedConfig });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('#allowed-rows .edit-row').first().click();
      const threadsInput = page.locator('#allowed-rows [data-f="threads"]').first();
      assert.equal(await threadsInput.inputValue(), 'null', 'thread_ids [null] displays as null');

      const labelInput = page.locator('#allowed-rows [data-f="label"]').first();
      await labelInput.fill('工作群-編輯');
      await page.locator('#save').click();
      await page.waitForFunction(() => document.getElementById('shell-settings').textContent === '已儲存待套用');
      const lastSave = calls.find(c => c.path === '/settings/api/config');
      assert.deepEqual(lastSave?.body?.chat?.allowed?.['-456']?.thread_ids, [null], 'thread_ids [null] preserved on save');
      await context.close();
    });

    await check('removing allowlist row immediately marks settings dirty', async () => {
      const allowedConfig = {
        ...config,
        chat: {
          ...config.chat,
          allowed: {
            '-456': { label: '工作群', user_ids: [123], thread_ids: [null] },
          },
        },
      };
      const { context, page } = await fixture(browser, { config: allowedConfig });
      await page.locator('[data-tool="settings"]').click();
      assert(await page.locator('#settings-save-bar').isHidden());
      assert(await page.locator('[data-section="chat"] .settings-badge').isHidden());
      assert(await page.locator('#shell-settings').isHidden());

      await page.locator('#allowed-rows .remove-row').first().click();
      await page.locator('#confirm-settings-apply').click();
      await page.waitForTimeout(100);
      assert.match(await page.locator('#settings-change-count').innerText(), /未儲存/);
      assert.equal(await page.locator('[data-section="chat"] .settings-badge').innerText(), '未儲存');
      assert.equal(await page.locator('#shell-settings').innerText(), '有未儲存變更');
      assert(await page.locator('#shell-settings').isVisible());
      await context.close();
    });

    await check('parseThreadList strictly parses literal null and retains invalid segments', async () => {
      const allowedConfig = {
        ...config,
        chat: {
          ...config.chat,
          allowed: {
            '-456': { label: '工作群', user_ids: [123], thread_ids: [null] },
          },
        },
      };
      const { context, page } = await fixture(browser, { config: allowedConfig, pendingApply: true });
      await page.locator('[data-tool="settings"]').click();

      const results = await page.evaluate(() => {
        return [
          { input: '', actual: parseThreadList('') },
          { input: '   ', actual: parseThreadList('   ') },
          { input: 'null', actual: parseThreadList('null') },
          { input: 'null, 42', actual: parseThreadList('null, 42') },
          { input: '34,', actual: parseThreadList('34,') },
          { input: '12a, 34', actual: parseThreadList('12a, 34') },
          { input: '1.5', actual: parseThreadList('1.5') },
          { input: 'NULL', actual: parseThreadList('NULL') },
          { input: ',', actual: parseThreadList(',') },
        ];
      });

      assert.deepEqual(results[0].actual, null);
      assert.deepEqual(results[1].actual, null);
      assert.deepEqual(results[2].actual, [null]);
      assert.deepEqual(results[3].actual, [null, 42]);
      assert.deepEqual(results[4].actual, [34], '34, should produce [34]');
      assert.deepEqual(results[5].actual, ['12a', 34], '12a, 34 should produce ["12a", 34]');
      assert.deepEqual(results[6].actual, ['1.5'], '1.5 should produce ["1.5"]');
      assert.deepEqual(results[7].actual, ['NULL'], 'NULL should produce ["NULL"]');
      assert.deepEqual(results[8].actual, [], ', should produce []');

      await page.locator('#allowed-rows .edit-row').first().click();
      const threadsInput = page.locator('#allowed-rows [data-f="threads"]').first();
      await threadsInput.fill('12a, 34');
      const isDirty = await page.evaluate(() => settingsDirty());
      assert.equal(isDirty, true, 'settingsDirty() is true when invalid segment is entered');

      await context.close();
    });

    await check('invalid topic text blocks saving and applying, marks field, and allows correction', async () => {
      const allowedConfig = {
        ...config,
        chat: {
          ...config.chat,
          allowed: {
            '-456': { label: '工作群', user_ids: [123], thread_ids: [null] },
          },
        },
      };
      const { context, page, calls } = await fixture(browser, { config: allowedConfig, pendingApply: true });
      await page.locator('[data-tool="settings"]').click();
      await page.locator('#allowed-rows .edit-row').first().click();
      const threadsInput = page.locator('#allowed-rows [data-f="threads"]').first();

      // Enter invalid topic text
      await threadsInput.fill('12a, 34');

      // Test Save
      await page.locator('#save').click();
      await page.waitForTimeout(100);

      // Verify no PUT was sent
      const saveCalls = calls.filter(c => c.path === '/settings/api/config');
      assert.equal(saveCalls.length, 0, 'No PUT request sent when topic list is invalid on Save');

      // Verify aria-invalid, error message, focus, entered text retained
      assert.equal(await threadsInput.getAttribute('aria-invalid'), 'true');
      const errorMsg = page.locator('.validation-error');
      assert.equal(await errorMsg.count(), 1);
      assert.equal(await errorMsg.first().innerText(), '話題 ID 只能是整數或 null，以逗號分隔');
      assert(await threadsInput.evaluate(e => e === document.activeElement), 'Invalid input should have focus');
      assert.equal(await threadsInput.inputValue(), '12a, 34', 'Entered text retained');

      // Test Apply with another section active
      await page.locator('[data-section="brain"]').click();
      assert(await page.locator('[data-section-panel="brain"]').isVisible());

      await page.locator('#apply').click();
      await page.waitForTimeout(100);

      // Verify chat section is shown and no apply request sent
      assert(await page.locator('[data-section-panel="chat"]').isVisible(), 'Chat section should be made visible');
      const applyCalls = calls.filter(c => c.path === '/settings/api/apply');
      assert.equal(applyCalls.length, 0, 'No Apply request sent when topic list is invalid on Apply');
      assert.equal(calls.filter(c => c.path === '/settings/api/config').length, 0, 'No PUT request sent on Apply');
      assert(await threadsInput.evaluate(e => e === document.activeElement), 'Invalid input receives focus on Apply');

      // Correct the input to '34,'
      await threadsInput.fill('34,');
      await page.locator('#save').click();
      await page.waitForFunction(() => document.getElementById('shell-settings').textContent === '已儲存待套用');

      const afterCorrectSave = calls.find(c => c.path === '/settings/api/config');
      assert.deepEqual(afterCorrectSave?.body?.chat?.allowed?.['-456']?.thread_ids, [34], 'Corrected 34, saves as [34]');
      assert.equal(await threadsInput.getAttribute('aria-invalid'), null, 'aria-invalid cleared after save');
      assert.equal(await page.locator('.validation-error').count(), 0, 'Validation error cleared');

      await context.close();
    });
  } finally {
    await browser.close();
    console.log(`Screenshots: ${output}`);
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
