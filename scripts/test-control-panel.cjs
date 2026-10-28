const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');

const source = fs.readFileSync(path.join(__dirname, '../src/settings/page.html'), 'utf8');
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
  const context = await browser.newContext({ viewport: { width: 1280, height: 800 } });
  const page = await context.newPage();
  const calls = [];
  const errors = [];
  page.on('pageerror', e => errors.push(e.message));
  await context.route('http://telebrain.test/**', async route => {
    const request = route.request();
    const url = new URL(request.url());
    if (url.pathname === '/settings') {
      return route.fulfill({ contentType: 'text/html', body: source });
    }
    if (request.method() !== 'GET') {
      calls.push({ path: url.pathname, method: request.method(), body: request.postDataJSON() });
      if (options.write) return options.write(route, calls);
      return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
    }
    let body = { ok: true };
    if (url.pathname === '/settings/api/config') body = { config, source: options.firstRun ? 'template' : 'store', defaults: { brain_briefing: '預設工作指示' } };
    if (url.pathname === '/api/status') body = { ok: true, mode: 'running', version: 'review fixture', uptime_seconds: 3600 };
    if (url.pathname === '/api/projects') body.projects = [];
    if (url.pathname === '/api/memories') body.memories = [];
    if (url.pathname === '/api/sessions') body.sessions = [];
    if (url.pathname === '/api/schedules') body.schedules = options.schedules ? [schedule] : [];
    if (url.pathname === '/api/schedules/1') body.schedule = schedule;
    if (url.pathname === '/api/schedule-templates') body.templates = [];
    if (url.pathname === '/api/models') body.models = options.models ? [{ id: 'fixture-model', label: '測試模型', source: 'fixture', enabled: true }] : [];
    await route.fulfill({ contentType: 'application/json', body: JSON.stringify(body) });
  });
  await page.goto('http://telebrain.test/settings');
  await page.waitForFunction(() => document.getElementById('f-chat.token').value === 'fixture-token');
  await page.waitForTimeout(100);
  return { context, page, calls, errors };
}

async function check(name, body) {
  await body();
  console.log(`PASS ${name}`);
}

(async () => {
  const browser = await chromium.launch({ headless: true, ...(process.env.CHROMIUM_EXECUTABLE ? { executablePath: process.env.CHROMIUM_EXECUTABLE } : {}) });
  try {
    await check('settings remain usable at desktop, tablet and narrow widths', async () => {
      const { context, page, errors } = await fixture(browser);
      assert.equal(await page.locator('nav.tools [data-tool]').count(), 8);
      for (const width of [1280, 800, 390]) {
        await page.setViewportSize({ width, height: 800 });
        for (const selector of ['#save', '#apply', '[id="f-chat.token"]']) {
          const box = await page.locator(selector).boundingBox();
          assert(box.x >= 0 && box.x + box.width <= width + 1, `${selector} clipped at ${width}px`);
          assert(box.width >= 44, `${selector} unusably narrow at ${width}px`);
        }
        await page.screenshot({ path: path.join(output, `settings-${width}.png`), fullPage: true });
      }
      await page.setViewportSize({ width: 1280, height: 800 });
      for (const section of ['chat', 'inbox', 'brain', 'agents', 'models', 'system']) {
        await page.locator(`[data-section="${section}"]`).click();
        await page.waitForTimeout(100);
        const missing = await page.locator('input:visible,textarea:visible,select:visible').evaluateAll(nodes => nodes.filter(e => !e.labels?.length && !e.getAttribute('aria-label') && !e.getAttribute('aria-labelledby')).map(e => e.id));
        assert.deepEqual(missing, [], `unlabelled fields in ${section}`);
        await page.screenshot({ path: path.join(output, `${section}-1280.png`), fullPage: true });
      }
      for (const tool of ['project', 'memory', 'session', 'schedule']) {
        await page.locator(`[data-tool="${tool}"]`).click();
        await page.waitForTimeout(100);
        assert.match(await page.locator(`[data-tool-panel="${tool}"]`).innerText(), /尚無|還沒有|目前沒有/);
        assert.equal(await page.locator(`[data-tool="${tool}"]`).getAttribute('aria-current'), 'page');
      }
      assert.deepEqual(errors, []);
      await context.close();
    });
    if (process.argv.includes('--layout')) return;

    await check('first-run setup retains its simple form', async () => {
      const { context, page } = await fixture(browser, { firstRun: true });
      assert(await page.locator('#simple-setup').isVisible());
      assert.equal(await page.locator('nav.side').isVisible(), false);
      await page.locator('#advanced-settings').click();
      assert(await page.locator('nav.side').isVisible());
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

    await check('programmatic defaults mark settings dirty and navigation preserves section', async () => {
      const { context, page } = await fixture(browser);
      await page.locator('[data-section="brain"]').click();
      await page.locator('#load-brain-briefing-default').click();
      assert.match(await page.locator('#settings-state').innerText(), /未儲存/);
      await page.locator('[data-tool="status"]').click();
      await page.locator('[data-tool="settings"]').click();
      assert(await page.locator('[data-section-panel="brain"]').isVisible());
      await context.close();
    });

    await check('other tabs receive save notification without losing local edits', async () => {
      const { context, page } = await fixture(browser);
      const second = await context.newPage();
      await second.goto('http://telebrain.test/settings');
      await second.waitForFunction(() => document.getElementById('f-chat.token').value === 'fixture-token');
      await second.locator('[id="f-chat.admin_id"]').fill('999');
      await page.locator('[id="f-chat.admin_id"]').fill('124');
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
      await page.locator('[id="f-chat.admin_id"]').fill('124');
      assert.match(await page.locator('#settings-state').innerText(), /未儲存/);
      assert(await page.evaluate(() => { const e = new Event('beforeunload', { cancelable: true }); dispatchEvent(e); return e.defaultPrevented; }));
      await page.locator('#save').click();
      await page.waitForFunction(() => document.getElementById('save').disabled);
      assert(await page.locator('#apply').isDisabled());
      await page.locator('[id="f-chat.admin_id"]').fill('125');
      release();
      await page.waitForFunction(() => !document.getElementById('save').disabled);
      assert.match(await page.locator('#settings-state').innerText(), /未儲存/);
      assert.equal(calls.length, 1);
      assert.equal(calls[0].body.chat.admin_id, 124);
      await page.locator('#apply').click();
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
      const { context, page, calls, errors } = await fixture(browser, { write: route => {
        if (failure === 'network') return route.abort();
        if (failure === 'validation') return route.fulfill({ status: 422, contentType: 'application/json', body: '{"ok":false,"errors":[{"field":"chat.admin_id","message":"管理員 ID 無效"}]}' });
        if (route.request().url().endsWith('/apply')) return route.fulfill({ status: 500, contentType: 'application/json', body: '{"ok":false,"error":"套用測試失敗"}' });
        return route.fulfill({ contentType: 'application/json', body: '{"ok":true}' });
      } });
      await page.locator('[id="f-chat.admin_id"]').fill('124');
      await page.locator('#apply').click();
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
      await page.waitForFunction(() => !document.getElementById('apply').disabled);
      assert.match(await page.locator('#banner').innerText(), /套用測試失敗/);
      assert.match(await page.locator('#settings-state').innerText(), /待套用/);
      await page.locator('[data-tool="status"]').click();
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
  } finally {
    await browser.close();
    console.log(`Screenshots: ${output}`);
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
