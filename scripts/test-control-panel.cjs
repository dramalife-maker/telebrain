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
  page.on('pageerror', e => errors.push(e.message));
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
    if (url.pathname === '/settings/api/config') body = { config: options.config || config, source: options.firstRun ? 'template' : 'store', defaults: { brain_briefing: '預設工作指示' } };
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
    await route.fulfill({ contentType: 'application/json', body: JSON.stringify(body) });
  });
  await page.goto('http://telebrain.test/settings');
  await page.waitForFunction(() => document.getElementById('f-chat.token').value === 'fixture-token');
  await page.waitForTimeout(100);
  return { context, page, calls, errors, reads, externalRequests };
}

async function check(name, body) {
  if (process.env.UI_TEST_FILTER && !name.includes(process.env.UI_TEST_FILTER)) return;
  await body();
  console.log(`PASS ${name}`);
}

(async () => {
  const browser = await chromium.launch({ headless: true, ...(process.env.CHROMIUM_EXECUTABLE ? { executablePath: process.env.CHROMIUM_EXECUTABLE } : {}) });
  try {
    await check('console top navigation and page actions stay visible while detail scrolls', async () => {
      const { context, page, errors } = await fixture(browser);
      assert(await page.locator('.shell > .top-bar > nav.tools').count(), 'navigation belongs to top bar');
      assert.equal(await page.locator('#brain-indicator').innerText(), '大腦 cursor · cursor-model');
      for (const width of [1440, 1024, 390]) {
        await page.setViewportSize({ width, height: 900 });
        await page.locator('[data-section="system"]').click();
        const header = await page.locator('.top-bar').boundingBox();
        const left = await page.locator('#view-settings nav.side').boundingBox();
        await page.locator('#view-settings .main-body').evaluate(e => { e.scrollTop = e.scrollHeight; });
        assert.equal((await page.locator('.top-bar').boundingBox()).y, header.y);
        if (width >= 800) assert.equal((await page.locator('#view-settings nav.side').boundingBox()).y, left.y);
        for (const id of ['save', 'apply']) {
          const box = await page.locator('#' + id).boundingBox();
          assert(box.y >= header.y + header.height && box.y + box.height <= 900, `${id} stays below top bar`);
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
      await page.locator('[id="f-chat.token"]').fill('edited-token');
      assert.equal(await page.locator('#shell-settings').innerText(), '有未儲存變更');
      await page.locator('[data-tool="overview"]').click();
      await page.locator('#shell-settings').click();
      assert(await page.locator('#view-settings').isVisible());
      assert.equal(await page.locator('[id="f-chat.token"]').inputValue(), 'edited-token');
      await page.locator('[id="f-chat.token"]').fill('fixture-token');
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
      await page.locator('#save').click();
      await other.waitForFunction(() => document.getElementById('shell-settings').textContent === '已儲存待套用', { timeout: 6000 });
      assert.deepEqual(externalRequests, [], 'requests must stay on the panel origin');
      await other.emulateMedia({ reducedMotion: 'reduce' });
      assert.equal(await other.locator('nav.tools button').first().evaluate(e => getComputedStyle(e).transitionDuration), '0s');
      await context.close();
    });

    await check('planning keeps a large calendar beside independently scrolling day items', async () => {
      const { context, page, errors } = await fixture(browser, { planning: true });
      for (const [width, height] of [[1440, 900], [1024, 768], [1440, 600], [390, 844], [780, 600]]) {
        await page.setViewportSize({ width, height });
        for (const tool of ['overview', 'calendar']) {
          await page.locator(`[data-tool="${tool}"]`).click();
          const grid = page.locator(tool === 'overview' ? '#overview-mini-cal' : '#calendar-grid');
          const list = page.locator(tool === 'overview' ? '#overview-todo-groups' : '#calendar-day-detail');
          await page.waitForFunction(id => document.getElementById(id).querySelectorAll('.cal-cell').length === 42, tool === 'overview' ? 'overview-mini-cal' : 'calendar-grid');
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

    await check('planning add form opens on demand, preserves drafts and failed input', async () => {
      const { context, page, calls } = await fixture(browser, { planning: true, write: route => route.fulfill({ status: 400, contentType: 'application/json', body: '{"ok":false,"error":"測試寫入失敗"}' }) });
      for (const tool of ['overview', 'calendar']) {
        await page.locator(`[data-tool="${tool}"]`).click();
        const form = page.locator(`#${tool}-add-todo`);
        assert(!await form.isVisible(), 'form is initially hidden');
        await page.locator(`#${tool === 'overview' ? 'overview-mini-cal' : 'calendar-grid'} [aria-label="2026-11-10"]`).click();
        await page.locator('#add-todo-action').click();
        assert(await page.locator(`#${tool}-todo-content`).evaluate(e => e === document.activeElement));
        assert.equal(await page.locator(`#${tool}-todo-due`).inputValue(), '2026-11-10');
        await page.locator(`#${tool}-todo-content`).fill('保留草稿');
        await form.getByRole('button', { name: '關閉', exact: true }).click();
        assert(!await form.isVisible());
        await page.locator(`#${tool === 'overview' ? 'overview-mini-cal' : 'calendar-grid'} [aria-label="2026-11-12"]`).click();
        await page.locator('#add-todo-action').click();
        assert.equal(await page.locator(`#${tool}-todo-due`).inputValue(), '2026-11-10');
        await form.getByRole('button', { name: '新增', exact: true }).click();
        await page.locator(`#${tool}-todo-form-error`).waitFor({ state: 'visible' });
        assert.equal(await page.locator(`#${tool}-todo-content`).inputValue(), '保留草稿');
        assert.equal(calls.at(-1).body.due_at, '2026-11-10');
      }
      assert.equal(await page.locator('#calendar-undated-group').evaluate(e => e.open), false);
      assert.match(await page.locator('#calendar-undated-group summary').textContent(), /1/);
      await context.close();
    });

    await check('planning submits the selected date and keeps keyboard access to undated items', async () => {
      const { context, page, calls, errors } = await fixture(browser, { planning: true });
      await page.setViewportSize({ width: 390, height: 844 });
      for (const tool of ['overview', 'calendar']) {
        await page.locator(`[data-tool="${tool}"]`).click();
        const gridId = tool === 'overview' ? 'overview-mini-cal' : 'calendar-grid';
        await page.locator(`#${gridId} [aria-label="2026-11-10"]`).click();
        await page.locator('#add-todo-action').click();
        await page.locator(`#${tool}-todo-content`).fill('新增日期測試');
        await page.locator(`#${tool}-add-todo button[type="submit"]`).click();
        await page.waitForFunction(id => document.getElementById(id).value === '', `${tool}-todo-content`);
        assert.deepEqual(calls.at(-1).body, { content: '新增日期測試', due_at: '2026-11-10' });
        assert(await page.locator(`#${tool}-todo-content`).evaluate(e => e === document.activeElement));
        await page.locator(`#${tool}-add-todo [data-close-todo]`).click();
        assert(await page.locator('#add-todo-action').evaluate(e => e === document.activeElement));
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

    await check('shell restores URL sections, legacy views and first-run routing', async () => {
      const { context, page, errors } = await fixture(browser);
      const rows = [
        ['/', 'overview', null], ['/settings', 'settings', 'chat'],
        ['/?view=status', 'overview', null], ['/?view=logs', 'settings', 'logs'],
        ['/?view=memory', 'data', 'memory'], ['/?view=project', 'data', 'project'],
        ['/?view=session', 'data', 'session'], ['/?view=template', 'schedule', null],
        ['/?view=data&section=nope', 'data', 'memory'], ['/?view=nope', 'overview', null],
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
      await page.locator('[id="f-brain.agent"]').fill('local-choice');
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
      for (const width of [1440, 1024, 390]) {
        await page.setViewportSize({ width, height: 800 });
        for (const selector of ['#save', '#apply', '#brain-indicator', '#shell-status', '[id="f-chat.token"]']) {
          const box = await page.locator(selector).boundingBox();
          assert(box.x >= 0 && box.x + box.width <= width + 1, `${selector} clipped at ${width}px`);
          assert(box.width >= 44, `${selector} unusably narrow at ${width}px`);
        }
        assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `horizontal overflow at ${width}`);
        await page.screenshot({ path: path.join(output, `settings-${width}.png`), fullPage: true });
      }
      await page.setViewportSize({ width: 1280, height: 800 });
      assert.deepEqual(await page.locator('nav.tools [data-tool]').evaluateAll(nodes => nodes.map(e => e.dataset.tool)), ['overview', 'calendar', 'schedule', 'data', 'settings']);
      assert.deepEqual(await page.locator('#view-settings [data-section]').evaluateAll(nodes => nodes.map(e => e.dataset.section)), ['chat', 'inbox', 'brain', 'agents', 'models', 'system', 'logs']);
      for (const section of ['chat', 'inbox', 'brain', 'agents', 'models', 'system', 'logs']) {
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
      await page.locator('#advanced-settings').click();
      assert(await page.locator('#view-settings nav.side').isVisible());
      await context.close();
    });

    await check('brain shortcut preserves first-run home allowlist', async () => {
      const { context, page } = await fixture(browser, { firstRun: true });
      await page.locator('#brain-indicator').click();
      assert(await page.locator('[data-section-panel="brain"]').isVisible());
      assert.deepEqual(await page.evaluate(() => collect().chat.allowed), {
        '-456': { user_ids: [123], require_mention: false },
      });
      await page.locator('#save').click();
      await page.waitForFunction(() => !document.getElementById('save').disabled);
      assert.match(await page.locator('#settings-state').innerText(), /待套用/);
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
      await page.locator('#load-brain-briefing-default').click();
      assert.match(await page.locator('#settings-state').innerText(), /未儲存/);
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
      await page.locator('[id="f-chat.admin_id"]').fill('9999');
      const stateColor = await page.locator('#settings-state').evaluate(e => getComputedStyle(e).color);
      assert.equal(stateColor, 'rgb(124, 45, 18)', 'unsaved edits text resolves to rgb(124, 45, 18)');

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
      await reducePage.locator('#add-todo-action').click();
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
      await defaultPage.locator('#add-todo-action').click();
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
      const threadsInput = page.locator('#allowed-rows [data-f="threads"]').first();
      assert.equal(await threadsInput.inputValue(), 'null', 'thread_ids [null] displays as null');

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
      assert.equal(await page.locator('#settings-state').innerText(), '沒有未儲存的變更');
      assert(await page.locator('#shell-settings').isHidden());

      await page.locator('#allowed-rows .remove-row').first().click();
      await page.waitForTimeout(100);
      assert.equal(await page.locator('#settings-state').innerText(), '有未儲存的變更');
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
      const { context, page } = await fixture(browser, { config: allowedConfig });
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
      const { context, page, calls } = await fixture(browser, { config: allowedConfig });
      await page.locator('[data-tool="settings"]').click();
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
