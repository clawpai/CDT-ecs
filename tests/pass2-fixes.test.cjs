'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const root = path.join(__dirname, '..');
const tpl = fs.readFileSync(path.join(root, 'template.html'), 'utf8');
const appJs = fs.readFileSync(path.join(root, 'static/js/app.js'), 'utf8');

test('P1-1: monotonic request sequence guards protect operational modals against stale responses', () => {
  for (const seqVar of ['probeSeq', 'sgSeq', 'wizardPreflightSeq', 'eipPreviewSeq', 'caSeq', 'opsSnapSeq']) {
    assert.match(appJs, new RegExp(`let\\s+${seqVar}\\s*=\\s*0`), `app.js must declare monotonic counter ${seqVar}`);
  }

  // openProbeModal + closeProbeModal + disabled buttons in template.html
  const openProbeMatch = appJs.match(/const openProbeModal = async[\s\S]*?^\s{6}\};/m);
  assert.ok(openProbeMatch, 'openProbeModal should exist');
  assert.ok(openProbeMatch[0].includes('const seq = ++probeSeq;'), 'openProbeModal must bump probeSeq');
  assert.ok(openProbeMatch[0].includes('seq !== probeSeq'), 'openProbeModal must ignore stale responses');
  assert.ok(openProbeMatch[0].includes('if (seq === probeSeq) probeModal.loading = false'), 'openProbeModal must clear loading only on matching seq');
  assert.ok(appJs.includes('const closeProbeModal = () => {'), 'closeProbeModal helper should exist');
  assert.ok(tpl.includes(':disabled="probeModal.loading" @click="removeProbe"'), '删除探针 must be disabled while probeModal.loading');
  assert.ok(tpl.includes(':disabled="probeModal.loading" @click="generateProbeToken(true)"'), '重置密钥 must be disabled while probeModal.loading');

  // loadSGRules
  const sgMatch = appJs.match(/const loadSGRules = async[\s\S]*?^\s{6}\};/m);
  assert.ok(sgMatch, 'loadSGRules should exist');
  assert.ok(sgMatch[0].includes('const seq = ++sgSeq;'), 'loadSGRules must bump sgSeq');
  assert.ok(sgMatch[0].includes('seq !== sgSeq'), 'loadSGRules must ignore stale responses');
  assert.ok(sgMatch[0].includes('sgModal.direction !== dir'), 'loadSGRules must guard direction changes');
  assert.ok(sgMatch[0].includes('if (seq === sgSeq) sgModal.loading = false'), 'loadSGRules must clear loading only on matching seq');

  // runWizardPreflight
  const preflightMatch = appJs.match(/const runWizardPreflight = async[\s\S]*?^\s{6}\};/m);
  assert.ok(preflightMatch, 'runWizardPreflight should exist');
  assert.ok(preflightMatch[0].includes('const seq = ++wizardPreflightSeq;'), 'runWizardPreflight must bump wizardPreflightSeq');
  assert.ok(preflightMatch[0].includes('seq !== wizardPreflightSeq'), 'runWizardPreflight must ignore stale responses');
  assert.ok(preflightMatch[0].includes('if (seq === wizardPreflightSeq)'), 'runWizardPreflight must clear preflighting only on matching seq');

  // replaceInstanceIP, refreshEipPreview, closeEipModal share eipPreviewSeq
  const closeEipMatch = appJs.match(/const closeEipModal = \(\) => \{[\s\S]*?^\s{6}\};/m);
  assert.ok(closeEipMatch && closeEipMatch[0].includes('eipPreviewSeq++'), 'closeEipModal must bump eipPreviewSeq');
  const replaceEipMatch = appJs.match(/const replaceInstanceIP = async[\s\S]*?^\s{6}\};/m);
  assert.ok(replaceEipMatch && replaceEipMatch[0].includes('const seq = ++eipPreviewSeq;') && replaceEipMatch[0].includes('seq !== eipPreviewSeq') && replaceEipMatch[0].includes('if (seq === eipPreviewSeq) eipModal.loading = false'), 'replaceInstanceIP must guard with eipPreviewSeq');
  const refreshEipMatch = appJs.match(/const refreshEipPreview = async[\s\S]*?^\s{6}\};/m);
  assert.ok(refreshEipMatch && refreshEipMatch[0].includes('const seq = ++eipPreviewSeq;') && refreshEipMatch[0].includes('seq !== eipPreviewSeq') && refreshEipMatch[0].includes('if (seq === eipPreviewSeq) eipModal.loading = false'), 'refreshEipPreview must guard with eipPreviewSeq');

  // openCAModal & loadOpsSnapshots
  const caMatch = appJs.match(/const openCAModal = async[\s\S]*?^\s{6}\};/m);
  assert.ok(caMatch && caMatch[0].includes('const seq = ++caSeq;') && caMatch[0].includes('seq !== caSeq') && caMatch[0].includes('if (seq === caSeq) caModal.loading = false'), 'openCAModal must guard with caSeq');
  const opsSnapMatch = appJs.match(/const loadOpsSnapshots = async[\s\S]*?^\s{6}\};/m);
  assert.ok(opsSnapMatch && opsSnapMatch[0].includes('const seq = ++opsSnapSeq;') && opsSnapMatch[0].includes('seq !== opsSnapSeq') && opsSnapMatch[0].includes('if (seq === opsSnapSeq) opsModal.loadingSnaps = false'), 'loadOpsSnapshots must guard with opsSnapSeq');
});

