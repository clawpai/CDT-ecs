'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const root = path.join(__dirname, '..');
const tpl = fs.readFileSync(path.join(root, 'template.html'), 'utf8');
const appJs = fs.readFileSync(path.join(root, 'static/js/app.js'), 'utf8');
const appCss = fs.readFileSync(path.join(root, 'static/css/app.css'), 'utf8');
const themesCss = fs.readFileSync(path.join(root, 'static/css/themes.css'), 'utf8');
const privacyJs = fs.readFileSync(path.join(root, 'tests/browser/privacy.cjs'), 'utf8');

const Dashboard = require('../static/js/dashboard.js');
const Insights = require('../static/js/insights.js');
const BillingDisplay = require('../static/billing-display.js');

test('P1-F1: account filter select uses opaque indices and never leaks AccessKeyId into DOM', () => {
  assert.ok(tpl.includes('v-model="instanceAccountFilterIdx" class="select" aria-label="按账号筛选"'));
  assert.ok(tpl.includes('<option value="">全部账号 ({{ accountFilterOptions.length }})</option>'));
  assert.ok(tpl.includes('<option v-for="(opt, idx) in accountFilterOptions" :key="\'af-\'+idx" :value="String(idx)">'));
  assert.ok(!tpl.includes(':value="opt.groupKey"'), 'must never bind opt.groupKey to option value');

  // Execute opaque index mapping logic via Vue computed
  const vueSrc = fs.readFileSync(path.join(root, 'static/vue.global.prod.js'), 'utf8');
  const mockEl = () => ({ style: {}, setAttribute() {}, getAttribute() { return ''; }, children: [{}] });
  const ctx = {
    console, window: {}, self: {},
    document: { createElement: mockEl, createElementNS: mockEl, createTextNode: mockEl, createComment: mockEl, querySelector: () => null },
    navigator: { userAgent: '' }, SVGElement: function () {}, Element: function () {}
  };
  ctx.globalThis = ctx;
  vm.runInNewContext(vueSrc, ctx);
  const { ref, computed } = ctx.Vue || ctx.window.Vue;
  const instanceAccountFilter = ref('all');
  const accountFilterOptions = ref([
    { groupKey: 'LTAI5tSecret0|cn-hongkong', label: '账号 #1' },
    { groupKey: 'LTAI5tSecret1|ap-southeast-1', label: '账号 #2' }
  ]);
  const idxMatch = appJs.match(/const instanceAccountFilterIdx = computed\(\{[\s\S]*?\}\);/);
  assert.ok(idxMatch, 'instanceAccountFilterIdx computed must exist');
  const sandbox = { computed, instanceAccountFilter, accountFilterOptions, module: { exports: {} } };
  vm.runInNewContext(`${idxMatch[0]}\nmodule.exports = instanceAccountFilterIdx;`, sandbox);
  const filterIdx = sandbox.module.exports;

  assert.equal(filterIdx.value, '');
  filterIdx.value = '1';
  assert.equal(instanceAccountFilter.value, 'LTAI5tSecret1|ap-southeast-1');
  assert.equal(filterIdx.value, '1');
  // Simulate jumpToAccountInstances setting groupKey
  instanceAccountFilter.value = 'LTAI5tSecret0|cn-hongkong';
  assert.equal(filterIdx.value, '0');
  filterIdx.value = '';
  assert.equal(instanceAccountFilter.value, 'all');

  // privacy.cjs regression assertions intact
  assert.ok(privacyJs.includes('select[aria-label="按账号筛选"]'));
  assert.ok(privacyJs.includes("['','0','1','2','3','4','5']"));
  assert.ok(!privacyJs.includes("await button('更多账号操作')"));
  assert.ok(privacyJs.includes("await button('编辑与检测')"));
});

