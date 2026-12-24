// Makes the phone companion's Home Screen icons from assets/appicon-phone.svg:
// web/dist/icon-180.png (an iPhone's apple-touch-icon), icon-192.png and
// icon-512.png (Android's, the larger one also its maskable icon); and from
// assets/logo.svg, the browser tab's: favicon.png, and favicon.ico, which Safari
// takes before any PNG. Run it again after changing
// an SVG: node app/preview/icons.mjs
import { chromium } from 'playwright';
import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const svg = readFileSync(join(root, 'assets', 'appicon-phone.svg'), 'utf8');
const browser = await chromium.launch();
for (const size of [180, 192, 512]) {
  const page = await browser.newPage({ viewport: { width: size, height: size }, deviceScaleFactor: 1 });
  await page.setContent(`<!doctype html><style>html,body{margin:0}svg{display:block;width:${size}px;height:${size}px}</style>${svg}`);
  await page.screenshot({ path: join(root, 'web', 'dist', `icon-${size}.png`), omitBackground: false });
  await page.close();
  console.log(`web/dist/icon-${size}.png`);
}
// A tab draws it at 16 to 32 px, on light and dark: the shield alone, nothing behind it.
const logo = readFileSync(join(root, 'assets', 'logo.svg'), 'utf8');
const drawn = async (size) => {
  const tab = await browser.newPage({ viewport: { width: size, height: size }, deviceScaleFactor: 1 });
  await tab.setContent(`<!doctype html><style>html,body{margin:0;background:transparent}svg{display:block;width:${size}px;height:${size}px}</style>${logo}`);
  const png = await tab.screenshot({ omitBackground: true });
  await tab.close();
  return png;
};
writeFileSync(join(root, 'web', 'dist', 'favicon.png'), await drawn(96));
console.log('web/dist/favicon.png');
// An .ico is a list of pictures: a 6-byte head, 16 bytes to say each one's size and place, then the PNGs.
const sizes = [16, 32, 48];
const pngs = [];
for (const size of sizes) pngs.push(await drawn(size));
const head = Buffer.alloc(6 + 16 * sizes.length);
head.writeUInt16LE(1, 2);
head.writeUInt16LE(sizes.length, 4);
let at = head.length;
sizes.forEach((size, i) => {
  const o = 6 + 16 * i;
  head.writeUInt8(size, o);
  head.writeUInt8(size, o + 1);
  head.writeUInt16LE(1, o + 4);
  head.writeUInt16LE(32, o + 6);
  head.writeUInt32LE(pngs[i].length, o + 8);
  head.writeUInt32LE(at, o + 12);
  at += pngs[i].length;
});
writeFileSync(join(root, 'web', 'dist', 'favicon.ico'), Buffer.concat([head, ...pngs]));
console.log('web/dist/favicon.ico');
await browser.close();