test('P1-2 & P1-3: null parts guard, createModal/spotModal stale resets & busy-guard enforcement', () => {
  // P1-2: template.html null parts guard
  assert.ok(tpl.includes("Object.keys(c.parts || {}).join('、')"), 'template.html daily cost row must guard null c.parts');
  assert.ok(!tpl.includes("Object.keys(c.parts).join('、')"), 'unprotected Object.keys(c.parts) must not remain');

  // P1-3: createModal resets + pickingSpotRadar preservation + busy guards + editSpotTemplate reset
  const openCreateMatch = appJs.match(/const openCreateModal = \(\) => \{[\s\S]*?^\s{6}\};/m);
  assert.ok(openCreateMatch && openCreateMatch[0].includes("createModal.diskOptions = [{ value: 'cloud_essd_entry'"), 'openCreateModal must reset createModal.diskOptions');

  const acctChangeMatch = appJs.match(/const onCreateAccountChange = \(\) => \{[\s\S]*?^\s{6}\};/m);
  assert.ok(acctChangeMatch, 'onCreateAccountChange should exist');
  assert.ok(acctChangeMatch[0].includes("createModal.diskOptions = [{ value: 'cloud_essd_entry'"), 'onCreateAccountChange must reset diskOptions');
  assert.ok(acctChangeMatch[0].includes("priceQuote.data = null") && acctChangeMatch[0].includes("spotRadar.items = []"), 'onCreateAccountChange must clear priceQuote and spotRadar');

  const selectRadarMatch = appJs.match(/const selectSpotRadarZone = async[\s\S]*?^\s{6}\};/m);
  assert.ok(selectRadarMatch && selectRadarMatch[0].includes('pickingSpotRadar = true') && selectRadarMatch[0].includes('pickingSpotRadar = false'), 'selectSpotRadarZone must preserve spotRadar items using pickingSpotRadar guard');

  const editSpotMatch = appJs.match(/const editSpotTemplate = [\s\S]*?^\s{6}\};/m);
  assert.ok(editSpotMatch && editSpotMatch[0].includes("spotRadar.items = []; spotRadar.error = '';"), 'editSpotTemplate must clear stale spotRadar items/error');

  // createModal busy-disabled buttons in template.html
  assert.ok(tpl.includes('<button class="btn btn-ghost btn-xs" :disabled="createModal.busy" @click="closeCreateModal" aria-label="关闭">'), 'createModal close X must be disabled while busy');
  assert.ok(tpl.includes('<button v-if="createModal.step === 2" class="btn" :disabled="createModal.busy" @click="createModal.step = 1">'), 'createModal 返回修改 must be disabled while busy');
  assert.ok(tpl.includes('<button class="btn" :disabled="createModal.busy" @click="closeCreateModal">{{ createModal.step === 3 ? \'关闭\' : \'取消\' }}</button>'), 'createModal 取消/关闭 must be disabled while busy');
});