test('P1-F2 + P2-F9: overview banner prioritizes critical alerts, summarizes multi-pool warnings, and avoids 0.0 GB overrun', () => {
  // Exact boundary tests on Dashboard.forecast
  // On 2026-12-16 00:00 Beijing (15 days elapsed out of 31): projected = used * 31 / 15
  const date = new Date('2026-12-15T16:00:00Z'); // 2026-12-16 00:00 UTC+8 -> elapsed = 15, days = 31
  const makePool = (projected) => ({ available: true, max: 200, used: (projected * 15) / 31 });

  assert.equal(Dashboard.forecast(makePool(199.9), date), '');
  assert.equal(Dashboard.forecast(makePool(200.0), date), '按本月日均用量，预计月底接近额度上限');
  assert.equal(Dashboard.forecast(makePool(200.04), date), '按本月日均用量，预计月底接近额度上限');
  assert.equal(Dashboard.forecast(makePool(200.05), date), '按本月日均用量，预计月底超出 0.1 GB');
  assert.equal(Dashboard.forecast(makePool(215.3), date), '按本月日均用量，预计月底超出 15.3 GB');
  assert.ok(!Dashboard.forecast(makePool(200.02), date).includes('0.0 GB'));

  // Banner template prioritizes issue(alertList[0]) and displays poolWarningSummary alongside
  assert.ok(!tpl.includes('{{poolWarnings[0] || issue(alertList[0])}}'), 'poolWarnings must never swallow critical instance alerts');
  assert.ok(tpl.includes('{{issue(alertList[0])}}<template v-if="poolWarningSummary"> · {{poolWarningSummary}}</template>'));
  assert.ok(appJs.includes('（共 ${list.length} 个流量池预警）'));
});

test('P1-F3: FX syncRate formats 4 decimals, prevents race & logout catch leaks, and fetchConfig updates stale cached rate', async () => {
  const vueSrc = fs.readFileSync(path.join(root, 'static/vue.global.prod.js'), 'utf8');
  const insightsSrc = fs.readFileSync(path.join(root, 'static/js/insights.js'), 'utf8');
  const mockEl = () => ({ style: {}, setAttribute() {}, getAttribute() { return ''; }, click() {}, children: [{}] });
  const ctx = {
    console, window: {}, self: {}, setTimeout, clearTimeout, Blob,
    URL: { createObjectURL: () => 'blob:x', revokeObjectURL() {} },
    document: { createElement: mockEl, createElementNS: mockEl, createTextNode: mockEl, createComment: mockEl, querySelector: () => null },
    navigator: { userAgent: '' }, SVGElement: function () {}, Element: function () {},
    ECSDashboard: Dashboard
  };
  ctx.globalThis = ctx;
  vm.runInNewContext(vueSrc, ctx);
  ctx.Vue = ctx.Vue || ctx.window.Vue;
  vm.runInNewContext(insightsSrc, ctx);

  const { ref, nextTick } = ctx.Vue;
  const loggedIn = ref(true);
  const activeTab = ref('dashboard');
  const privacy = ref(false);
  let resolveSlow, rejectSlow;
  let reqCount = 0;
  const api = {
    getJSON() {
      reqCount++;
      if (reqCount === 1) {
        return Promise.resolve({ options: { auto_rate: '1', usd_rate: '7.1000' }, rate: { usd: 7.1, date: '2026-12-19', source: 'CFETS' }, traffic: [], costs: [] });
      }
      if (reqCount === 2) {
        return new Promise((r) => { resolveSlow = r; });
      }
      return new Promise((_r, rej) => { rejectSlow = rej; });
    },
    postJSON: async () => ({ success: true })
  };

  const extra = ctx.ECSInsights.setup({
    API: api, activeTab, loggedIn, notifyToast: () => {},
    askConfirm: async () => ({ ok: true }), fetchConfig: async () => {}, fetchStatusData: async () => {},
    summary: ref({}), billingSummary: ref({ total: 0 }), scopeInstances: ref([]), isDark: ref(false),
    config: ref({ Accounts: [] }), pools: ref([]), privacy
  });

  // 1. Load initial insights
  await extra.loadInsights(true);
  assert.equal(extra.insights.options.usd_rate, '7.1000');
  assert.equal(extra.optionsDirty.value, false);

  // 2. syncRate updates to 4-decimal string matching backend "%.4f" without triggering optionsDirty
  extra.syncRate({ usd: 7.23456, date: '2026-12-20', source: 'CFETS 中间价' });
  assert.equal(extra.insights.rate.usd, 7.23456);
  assert.equal(extra.insights.options.usd_rate, '7.2346');
  assert.equal(extra.preferences.value.usd_rate, '7.2346');
  assert.equal(extra.optionsDirty.value, false, 'syncRate must not falsely trigger optionsDirty');

  // 3. In-flight loadInsights race: syncRate bumps serial and clears loading so stale reply is ignored
  const slowP = extra.loadInsights(true);
  assert.equal(extra.insights.loading, true);
  extra.syncRate({ usd: 7.35, date: '2026-12-20', source: 'ECB' });
  assert.equal(extra.insights.loading, false);
  resolveSlow({ options: { auto_rate: '1', usd_rate: '6.9999' }, rate: { usd: 6.9999, date: '2026-12-18', source: 'OLD' }, traffic: [], costs: [] });
  await slowP;
  assert.equal(extra.insights.rate.usd, 7.35, 'stale loadInsights must not overwrite syncRate');
  assert.equal(extra.preferences.value.usd_rate, '7.3500');

  // 4. Logout race on rejected loadInsights: catch block must not set insights.error after logout
  const errP = extra.loadInsights(true);
  loggedIn.value = false;
  await nextTick();
  rejectSlow(new Error('403 session expired'));
  await errP;
  assert.equal(extra.insights.error, '', 'rejected request after logout must not write insights.error');

  // 5. syncRate ignores calls while logged out
  extra.syncRate({ usd: 8.8888, date: '2026-12-21', source: 'SHOULD_IGNORE' });
  assert.equal(extra.insights.rate.usd, undefined);

  // 6. fetchConfig updates cached insights.rate when Accounts[].rate changes
  const fetchCfgMatch = appJs.match(/const fetchConfig = async[\s\S]*?^\s{6}\};/m);
  assert.ok(fetchCfgMatch && fetchCfgMatch[0].includes('extra.syncRate({ usd: nextUsd, date: nextDate, source: nextSource }, { cancelLoad: false, preserveDirty: true })'));
});

