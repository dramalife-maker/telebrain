// UI 測試（test-views.cjs、test-mini.cjs）共用的執行器：每個測試各自執行，一個失敗不會停下後面的測試；
// 全部跑完印出摘要，有失敗時結束碼為 1。
// 環境變數：UI_TEST_FILTER 只跑名稱含該字串的測試；UI_TEST_LIST=1 只列出測試名稱與所在行，不開瀏覽器也不執行；
// UI_TEST_FAIL_FAST=1 在第一個失敗後停止。
const path = require('node:path');

const filter = process.env.UI_TEST_FILTER || '';
const listOnly = process.env.UI_TEST_LIST === '1';
const failFast = process.env.UI_TEST_FAIL_FAST === '1';

// createRunner 回傳該腳本的 check、start、finish。
// start(launch)：列出模式不呼叫 launch，回傳 null；否則回傳 launch() 開好的瀏覽器。
// check(name, body)：執行一個測試；失敗時記下名稱、所在行與錯誤，並關掉這個測試開了沒關的 context。
// finish()：印出摘要並設定結束碼。
function createRunner(file) {
  const label = path.basename(file);
  const failures = [];
  let passed = 0;
  let browser = null;
  let current = '';

  // 測試結束後才 reject 的 promise 也算失敗，記在當時執行中的測試名下。
  process.on('unhandledRejection', error => {
    const name = 'unhandled rejection' + (current ? `（${current}）` : '');
    failures.push({ name, where: '', error });
    console.error(`FAIL ${name}`);
    console.error(error);
  });

  // where 是呼叫 check 的那一行，格式為「檔名:行號」。
  const callerOf = fn => {
    const holder = {};
    Error.captureStackTrace(holder, fn);
    const frame = String(holder.stack).split('\n').find(line => line.includes(file)) || '';
    const match = frame.match(/:(\d+):\d+\)?$/);
    return match ? `${label}:${match[1]}` : label;
  };

  async function start(launch) {
    if (listOnly) return null;
    browser = await launch();
    return browser;
  }

  async function check(name, body) {
    if (filter && !name.includes(filter)) return;
    const where = callerOf(check);
    if (listOnly) {
      console.log(`${name}\t${where}`);
      return;
    }
    const before = new Set(browser.contexts());
    current = name;
    try {
      await body();
      passed++;
      console.log(`PASS ${name}`);
    } catch (error) {
      failures.push({ name, where, error });
      console.error(`FAIL ${name} (${where})`);
      console.error(error);
      for (const context of browser.contexts()) {
        if (!before.has(context)) await context.close().catch(() => {});
      }
      if (failFast) throw error;
    } finally {
      current = '';
    }
  }

  function finish() {
    if (listOnly) return;
    const firstLine = error => String((error && error.message) || error).split('\n')[0];
    console.log(`\n${label}: ${passed} passed, ${failures.length} failed`);
    for (const failure of failures) console.log(`  FAIL ${failure.name}${failure.where ? ` (${failure.where})` : ''}: ${firstLine(failure.error)}`);
    if (failures.length) process.exitCode = 1;
    if (passed + failures.length === 0) {
      console.error(filter ? `沒有測試的名稱含「${filter}」` : '沒有執行任何測試');
      process.exitCode = 1;
    }
  }

  return { check, start, finish };
}

module.exports = { createRunner };