test('P1-4: China domestic defaults and site-aware currency derivation across rotation modal and wizard', () => {
  // Execute real siteDefaultCurrency & rotationGroupCurrency via vm
  const helperMatch = appJs.match(/const siteDefaultCurrency = [\s\S]*?const resolvedRotationCurrency =/);
  assert.ok(helperMatch, 'siteDefaultCurrency & rotationGroupCurrency helpers must exist');
  const helperCode = helperMatch[0].replace(/const resolvedRotationCurrency =$/, '')
    + '\nmodule.exports = { siteDefaultCurrency, rotationGroupCurrency };';
  const sandbox = {
    module: { exports: {} },
    config: { value: { Accounts: [{ groupKey: 'cn1', siteType: 'china' }] } },
    instances: { value: [{ id: 101, groupKey: 'cn1' }, { id: 202, groupKey: 'intl1' }] }
  };
  vm.runInNewContext(helperCode, sandbox);
  const { siteDefaultCurrency, rotationGroupCurrency } = sandbox.module.exports;

  assert.equal(siteDefaultCurrency('china'), 'CNY');
  assert.equal(siteDefaultCurrency('domestic'), 'CNY');
  assert.equal(siteDefaultCurrency('international'), 'USD');
  assert.equal(siteDefaultCurrency(''), 'USD');

  assert.equal(rotationGroupCurrency({ plan: { budgetCurrency: 'CNY' }, members: [] }), 'CNY');
  assert.equal(rotationGroupCurrency({ plan: { budgetCurrency: '' }, members: [{ accountId: 101 }] }), 'CNY');
  assert.equal(rotationGroupCurrency({ plan: { budgetCurrency: '' }, members: [] }), 'CNY', 'all-China accounts fallback');
  assert.equal(rotationGroupCurrency({ plan: { budgetCurrency: '' }, members: [{ accountId: 202, siteType: 'international' }] }), 'USD');
  assert.equal(rotationGroupCurrency({ plan: { budgetCurrency: '' }, poolSummary: { budgetCurrency: 'CNY' }, members: [] }), 'CNY');

  // openRotationModal uses defaultBudget instead of hardcoded 0.42
  const openRotMatch = appJs.match(/const openRotationModal = [\s\S]*?^\s{6}\};/m);
  assert.ok(openRotMatch, 'openRotationModal should exist');
  assert.ok(openRotMatch[0].includes('budgetLimit: Number(rg.plan?.budgetLimit) || defaultBudget'), 'openRotationModal must use site-aware defaultBudget for budgetLimit');
  assert.ok(openRotMatch[0].includes('triggerBudgetLimit: tBudget > 0 ? tBudget : defaultBudget'), 'openRotationModal must use site-aware defaultBudget for triggerBudgetLimit');
  assert.ok(tpl.includes(":placeholder=\"resolvedRotationCurrency==='CNY'?'5':'0.42'\""), 'rotationModal triggerBudgetLimit placeholder must reflect currency');

  // openRotationWizard defaults all-China accounts from intl_budget_05 to custom_budget
  const openWizMatch = appJs.match(/const openRotationWizard = [\s\S]*?^\s{6}\};/m);
  assert.ok(openWizMatch, 'openRotationWizard should exist');
  assert.ok(openWizMatch[0].includes("a.siteType === 'china' || a.siteType === 'domestic'"), 'openRotationWizard must detect all-China accounts');
  assert.ok(openWizMatch[0].includes("'custom_budget'"), 'openRotationWizard must switch all-China default to custom_budget');

  // resolvedWizardCurrency has all-China fallback
  const wizCurrMatch = appJs.match(/const resolvedWizardCurrency = computed\(\(\) => \{[\s\S]*?^\s{6}\}\);/m);
  assert.ok(wizCurrMatch && wizCurrMatch[0].includes("accs.every((a) => a.siteType === 'china' || a.siteType === 'domestic')) return 'CNY'"), 'resolvedWizardCurrency must include all-China fallback');

  // No hardcoded USD/international fallback in rotation cards, wizard step 2, or wizardCoverageEstimate
  assert.ok(!tpl.includes("rg.poolSummary?.budgetCurrency || rg.plan?.budgetCurrency || 'USD'"), 'rotation cards must use site-aware rotationGroupCurrency(rg)');
  assert.ok(tpl.includes('formatMoneyPrecise(rg.plan.triggerBudgetLimit, rotationGroupCurrency(rg))'));
  assert.ok(tpl.includes('formatMoneyPrecise(rg.plan?.budgetLimit, rotationGroupCurrency(rg))'));
  assert.ok(tpl.includes('siteDefaultCurrency(config.Accounts.find(a=>a.groupKey===inst.groupKey)?.siteType || inst.siteType)'), 'wizard Step 2 cost must derive fallback currency from siteType');
  const covMatch = appJs.match(/const wizardCoverageEstimate = computed\(\(\) => \{[\s\S]*?^\s{6}\}\);/m);
  assert.ok(covMatch && !covMatch[0].includes("|| 'international'") && covMatch[0].includes('siteDefaultCurrency(site)'), 'wizardCoverageEstimate must use site-aware currency derivation');
});