test('P1-F4 + P1-F5 + P2-F1 + P2-F2: currency edge cases, negative sign placement, sub-cent USD & third currencies', () => {
  // 1. api.js fallback without ECSBillingDisplay
  const apiSrc = fs.readFileSync(path.join(root, 'static/js/api.js'), 'utf8');
  const apiSandbox = { module: { exports: {} } };
  apiSandbox.globalThis = apiSandbox;
  vm.runInNewContext(apiSrc, apiSandbox);
  const apiNoBD = apiSandbox.module.exports;
  assert.equal(apiNoBD.formatCurrencyValue(-1.5, 'cny'), '-¥1.5');
  assert.equal(apiNoBD.formatCurrencyValue(-1.25, 'usd'), '-$1.25');
  assert.equal(apiNoBD.formatCurrencyValue(-0.00000001, 'USD'), '$0');
  assert.equal(apiNoBD.formatCurrencyValue(-12, 'hkd'), '-HKD 12');

  // 2. dashboard.js costLabel & monthlySpend
  assert.equal(Dashboard.costLabel(-1.5), '-¥1.50');
  assert.equal(Dashboard.costLabel(-0.001), '-<¥0.01');
  assert.equal(Dashboard.costLabel(''), '—');
  assert.equal(Dashboard.costLabel(false), '—');

  const mixedNeg = Dashboard.monthlySpend(
    [
      { AccessKeyId: 'a', groupKey: 'a', billing: { currency: 'USD', monthly_cost: 2 } },
      { AccessKeyId: 'b', groupKey: 'b', billing: { currency: 'CNY', monthly_cost: -1.5 } }
    ],
    [{ groupKey: 'a' }, { groupKey: 'b' }]
  );
  assert.equal(mixedNeg.rawSummary, '含 $2.00 USD + -¥1.50 CNY');
  assert.ok(!mixedNeg.rawSummary.includes('¥-'));

  const zeroInst = Dashboard.monthlySpend(
    [{ AccessKeyId: 'a', groupKey: 'a', billing: { currency: 'CNY', monthly_cost: 10 } }],
    []
  );
  assert.equal(zeroInst.count, 0);
  assert.equal(zeroInst.avgSubLabel, '', 'avgSubLabel must be empty when instance count is 0');

  const thirdCurr = Dashboard.monthlySpend(
    [{ AccessKeyId: 'j', groupKey: 'j', billing: { currency: 'jpy', monthly_cost: 500 } }],
    [{ groupKey: 'j' }]
  );
  assert.equal(thirdCurr.total, null);
  assert.equal(thirdCurr.unsupported, 1);
  assert.deepEqual(thirdCurr.unsupportedCodes, ['JPY']);
  assert.match(thirdCurr.note, /暂不支持折算的币种（JPY）/);
  assert.doesNotMatch(thirdCurr.note, /消费数据不完整/);

  // 3. insights.js months currency case normalization
  const monthly = Insights.months({
    traffic: [],
    costs: [
      { day: '2026-12-01', amount: 2, currency: 'usd', parts: { ECS: 2 } },
      { day: '2026-12-02', amount: 5, currency: ' cny ', parts: { CDT: 5 } },
      { day: '2026-12-03', amount: 100, currency: 'jpy', parts: { OTHER: 100 } }
    ]
  }, 7);
  assert.equal(monthly[0].spent, 19);
  assert.deepEqual(monthly[0].parts, { ECS: 14, CDT: 5 });

  // 4. app.js formatMoneyPrecise, formatUsdApproxFromCny, billingFooterCurrencyNote
  const moneyMatch = appJs.match(/const formatMoneyPrecise = [\s\S]*?const healthStateLabel =/);
  const fnMatch = appJs.match(/const isFiniteMoney = [\s\S]*?const refreshingFxRate =/);
  const footerMatch = appJs.match(/const billingCurrencySuffix = [\s\S]*?const formatBillingAmount =/);
  assert.ok(moneyMatch && fnMatch && footerMatch);
  const code = [
    fnMatch[0].replace(/const refreshingFxRate =$/, ''),
    footerMatch[0].replace(/const formatBillingAmount =$/, ''),
    moneyMatch[0].replace(/const healthStateLabel =$/, ''),
    'module.exports = { isFiniteMoney, formatCnyApprox, formatUsdApproxFromCny, billingCurrencySuffix, billingFooterCurrencyNote, formatMoneyPrecise };'
  ].join('\n');
  const prevBD = globalThis.ECSBillingDisplay;
  globalThis.ECSBillingDisplay = BillingDisplay;
  try {
    const sb = {
      module: { exports: {} },
      API: require('../static/js/api.js'),
      effectiveUsdRate: { value: 7.2 },
      extra: { insights: { rate: { source: 'CFETS 中间价' } } },
      accountTotal: { value: { rate: { source: '参考' } } },
      siteDefaultCurrency: (st) => (st === 'china' || st === 'domestic') ? 'CNY' : 'USD'
    };
    vm.runInNewContext(code, sb);
    const { formatMoneyPrecise, formatUsdApproxFromCny, billingCurrencySuffix, billingFooterCurrencyNote } = sb.module.exports;

    for (const bad of [null, undefined, '', '   ', false, true, NaN, Infinity, 'abc']) {
      assert.equal(formatMoneyPrecise(bad, 'USD', true), '—', `bad value ${String(bad)} must return — without code`);
    }
    assert.equal(formatMoneyPrecise(1.25, 'CNY', true), '¥1.25 CNY');
    assert.equal(formatMoneyPrecise(0.42, 'USD', true), '$0.420 USD');
    assert.equal(formatMoneyPrecise(10, 'HKD', true), 'HKD 10.00', 'must not double-print third currency');
    assert.equal(formatMoneyPrecise(-1.5, 'cny', true), '-¥1.50 CNY');
    assert.equal(formatMoneyPrecise(-0.00001, 'USD'), '$0.0000');

    assert.equal(formatUsdApproxFromCny(0.01), '约 <$0.01 USD');
    assert.equal(formatUsdApproxFromCny(-0.01), '约 -<$0.01 USD');
    assert.equal(formatUsdApproxFromCny(0), '约 $0.00 USD');
    assert.equal(formatUsdApproxFromCny(-0), '约 $0.00 USD');
    assert.equal(formatUsdApproxFromCny(-72), '约 -$10.00 USD');

    assert.equal(billingCurrencySuffix(3.56, 'USD'), ' USD');
    assert.equal(billingCurrencySuffix(10, 'HKD'), '');
    assert.equal(billingCurrencySuffix(NaN, 'USD'), '');

    assert.equal(billingFooterCurrencyNote({ billing: { cost_currency: 'CNY' } }), '币种：人民币 (CNY)');
    assert.equal(billingFooterCurrencyNote({ billing: { cost_currency: 'HKD' } }), '币种：HKD');
    assert.equal(billingFooterCurrencyNote({ billing: { cost_currency: 'JPY' } }), '币种：JPY');
    assert.match(billingFooterCurrencyNote({ billing: { cost_currency: 'USD' } }), /参考汇率：CFETS 中间价 1 USD ≈ 7\.2000 CNY/);
  } finally {
    globalThis.ECSBillingDisplay = prevBD;
  }

  // 5. Template checks: no hand-rolled USD->CNY formulas, no double-printed codes, daily cost finite guard, budget remaining guard
  assert.ok(!tpl.includes('* effectiveUsdRate'), 'no hand-rolled inline USD->CNY formulas should remain in template.html');
  assert.ok(!tpl.includes('formatMoneyPrecise(val, cur) }} {{ cur }}'));
  assert.ok(!tpl.includes('formatMoneyPrecise(priceQuote.data.tradePrice, priceQuote.data.currency) }} {{ priceQuote.data.currency }}'));
  assert.ok(tpl.includes('billingFooterCurrencyNote(billingModalAcc)'));
  assert.ok(tpl.includes('Number.isFinite(Number(c.amount))'));
  assert.ok(tpl.includes('isFiniteMoney(acc.billing?.monthly_cost)'));
  assert.ok(!appJs.includes('billCurr === \'CNY\' && curr === \'USD\' ? raw / usdRate : raw'), 'wizardCoverageEstimate must not mix third currencies 1:1');
});

