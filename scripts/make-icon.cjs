// 由 assets/icon.svg 與 assets/icon-small.svg 產生 assets/icon.ico 與 assets/icon-build.json（make icon）。
// 需要可解析的 Playwright 套件及其 Chromium，同 scripts/test-views.cjs；PLAYWRIGHT_MODULE 可指定套件路徑。
// 24 px 以下用 icon-small.svg，其餘用 icon.svg；icon-build.json 記下兩份 SVG 與每張影像的 SHA-256，
// assets/assets_test.go 用它確認 icon.ico 和 SVG 原稿一致。
const crypto = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');

const assets = path.join(__dirname, '..', 'assets');
const SIZES = [16, 20, 24, 32, 40, 48, 64, 128, 256];
const SMALL_UP_TO = 24;
const FULL = 'icon.svg';
const SMALL = 'icon-small.svg';

const sha256 = data => crypto.createHash('sha256').update(data).digest('hex');
// 換行一律 LF 再算雜湊，Windows 的換行設定不影響結果
const normalized = text => Buffer.from(text.replace(/\r\n/g, '\n'));

// 把 SVG 畫成 size×size 的透明背景 PNG。
async function render(page, svg, size) {
  const source = 'data:image/svg+xml;base64,' + Buffer.from(svg).toString('base64');
  await page.setViewportSize({ width: size, height: size });
  await page.setContent(`<!doctype html><style>html,body{margin:0;background:transparent}img{display:block;width:${size}px;height:${size}px}</style><img src="${source}">`);
  await page.waitForFunction(() => document.querySelector('img').complete);
  return page.screenshot({ omitBackground: true, type: 'png' });
}

// 影像都是 PNG 的 ICO；256 px 的寬高欄位寫 0。
function buildIco(images) {
  const header = Buffer.alloc(6 + 16 * images.length);
  header.writeUInt16LE(1, 2);
  header.writeUInt16LE(images.length, 4);
  let offset = header.length;
  images.forEach(({ size, png }, index) => {
    const entry = 6 + 16 * index;
    header.writeUInt8(size === 256 ? 0 : size, entry);
    header.writeUInt8(size === 256 ? 0 : size, entry + 1);
    header.writeUInt16LE(1, entry + 4);
    header.writeUInt16LE(32, entry + 6);
    header.writeUInt32LE(png.length, entry + 8);
    header.writeUInt32LE(offset, entry + 12);
    offset += png.length;
  });
  return Buffer.concat([header, ...images.map(image => image.png)]);
}

async function main() {
  const sources = {};
  const svgs = {};
  for (const name of [FULL, SMALL]) {
    svgs[name] = fs.readFileSync(path.join(assets, name), 'utf8');
    sources[name] = sha256(normalized(svgs[name]));
  }
  const browser = await chromium.launch();
  const images = [];
  try {
    const page = await browser.newPage({ deviceScaleFactor: 1 });
    for (const size of SIZES) {
      const source = size <= SMALL_UP_TO ? SMALL : FULL;
      images.push({ size, source, png: await render(page, svgs[source], size) });
    }
  } finally {
    await browser.close();
  }
  fs.writeFileSync(path.join(assets, 'icon.ico'), buildIco(images));
  const manifest = { sources, images: images.map(({ size, source, png }) => ({ size, source, sha256: sha256(png) })) };
  fs.writeFileSync(path.join(assets, 'icon-build.json'), JSON.stringify(manifest, null, 2) + '\n');
  console.log(`icon.ico: ${images.map(image => image.size).join(', ')} px`);
}

main().catch(error => {
  console.error(error);
  process.exit(1);
});