test('P1-5, P1-6 & P2 polish fixes: deferred revokeObjectURL, tab watcher error catching, privacy masks, opsModal resets & composite budget simulation', () => {
  // P1-5: createBackup defers URL.revokeObjectURL
  const backupMatch = appJs.match(/const createBackup = async[\s\S]*?^\s{6}\};/m);
  assert.ok(backupMatch && backupMatch[0].includes('setTimeout(() => URL.revokeObjectURL(a.href), 15000)'), 'createBackup must defer URL.revokeObjectURL');
  assert.ok(!appJs.includes('\n          URL.revokeObjectURL(a.href);'), 'no synchronous URL.revokeObjectURL should remain in createBackup');

  // P1-6: tab watchers catch rejected promises cleanly
  const activeWatchMatch = appJs.match(/watch\(activeTab, async \(tab\) => \{[\s\S]*?^\s{6}\}\);/m);
  assert.ok(activeWatchMatch, 'watch(activeTab) should exist');
  assert.ok(activeWatchMatch[0].includes('Promise.allSettled([fetchRotationGroups(), fetchSpotTemplates(), fetchKeepalives(), fetchDNSRecords()])'));
  assert.ok(activeWatchMatch[0].includes('Promise.allSettled([fetchDNSRecords(), fetchRotationGroups()])'));
  assert.ok(activeWatchMatch[0].includes('fetchAPIKeys().catch(() => {})'));
  assert.ok(activeWatchMatch[0].includes('Promise.allSettled([fetchSessions(), fetchPasskeys()])'));

  const subWatchMatch = appJs.match(/watch\(settingsSubTab, async \(sub\) => \{[\s\S]*?^\s{6}\}\);/m);
  assert.ok(subWatchMatch, 'watch(settingsSubTab) should exist');
  assert.ok(subWatchMatch[0].includes('Promise.allSettled([fetchDNSRecords(), fetchRotationGroups()])'));
  assert.ok(subWatchMatch[0].includes('fetchAPIKeys().catch(() => {})'));
  assert.ok(subWatchMatch[0].includes('Promise.allSettled([fetchSessions(), fetchPasskeys()])'));

  // P2-1: prepaid daysLeft handles negative and zero days cleanly
  assert.ok(tpl.includes("ep.daysLeft < 0 ? '已过期 / 待核实' : ep.daysLeft === 0 ? '今日到期' : ('剩余约 ' + ep.daysLeft + ' 天')"), 'prepaid ECS badge must handle expired and zero-day states');

  // P2-3: privacy masks on drawer autoReleaseTime, expiredTime, and Accounts overflow menu
  assert.ok(tpl.includes('label="定时释放时间已打码"') && tpl.includes('label="到期日期已打码"'), 'Instance Drawer must mask autoReleaseTime and expiredTime in privacy mode');
  assert.ok(tpl.includes('<button v-if="!privacy" class="book-options"'), 'Accounts overflow button must be gated by !privacy');
  assert.ok(!tpl.includes('class="book-options" :aria-expanded="menuAccount===idx" aria-label="更多账号操作" data-share-safe'), 'Accounts overflow button must not carry data-share-safe');

  // P2-5: openOpsModal resets form defaults
  const openOpsMatch = appJs.match(/const openOpsModal = async[\s\S]*?^\s{6}\};/m);
  assert.ok(openOpsMatch, 'openOpsModal should exist');
  for (const resetLine of [
    'opsModal.release.afterHours = 6;',
    'opsModal.snap.retentionDays = 3;',
    "opsModal.reinstall.osKey = 'debian_12';",
    'opsModal.reinstall.systemDiskSize = 0;'
  ]) {
    assert.ok(openOpsMatch[0].includes(resetLine), `openOpsModal must reset ${resetLine}`);
  }

  // P2-6: composite budget simulation enabled on rotation cards & runBudgetSimulation passes triggerBudgetLimit
  assert.ok(tpl.includes("v-if=\"rg.mode==='budget' || (rg.mode==='composite' && rg.plan?.triggerBudgetLimit > 0)\" class=\"btn btn-xs\" @click=\"runBudgetSimulation(rg)\""), 'rotation cards must expose 预算推演 for composite groups with triggerBudgetLimit');
  const simMatch = appJs.match(/const runBudgetSimulation = async[\s\S]*?^\s{6}\};/m);
  assert.ok(simMatch && simMatch[0].includes("wizardModal.form.mode === 'composite' ? wizardModal.form.triggerBudgetLimit : wizardModal.form.budgetLimit"), 'runBudgetSimulation must pass triggerBudgetLimit for composite mode');
});

