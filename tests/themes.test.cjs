'use strict';
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const test = require('node:test');
const assert = require('node:assert/strict');

const Themes = require('../static/js/themes.js');
const Dashboard = require('../static/js/dashboard.js');

const h = (tag, attrs, children) => ({ tag, attrs: attrs || {}, children: children || [] });

test('all 12 themes have local metadata-clean compressed assets and distinct palettes', () => {
  const root = path.resolve(__dirname, '..');
  const expected = ['classic', 'minimal', 'tech', 'flat', 'apple', 'aurora', 'cyber', 'inkgold', 'botanical', 'oceanic', 'sakura', 'shadcn'];
  assert.deepEqual(Themes.THEMES.map((t) => t.id), expected);

  let previewBytes = 0;
  const art = new Set();
  const assertWebp = (file, width, height, maxBytes) => {
    const buf = fs.readFileSync(file);
    assert.equal(buf.toString('ascii',12,16),'VP8 ',file);
    assert.equal(buf.readUInt16LE(26) & 0x3fff, width, file);
    assert.equal(buf.readUInt16LE(28) & 0x3fff, height, file);
    assert.ok(buf.length < maxBytes, file);
    return buf.length;
  };
  for (const t of Themes.THEMES) {
    assert.equal(t.swatches.length, 4);
    const lp = path.join(root, t.logo);
    const hp = path.join(root, t.hero);
    assert.ok(fs.existsSync(lp), `missing logo for ${t.id}: ${t.logo}`);
    assert.ok(fs.existsSync(hp), `missing hero for ${t.id}: ${t.hero}`);
    for (const filePath of [lp, hp]) {
      const buf = fs.readFileSync(filePath);
      assert.equal(buf.subarray(0, 4).toString('ascii'), 'RIFF', `invalid RIFF header: ${filePath}`);
      assert.equal(buf.subarray(8, 12).toString('ascii'), 'WEBP', `invalid WEBP header: ${filePath}`);
      let pos = 12;
      while (pos + 8 <= buf.length) {
        const cc = buf.subarray(pos, pos + 4).toString('ascii');
        const sz = buf.readUInt32LE(pos + 4);
        assert.ok(!['EXIF', 'XMP ', 'ICCP'].includes(cc), `unstripped metadata chunk ${cc} in ${filePath}`);
        pos += 8 + sz + (sz & 1);
      }
    }
    assertWebp(hp,1983,793,700*1024);
    art.add(require('node:crypto').createHash('sha256').update(fs.readFileSync(hp)).digest('hex'));
    previewBytes += assertWebp(path.join(root,t.preview),720,288,75*1024);
  }
  assert.equal(art.size,12);
  assertWebp(path.join(root,'static/img/umaru-room.webp'),1983,793,700*1024);
  assertWebp(path.join(root,'static/img/umaru-room-preview.webp'),720,288,75*1024);
  assert.ok(previewBytes < 500 * 1024, 'gallery previews should stay below 500 KiB');
  assert.match(fs.readFileSync(path.join(root,'template.html'),'utf8'), /class="studio-hero".*loading="lazy".*t\.preview/);
  assert.equal(Themes.normalizeStyle('unknown-style'), 'classic');
  for (const id of expected) assert.equal(Themes.normalizeStyle(id), id);

  const themesCss = fs.readFileSync(path.join(root, 'static/css/themes.css'), 'utf8');
  for (const id of expected.filter((x) => x !== 'classic')) {
    assert.ok(themesCss.includes(`[data-style="${id}"]`), `missing CSS rules for [data-style="${id}"]`);
  }
  assert.ok(themesCss.includes('[data-style="shadcn"][data-theme="dark"]'), 'missing dark-mode CSS rules for [data-style="shadcn"]');
  assert.doesNotMatch(themesCss, /minmax\([^)]*auto\)/, 'themes.css must use deterministic fixed tracks instead of minmax(..., auto)');
  assert.ok(themesCss.includes('UNIFIED PIXEL-LOCKED TOPBAR SKELETON'), 'themes.css must enforce unified pixel-locked topbar skeleton across all 12 themes');
  assert.doesNotMatch(themesCss, /grid-template-columns:\s*(?:220|96)px\s+minmax/, 'tech/oceanic must not teleport topbar into left vertical sidebar');
  assert.doesNotMatch(themesCss, /:root\[data-style="botanical"\]\s+\.topbar\s+\.primary\s*\{[^}]*order:\s*3/, 'botanical must not break topbar into 2 tiers');
  assert.doesNotMatch(themesCss, /:root\[data-style="inkgold"\]\s+\.topbar\s+\.top-row/, 'inkgold must not shift primary nav right with 3-track grid');
});