test('P1-F6 + P1-F7 + P1-F9: widened desktop account money columns, zero F5 topbar jump & WCAG AA >= 4.5:1 across all 24 themes', () => {
  // P1-F6: widened columns 4 & 5 and no mid-number break
  assert.ok(themesCss.includes('124px 146px 284px'));
  assert.ok(themesCss.includes('108px 128px 236px'));
  assert.ok(themesCss.includes('96px 114px 172px'));
  assert.ok(themesCss.includes('.account-book .book-money strong { display: block; overflow-wrap: break-word; word-break: keep-all; }'));

  // P1-F7: F5 topbar .safe-export slot lock
  assert.ok(tpl.includes('v-if="instances.length || booting || !initialDataLoaded" class="tool safe-export"'));
  assert.ok(tpl.includes("':class':") || tpl.includes(":class=\"{'tool-slot-hidden': booting || !initialDataLoaded || !instances.length || activeTab!=='dashboard'}\""));
  assert.ok(tpl.includes(":tabindex=\"!booting && initialDataLoaded && instances.length && activeTab==='dashboard' ? 0 : -1\""));

  // P1-F9: No opacity degradation on .cost-pair .cost-sub or .cost-pair em
  assert.doesNotMatch(appCss, /\.cost-pair\s+(?:\.cost-sub|em)\{[^}]*opacity:/);
  assert.doesNotMatch(themesCss, /\.cost-pair\s+(?:\.cost-sub|em)\s*\{[^}]*opacity:/);
  assert.ok(themesCss.includes('--bill-ink: color-mix(in srgb, var(--sky) 82%, #000);'));

  // Mathematical WCAG 2.1 contrast check across ALL 12 light + 12 dark themes parsed directly from CSS
  const parseHex = (h) => { const s = h.replace('#', ''); return [0, 2, 4].map((i) => parseInt(s.slice(i, i + 2), 16)); };
  const mix = (c1, pct, c2) => { const p = pct / 100; return c1.map((v, i) => v * p + c2[i] * (1 - p)); };
  const lum = (rgb) => {
    const a = rgb.map((v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); });
    return 0.2126 * a[0] + 0.7152 * a[1] + 0.0722 * a[2];
  };
  const cr = (a, b) => { const l1 = lum(a), l2 = lum(b); return (Math.max(l1, l2) + 0.05) / (Math.min(l1, l2) + 0.05); };

  // Classic light & dark
  const classicLightBg = appCss.match(/:root\{--bill-bg:(#[0-9a-f]{6});--bill-border:[^;]+;--bill-ink:(#[0-9a-f]{6})\}/i);
  const classicDarkBg = appCss.match(/\[data-theme=dark\]\{--bill-bg:(#[0-9a-f]{6});--bill-border:[^;]+;--bill-ink:(#[0-9a-f]{6})\}/i);
  assert.ok(classicLightBg && classicDarkBg, 'classic bill tokens must exist');
  assert.ok(cr(parseHex(classicLightBg[2]), parseHex(classicLightBg[1])) >= 4.5, 'classic light contrast >= 4.5');
  assert.ok(cr(parseHex(classicDarkBg[2]), parseHex(classicDarkBg[1])) >= 4.5, 'classic dark contrast >= 4.5');

  const styles = ['minimal', 'tech', 'flat', 'apple', 'aurora', 'cyber', 'inkgold', 'botanical', 'oceanic', 'sakura', 'shadcn'];
  for (const id of styles) {
    const lBlock = themesCss.match(new RegExp(`:root\\[data-style="${id}"\\]\\s*\\{([\\s\\S]*?)\\}`));
    const dBlock = themesCss.match(new RegExp(`:root\\[data-style="${id}"\\]\\[data-theme="dark"\\]\\s*\\{([\\s\\S]*?)\\}`));
    assert.ok(lBlock && dBlock, `theme blocks for ${id} must exist`);
    const grab = (blk, name) => blk.match(new RegExp(`--${name}:\\s*(#[0-9a-f]{6})`, 'i'))[1];

    const lPanel = parseHex('#ffffff');
    const lSky = parseHex(grab(lBlock[1], 'sky'));
    const lInk = parseHex(grab(lBlock[1], 'ink'));
    const lBillBg = id === 'shadcn' ? lPanel : mix(lSky, 9, lPanel);
    const lBillInk = id === 'shadcn' ? lInk : mix(lSky, 82, [0, 0, 0]);
    const lRatio = cr(lBillInk, lBillBg);
    assert.ok(lRatio >= 4.5, `${id} light contrast ${lRatio.toFixed(2)} must be >= 4.5`);

    const dBg = parseHex(grab(dBlock[1], 'bg'));
    const dInk = parseHex(grab(dBlock[1], 'ink'));
    const dSky = parseHex(grab(dBlock[1], 'sky'));
    const dPanel = mix(dBg, 94, dInk);
    const dBillBg = id === 'shadcn' ? dPanel : mix(dSky, 9, dPanel);
    const dBillInk = id === 'shadcn' ? dInk : dSky;
    const dRatio = cr(dBillInk, dBillBg);
    assert.ok(dRatio >= 4.5, `${id} dark contrast ${dRatio.toFixed(2)} must be >= 4.5`);
  }
});

test('P1-F8 + P2-F3..F8 + P3-F1..F4: sequence guards, logout wipe, privacy-safe toasts, batch failures & backend controls', () => {
  // P1-F8: all new sequence counters declared & bumped on logout
  const newSeqs = [
    'configSeq', 'statusSeq', 'rotationSeq', 'keepaliveSeq', 'dnsSeq', 'spotTplSeq',
    'apiKeySeq', 'sessionSeq', 'passkeySeq', 'accountAssetsSeq', 'orphanSeq',
    'batchAuditSeq', 'priceQuoteSeq', 'spotRadarSeq', 'createDiskSeq', 'budgetSimSeq',
    'accountTestSeq', 'caExecSeq', 'fxRateSeq'
  ];
  const logoutMatch = appJs.match(/const handleLogoutLocal = \(\) => \{[\s\S]*?^\s{6}\};/m);
  assert.ok(logoutMatch, 'handleLogoutLocal must exist');
  for (const s of newSeqs) {
    assert.match(appJs, new RegExp(`let\\s+${s}\\s*=\\s*0`), `${s} must be declared`);
    assert.ok(logoutMatch[0].includes(`${s}++`), `handleLogoutLocal must bump ${s}`);
  }
  assert.ok(logoutMatch[0].includes('clearProbeModalSensitive()'));
  assert.ok(logoutMatch[0].includes('clearAccountModalSensitive()'));
  assert.ok(logoutMatch[0].includes("spotModal.form.loginPassword = ''"));
  assert.ok(logoutMatch[0].includes("opsModal.attr.password = ''"));
  assert.ok(logoutMatch[0].includes("opsModal.reinstall.password = ''"));

  // P2-F4: saveAccountModal matches by editGroupKey & uses cloned nextAccounts
  const saveAccMatch = appJs.match(/const saveAccountModal = async[\s\S]*?^\s{6}\};/m);
  assert.ok(saveAccMatch);
  assert.ok(saveAccMatch[0].includes('a.groupKey === accountModal.editGroupKey'));
  assert.ok(saveAccMatch[0].includes("persistConfig('账号配置已保存并同步实例', 'accounts', nextAccounts)"));
  assert.ok(!saveAccMatch[0].includes('config.value.Accounts.splice('), 'saveAccountModal must never mutate live config.value.Accounts before save');

  // P2-F5: createModal clears priceQuote.data on disk/bw/ip/spotDuration/zoneId changes
  for (const field of ['systemDiskCategory', 'systemDiskSize', 'internetMaxBandwidthOut', 'publicIpMode', 'spotDuration', 'zoneId']) {
    assert.ok(appJs.includes(`createModal.form.${field}`), `createModal quote watcher must watch ${field}`);
  }

  // P2-F3: privacy-safe Toast option
  assert.ok(tpl.includes('v-if="visibleToasts.length" class="toast-tray"'));
  assert.ok(tpl.includes('data-share-safe @click="dismissToast(t.id)"'));
  assert.ok(appJs.includes('if (privacy.value && loggedIn.value && !shareSafe) return;'));

  // P2-F6: batch failure visibility keeps failed IDs selected & shows inline list
  assert.ok(appJs.includes('selectedInstanceIds.value = failedIds;'));
  assert.ok(tpl.includes('v-if="activeTab===\'instances\' && !privacy && batchFailures.length"'));
  assert.ok(tpl.includes('bf.label') && tpl.includes('bf.message'));

  // P2-F7: exposed already-built backend UI controls
  assert.ok(tpl.includes('probeModal.headerInstallCmd') && tpl.includes('probeModal.useHeaderCmd'));
  assert.ok(tpl.includes('v-model.trim="sgModal.form.description"') && tpl.includes('v-model="sgModal.form.policy"') && tpl.includes('v-model.number="sgModal.form.priority"'));
  assert.ok(tpl.includes('v-model.number="opsModal.reinstall.systemDiskSize"'));
  assert.ok(tpl.includes('aria-label="复合月费统计口径"') && tpl.includes('aria-label="复合月费刷新频率"'));
  assert.ok(tpl.includes('v-model.number="rotationModal.form.hcTimeoutSec"'));

  // P3-F1: trailing " · " guarded when FX date is empty
  assert.equal((tpl.match(/<template v-if="insights\.rate\.date \|\| accountTotal\.rate\?\.date"> · \{\{ insights\.rate\.date \|\| accountTotal\.rate\?\.date \}\}<\/template>/g) || []).length, 2);

  // P3-F2: ICMP disables portRange with placeholder
  assert.ok(tpl.includes(":disabled=\"sgModal.form.ipProtocol === 'icmp'\"") && tpl.includes('-1/-1 (ICMP 无需端口)'));

  // P3-F3: extra initialized right after billingSummary (no 4400-line TDZ gap)
  const billingPos = appJs.indexOf('const billingSummary = computed(');
  const extraPos = appJs.indexOf('extra = window.ECSInsights.setup(');
  const retPos = appJs.lastIndexOf('      return {');
  assert.ok(billingPos > 0 && extraPos > billingPos && (extraPos - billingPos) < 1000, 'extra must be initialized immediately after billingSummary');
  assert.ok(retPos - extraPos > 100000, 'extra must no longer sit at the bottom of setup()');

  // P3-F4: spotPriceLimit inputs use step="0.0001", explicit currency unit & RMB approx
  assert.equal((tpl.match(/step="0\.0001"[^>]*spotPriceLimit|spotPriceLimit[^>]*step="0\.0001"/g) || []).length, 2);
  assert.ok(tpl.includes('({{ createModalCurrency }}/h)') && tpl.includes('({{ spotModalCurrency }}/h)'));
  assert.ok(tpl.includes("formatCnyApprox(createModal.form.spotPriceLimit, 'USD')") && tpl.includes("formatCnyApprox(spotModal.form.spotPriceLimit, 'USD')"));
});