test('Currency clarity, live FX refresh, RMB/USD conversion helpers & responsive CSS', () => {
  const api = require('../static/js/api.js');
  const billingDisplay = require('../static/billing-display.js');
  const insightsJs = fs.readFileSync(path.join(root, 'static/js/insights.js'), 'utf8');
  const appCss = fs.readFileSync(path.join(root, 'static/css/app.css'), 'utf8');
  const themesCss = fs.readFileSync(path.join(root, 'static/css/themes.css'), 'utf8');

  // 1. Setup return exports all new currency & FX symbols
  const retIdx = appJs.lastIndexOf('      return {');
  assert.ok(retIdx > 0, 'app.js setup return block must exist');
  const retBlock = appJs.slice(retIdx);
  for (const sym of [
    'refreshFxRateNow', 'refreshingFxRate',
    'formatCurrencyWithCode', 'formatCnyApprox', 'formatUsdApproxFromCny',
    'effectiveUsdRate'
  ]) {
    assert.ok(new RegExp(`\\b${sym}\\b`).test(retBlock), `app.js setup() must export ${sym}`);
  }

  // 2. Execute real currency conversion helpers from app.js in vm
  const fnMatch = appJs.match(/const formatCurrencyValue = [\s\S]*?const refreshingFxRate =/);
  assert.ok(fnMatch, 'currency helper block must exist in app.js');
  const fnCode = fnMatch[0].replace(/const refreshingFxRate =$/, '')
    + '\nmodule.exports = { formatCurrencyValue, formatCurrencyWithCode, formatCnyApprox, formatUsdApproxFromCny };';
  const prevBD = globalThis.ECSBillingDisplay;
  globalThis.ECSBillingDisplay = billingDisplay;
  try {
    const sandbox = {
      module: { exports: {} },
      API: api,
      effectiveUsdRate: { value: 7.2 }
    };
    vm.runInNewContext(fnCode, sandbox);
    const { formatCurrencyWithCode, formatCnyApprox, formatUsdApproxFromCny } = sandbox.module.exports;

    assert.equal(formatCurrencyWithCode(0.31, 'USD'), '$0.31 USD');
    assert.equal(formatCurrencyWithCode(12.4, 'CNY'), '¥12.4 CNY');
    assert.equal(formatCurrencyWithCode(12.5, 'HKD'), 'HKD 12.5', 'must not duplicate non-USD/CNY currency code');
    assert.equal(formatCurrencyWithCode(null, 'USD'), '--');
    assert.equal(formatCurrencyWithCode('', 'CNY'), '--');

    assert.equal(formatCnyApprox(1, 'USD'), '约 ¥7.20 人民币');
    assert.equal(formatCnyApprox(1, 'USD', true), '约 ¥7.20');
    assert.equal(formatCnyApprox(0.0005, 'USD'), '约 <¥0.01 人民币');
    assert.equal(formatCnyApprox(0.0005, 'USD', true), '约 <¥0.01');
    assert.equal(formatCnyApprox(10, 'CNY'), '');
    assert.equal(formatCnyApprox(null, 'USD'), '');
    assert.equal(formatCnyApprox('', 'USD'), '');

    assert.equal(formatUsdApproxFromCny(72), '约 $10.00 USD');
    assert.equal(formatUsdApproxFromCny(null), '');
  } finally {
    globalThis.ECSBillingDisplay = prevBD;
  }

  // 3. Softened protectionGradeMeta('risk'), live rate wired into monthlySpend & refreshFxRateNow
  assert.ok(appJs.includes("risk: { label: '云端监控 · 高带宽', cls: 'tag-muted' }"), 'protectionGradeMeta risk badge must be softened');
  assert.ok(appJs.includes("extra.insights.rate?.usd > 0 ? extra.insights.rate : null"), 'monthlySpend callers must pass live insights.rate');
  const fxMatch = appJs.match(/const refreshFxRateNow = async[\s\S]*?^\s{6}\};/m);
  assert.ok(fxMatch, 'refreshFxRateNow must exist');
  assert.ok(fxMatch[0].includes("API.postJSON('refresh_fx_rate', {})"), 'refreshFxRateNow must call refresh_fx_rate');
  assert.ok(fxMatch[0].includes('extra.insights.rate = nextRate'), 'refreshFxRateNow must update extra.insights.rate');
  assert.ok(fxMatch[0].includes('extra.preferences.value.usd_rate = String(nextRate.usd)'), 'refreshFxRateNow must sync preferences.usd_rate');
  assert.ok(fxMatch[0].includes('acc.rate = { ...nextRate }'), 'refreshFxRateNow must update config.Accounts rate copies');

  // 4. insights.js initializes auto_rate default '1' cleanly and preserves backend override
  assert.ok(insightsJs.includes("const preferences=ref({auto_rate:'1'})"), 'insights.js must initialize default auto_rate cleanly');
  assert.ok(insightsJs.includes("const nextOptions={auto_rate:'1',...res.options}"), 'insights.js must default auto_rate to 1 when absent while honoring backend values');

  // 5. Template displays original currency + RMB/USD conversions & FX refresh controls everywhere
  assert.ok(tpl.includes('<em v-if="billingSummary.converted">折合人民币</em><em v-else>人民币</em>'), 'Dashboard cost-pair must clearly state RMB conversion');
  assert.ok(tpl.includes('class="cost-sub">{{billingSummary.rawSummary}}</span>'), 'Dashboard cost-pair must display rawSummary');
  assert.ok(tpl.includes('class="cost-sub">{{billingSummary.avgSubLabel}}</span>'), 'Dashboard cost-pair must display avgSubLabel');
  assert.ok(tpl.includes('class="cost-sub">{{ accountTotal.rawSummary }}</small>'), 'Accounts ribbon must display rawSummary');
  assert.ok(tpl.includes('class="cost-sub">{{ accountTotal.avgSubLabel }}</small>'), 'Accounts ribbon must display avgSubLabel');
  assert.ok(tpl.includes('formatUsdApproxFromCny(projectedCost)'), 'Accounts ribbon must display USD approx for projectedCost when pureUSD');
  assert.ok(tpl.includes('class="btn btn-xs exchange-refresh-btn"') && tpl.includes('@click="refreshFxRateNow"'), 'Accounts ribbon must include live FX refresh button');
  assert.ok(tpl.includes('formatCurrencyWithCode(acc.billing.balance,acc.billing.currency)'), 'Accounts balance must include explicit currency code');
  assert.ok(tpl.includes('formatCurrencyWithCode(acc.billing.monthly_cost,acc.billing.cost_currency||acc.billing.currency)'), 'Accounts monthly cost must include explicit currency code');
  assert.ok(tpl.includes('formatCnyApprox(acc.billing.balance, acc.billing.currency)'), 'Accounts balance must display RMB approx for USD');
  assert.ok(tpl.includes('formatCnyApprox(acc.billing.monthly_cost, acc.billing.cost_currency||acc.billing.currency)'), 'Accounts monthly cost must display RMB approx for USD');
  assert.ok(tpl.includes('自动同步官方参考汇率（中国外汇交易中心 CFETS / 欧洲央行 ECB / 多源容灾）'), 'Settings FX checkbox must describe multi-source official FX sync');
  assert.ok(tpl.includes("{{ refreshingFxRate ? '获取中...' : '立即获取最新报价' }}"), 'Settings FX section must include immediate refresh button');

  // 6. Responsive CSS styles across all 12 themes
  for (const selector of ['.cost-pair .cost-sub', '.account-ribbon .cost-sub', '.cny-equiv', '.exchange-refresh-btn']) {
    assert.ok(appCss.includes(selector), `app.css must style ${selector}`);
    assert.ok(themesCss.includes(selector), `themes.css must style ${selector}`);
  }
  assert.ok(appCss.includes('flex-basis:100%') && themesCss.includes('flex-basis:100%'), 'mobile .cost-pair .cost-sub must wrap onto its own full-width row');
});