test('all 11 custom themes render completely distinct non-Umaru vector icon sets', () => {
  const root = path.resolve(__dirname, '..');
  const html = fs.readFileSync(path.join(root, 'template.html'), 'utf8');
  const window = { Vue: { h }, ECSThemes: Themes, ECSDashboard: Dashboard };
  vm.runInNewContext(fs.readFileSync(path.join(root, 'static/js/stickers.js'), 'utf8'), { window });

  const stickerNames = [...new Set([...html.matchAll(/<sticker\s+name="([^"]+)"/g)].map((m) => m[1]))];
  const nonClassic = ['minimal', 'tech', 'flat', 'apple', 'aurora', 'cyber', 'inkgold', 'botanical', 'oceanic', 'sakura', 'shadcn'];

  for (const name of stickerNames) {
    const rendered = nonClassic.map((style) => {
      const vnode = window.ECSSticker.render.call({ name, $root: { uiStyle: style } });
      const json = JSON.stringify(vnode);
      assert.ok(!json.includes('umaru'), `${style} sticker "${name}" must not reference classic umaru assets`);
      assert.equal(vnode.children[0].tag, 'svg');
      return json;
    });
    assert.equal(new Set(rendered).size, nonClassic.length, `sticker "${name}" must be distinct across all ${nonClassic.length} custom themes`);
  }

  for (const navItem of Dashboard.nav) {
    const navRendered = nonClassic.map((style) => JSON.stringify(Themes.renderIconByTheme(h, style, navItem.id, true)));
    assert.equal(new Set(navRendered).size, nonClassic.length, `nav icon "${navItem.id}" must be distinct across all ${nonClassic.length} custom themes`);
  }
});

test('runThemeTransition handles instant fallback, circular iris coordinates and mid-flight interruption', async () => {
  let directCount = 0;
  Themes.runThemeTransition(() => { directCount++; });
  assert.equal(directCount, 1);

  const props = {};
  const attrs = new Set();
  let skipped = 0;
  const mockRoot = {
    innerWidth: 1440,
    innerHeight: 900,
    requestAnimationFrame: (fn) => setTimeout(fn, 0),
    matchMedia: () => ({ matches: false }),
    document: {
      visibilityState: 'visible',
      querySelector: () => null,
      documentElement: {
        style: { setProperty: (k, v) => { props[k] = v; } },
        setAttribute: (k) => attrs.add(k),
        removeAttribute: (k) => attrs.delete(k)
      },
      startViewTransition(cb) {
        cb();
        return {
          skipTransition() { skipped++; },
          finished: Promise.resolve()
        };
      }
    }
  };
  const sandbox = { module: { exports: {} } };
  vm.runInNewContext(fs.readFileSync(path.resolve(__dirname, '../static/js/themes.js'), 'utf8'), { ...mockRoot, module: sandbox.module, exports: sandbox.module.exports, globalThis: mockRoot });
  const domThemes = sandbox.module.exports;

  let applied = 0;
  domThemes.runThemeTransition(() => { applied++; }, { clientX: 1320, clientY: 36 });
  domThemes.runThemeTransition(() => { applied++; }, { clientX: 400, clientY: 500 });
  assert.equal(applied, 2);
  assert.equal(skipped, 1, 'earlier view transition should be skipped on rapid switch');
  assert.equal(props['--vt-x'], '400px');
  assert.equal(props['--vt-y'], '500px');
  assert.ok(parseInt(props['--vt-r'], 10) > 1000);
  await new Promise((r) => setTimeout(r, 10));
  assert.equal(attrs.has('data-vt-switching'), false);
});

test('script asset URLs avoid EasyPrivacy/uBlock Origin Lite filter substrings like /log-view.js', () => {
  const root = path.resolve(__dirname, '..');
  const html = fs.readFileSync(path.join(root, 'template.html'), 'utf8');
  const scriptSrcs = [...html.matchAll(/<script\s+src="([^"]+)"/g)].map((m) => m[1]);
  assert.ok(scriptSrcs.length >= 10);
  for (const src of scriptSrcs) {
    assert.doesNotMatch(src, /log[-_]?view|log[-_]?motion|analytics|telemetry|tracker/i, `unsafe adblock-prone script path: ${src}`);
    const cleanRel = src.split('?')[0];
    assert.ok(fs.existsSync(path.join(root, cleanRel)), `referenced script must exist on disk: ${cleanRel}`);
  }
});

test('all 11 custom themes provide lightweight bespoke privacy mosaic SVGs with clean specificity', () => {
  const root = path.resolve(__dirname, '..');
  const nonClassic = ['minimal', 'tech', 'flat', 'apple', 'aurora', 'cyber', 'inkgold', 'botanical', 'oceanic', 'sakura', 'shadcn'];
  let totalBytes = 0;
  for (const id of nonClassic) {
    const p = path.join(root, 'static/img/themes', id, 'mosaic.svg');
    assert.ok(fs.existsSync(p), `missing bespoke privacy mosaic for ${id}`);
    const raw = fs.readFileSync(p, 'utf8');
    const size = Buffer.byteLength(raw);
    totalBytes += size;
    assert.ok(size < 2048, `mosaic.svg for ${id} should be < 2KB, got ${size}B`);
    assert.match(raw, /^<svg\b/i, `mosaic.svg for ${id} must start with <svg>`);
    assert.doesNotMatch(raw, /<script|<metadata|foreignObject/i, `unsafe or bloated tags in ${id}/mosaic.svg`);
  }
  assert.ok(totalBytes < 16 * 1024, `expected total bespoke mosaics < 16KB, got ${totalBytes}B`);

  const css = fs.readFileSync(path.join(root, 'static/css/themes.css'), 'utf8');
  assert.doesNotMatch(css, /:root\[data-style\]:not\(\[data-style="classic"\]\)/, 'shared custom theme rules must use :where(...) so per-theme overrides win');
  for (const id of nonClassic) {
    assert.ok(css.includes(`url('../img/themes/${id}/mosaic.svg')`), `themes.css must wire ${id}/mosaic.svg`);
  }
});

test('global Umaru default Logo, 16-avatar picker across all themes, compressed favicon.ico, and copyText privacy guard', () => {
  const root = path.resolve(__dirname, '..');
  const icoPath = path.join(root, 'static/favicon.ico');
  assert.ok(fs.existsSync(icoPath), 'static/favicon.ico must exist');
  const ico = fs.readFileSync(icoPath);
  assert.ok(ico.length > 256 && ico.length < 15 * 1024, `favicon.ico should be compressed (<15KB), got ${ico.length}B`);
  assert.equal(ico.readUInt16LE(0), 0, 'ICO reserved header must be 0');
  assert.equal(ico.readUInt16LE(2), 1, 'ICO type must be 1 (icon)');
  assert.ok(ico.readUInt16LE(4) >= 3, 'ICO should include at least 3 sizes (16/32/48)');

  const html = fs.readFileSync(path.join(root, 'template.html'), 'utf8');
  assert.ok(html.includes('href="/favicon.ico"'), 'template.html must link /favicon.ico');
  assert.ok(html.includes('id="app-favicon"'), 'template.html must include #app-favicon');
  assert.ok(html.includes('id="app-touch-icon"'), 'template.html must include #app-touch-icon');
  assert.ok(html.includes('aria-label="小埋头像"'), 'template.html must expose the 16 Umaru avatar picker');
  assert.doesNotMatch(html, /v-if="uiStyle === 'classic'"[^>]*>\s*<div class="field-label">小埋头像/, 'Umaru avatar picker must not be restricted to classic theme');

  assert.equal(Dashboard.logos.length, 16, 'expected 16 Umaru portrait presets');
  assert.equal(Dashboard.logos[0].id, 'umaru', 'default first Umaru portrait must be umaru');

  const appJS = fs.readFileSync(path.join(root, 'static/js/app.js'), 'utf8');
  assert.doesNotMatch(appJS, /currentThemeMeta\.value\.logo/, 'app.js must not override global Umaru logo/favicon with per-theme logos');
  assert.ok(appJS.includes("postJSON('save_logo_preset'"), 'app.js must persist global logo preset via save_logo_preset');
  assert.match(appJS, /const copyText\s*=\s*async[^}]*if\s*\(privacy\.value\b/, 'copyText must refuse copying while privacy mask mode is active');
});

test('command palette create and theme icons render dedicated non-fallback vectors across all 11 custom themes', () => {
  const nonClassic = ['minimal', 'tech', 'flat', 'apple', 'aurora', 'cyber', 'inkgold', 'botanical', 'oceanic', 'sakura', 'shadcn'];
  for (const name of ['create', 'theme']) {
    const rendered = nonClassic.map((style) => {
      const vnode = Themes.renderSticker(h, style, name);
      const starVnode = Themes.renderSticker(h, style, 'star');
      const json = JSON.stringify(vnode);
      assert.ok(!json.includes('umaru'), `${style} sticker "${name}" must not reference umaru`);
      assert.notEqual(
        JSON.stringify(vnode.children[0].children),
        JSON.stringify(starVnode.children[0].children),
        `${style} sticker "${name}" must not fall back to star path`
      );
      return json;
    });
    assert.equal(new Set(rendered).size, nonClassic.length, `sticker "${name}" must render distinctly across all ${nonClassic.length} custom themes`);
  }
  const createPaths = JSON.stringify(Themes.renderIconByTheme(h, 'shadcn', 'create', false).children);
  const themePaths = JSON.stringify(Themes.renderIconByTheme(h, 'shadcn', 'theme', false).children);
  const addPaths = JSON.stringify(Themes.renderIconByTheme(h, 'shadcn', 'add', false).children);
  const palettePaths = JSON.stringify(Themes.renderIconByTheme(h, 'shadcn', 'palette', false).children);
  assert.notEqual(createPaths, themePaths);
  assert.notEqual(createPaths, addPaths);
  assert.notEqual(themePaths, palettePaths);
});
