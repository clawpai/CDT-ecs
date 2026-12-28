(function () {
  'use strict';

  const { createApp, ref, reactive, computed, watch, onMounted, onBeforeUnmount, nextTick } = window.Vue;
  const API = window.ECSApi;
  const Charts = window.ECSCharts;
  const ThemeEngine = window.ECSThemes;
  const BillingDisplay = window.ECSBillingDisplay;
  const createSafeStorage = (name) => {
    let storage = null;
    try { storage = window[name] || null; } catch (_) {}
    return {
      getItem(key) { try { return storage?.getItem(key) ?? null; } catch (_) { return null; } },
      setItem(key, value) { try { storage.setItem(key, String(value)); return true; } catch (_) { return false; } },
      removeItem(key) { try { storage?.removeItem(key); } catch (_) {} }
    };
  };
  const localStore = createSafeStorage('localStorage');
  const sessionStore = createSafeStorage('sessionStorage');
  // Scrims are sibling nodes. Keep the opening order even when a dialog is
  // nested over a sheet or appears earlier than its parent in the template.
  const layers = [];
  let titleSequence = 0;
  const activeLayer = () => layers[layers.length - 1];
  const syncLayers = () => {
    const background = document.querySelector('#app > .app-root');
    if (background) background.inert = !!layers.length;
    for (const entry of layers) entry.el.inert = entry !== activeLayer();
  };
  const dialogLayer = {
    mounted(el) {
      const panel = el.querySelector('[role="dialog"]');
      const title = panel.querySelector('h3,h2,.modal-title');
      if (title && !panel.hasAttribute('aria-label')) {
        if (!title.id) title.id = 'layer-title-' + (++titleSequence);
        panel.setAttribute('aria-labelledby', title.id);
      }
      panel.tabIndex = -1;
      layers.push({ el, panel, opener: document.activeElement });
      syncLayers();
      (panel.querySelector('.palette-input') || panel).focus({ preventScroll:true });
    },
    unmounted(el) {
      const idx = layers.findIndex(item => item.el === el);
      if (idx < 0) return;
      const [entry] = layers.splice(idx, 1);
      syncLayers();
      if (idx !== layers.length) return;
      const target = entry.opener?.isConnected && !entry.opener.closest('[inert]')
        ? entry.opener : activeLayer()?.panel;
      target?.focus({ preventScroll:true });
    }
  };
  function containTab(event, panel) {
    const items = Array.from(panel.querySelectorAll(
      'button, a[href], input, select, textarea, summary, [tabindex]'
    )).filter(el => el.tabIndex >= 0 && !el.matches(':disabled') && el.getClientRects().length && getComputedStyle(el).visibility !== 'hidden');
    const first = items[0], last = items[items.length - 1];
    const focus = document.activeElement;
    if (!first || !panel.contains(focus) || focus === panel || focus === (event.shiftKey ? first : last)) {
      event.preventDefault();
      ((event.shiftKey ? last : first) || panel).focus();
    }
  }
  const fallbackLogView = {
    safeMessage: (msg) => String(msg || ''),
    create() {
      const state = reactive({
        tab: 'action', level: 'all', search: '', mergeHeartbeats: true, auto: false,
        items: [], expanded: {}, loading: false, loadingMore: false, clearing: false,
        hasMore: false, pending: false, error: '日志展示脚本未加载，请检查浏览器拦截扩展或刷新重试'
      });
      const noop = () => Promise.resolve();
      return {
        state, displayRows: [], motionKey: 'fallback',
        safeMessage: (m) => String(m || ''),
        levelLabel: (t) => ({ error: '错误', warning: '警告', heartbeat: '心跳' }[t] || '信息'),
        selectTab(t) { state.tab = t; },
        start: noop, stop() {}, dispose() {}, refresh: noop, retry: noop,
        loadMore: noop, clearSelected: noop, toggleExpanded() {}, copyLog() {}
      };
    }
  };
  const LogView = window.ECSLogView || fallbackLogView;
  const LogMotion = window.ECSLogMotion;

  const REGIONS = [
    { id: 'cn-hongkong', name: '中国香港 (cn-hongkong)' },
    { id: 'ap-southeast-1', name: '新加坡 (ap-southeast-1)' },
    { id: 'ap-northeast-1', name: '日本东京 (ap-northeast-1)' },
    { id: 'ap-northeast-2', name: '韩国首尔 (ap-northeast-2)' },
    { id: 'ap-southeast-3', name: '马来西亚吉隆坡 (ap-southeast-3)' },
    { id: 'ap-southeast-5', name: '印度尼西亚雅加达 (ap-southeast-5)' },
    { id: 'ap-southeast-6', name: '菲律宾马尼拉 (ap-southeast-6)' },
    { id: 'ap-southeast-7', name: '泰国曼谷 (ap-southeast-7)' },
    { id: 'us-west-1', name: '美国硅谷 (us-west-1)' },
    { id: 'us-east-1', name: '美国弗吉尼亚 (us-east-1)' },
    { id: 'eu-central-1', name: '德国法兰克福 (eu-central-1)' },
    { id: 'eu-west-1', name: '英国伦敦 (eu-west-1)' },
    { id: 'cn-shenzhen', name: '华南1 深圳 (cn-shenzhen)' },
    { id: 'cn-guangzhou', name: '华南3 广州 (cn-guangzhou)' },
    { id: 'cn-shanghai', name: '华东2 上海 (cn-shanghai)' },
    { id: 'cn-hangzhou', name: '华东1 杭州 (cn-hangzhou)' },
    { id: 'cn-beijing', name: '华北2 北京 (cn-beijing)' },
    { id: 'cn-qingdao', name: '华北1 青岛 (cn-qingdao)' },
    { id: 'cn-chengdu', name: '西南1 成都 (cn-chengdu)' }
  ];

  const OS_OPTIONS = [
    { key: 'debian_12', label: 'Debian 12 (推荐)' },
    { key: 'ubuntu_24', label: 'Ubuntu 24.04 LTS' },
    { key: 'ubuntu_22', label: 'Ubuntu 22.04 LTS' },
    { key: 'alibaba_cloud_linux_3', label: 'Alibaba Cloud Linux 3' },
    { key: 'centos_stream_9', label: 'CentOS Stream 9' },
    { key: 'windows_2022', label: 'Windows Server 2022' }
  ];

  const INSTANCE_TYPES = [
    { value: 'ecs.e-c1m1.large', label: 'ecs.e-c1m1.large (2C 2G 经济型)' },
    { value: 'ecs.e-c1m2.large', label: 'ecs.e-c1m2.large (2C 4G 经济型)' },
    { value: 'ecs.e-c2m1.large', label: 'ecs.e-c2m1.large (2C 1G 经济型)' },
    { value: 'ecs.e-c4m1.large', label: 'ecs.e-c4m1.large (2C 0.5G 经济型)' },
    { value: 'ecs.t6-c1m1.large', label: 'ecs.t6-c1m1.large (2C 2G 突发)' },
    { value: 'ecs.u1-c1m1.large', label: 'ecs.u1-c1m1.large (2C 2G 通用算力)' },
    { value: 'ecs.u1-c1m2.large', label: 'ecs.u1-c1m2.large (2C 4G 通用算力)' },
    { value: 'ecs.c7.large', label: 'ecs.c7.large (2C 4G 计算型)' }
  ];

  const WEEKDAYS = [
    { value: '1', label: '周一' },
    { value: '2', label: '周二' },
    { value: '3', label: '周三' },
    { value: '4', label: '周四' },
    { value: '5', label: '周五' },
    { value: '6', label: '周六' },
    { value: '0', label: '周日' }
  ];

  const WEBHOOK_PRESETS = [
    { value: 'custom', label: '自定义 Webhook', placeholder: 'https://example.com/hook' },
    { value: 'bark', label: 'Bark (iOS 推送)', placeholder: 'https://api.day.app/你的Key' },
    { value: 'wecom', label: '企业微信机器人', placeholder: 'https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=...' },
    { value: 'dingtalk', label: '钉钉机器人', placeholder: 'https://oapi.dingtalk.com/robot/send?access_token=...' },
    { value: 'feishu', label: '飞书机器人', placeholder: 'https://open.feishu.cn/open-apis/bot/v2/hook/...' },
    { value: 'serverchan', label: 'Server酱 (SCT)', placeholder: 'https://sctapi.ftqq.com/SCTxxx.send' }
  ];

  const COLOR_TAGS = [
    { id: '', label: '默认', hex: '' },
    { id: 'emerald', label: '翡翠绿', hex: '#10b981' },
    { id: 'sky', label: '晴空蓝', hex: '#0ea5e9' },
    { id: 'amber', label: '琥珀橙', hex: '#f59e0b' },
    { id: 'rose', label: '珊瑚红', hex: '#f43f5e' },
    { id: 'violet', label: '紫罗兰', hex: '#8b5cf6' },
    { id: 'cyan', label: '青石蓝', hex: '#06b6d4' },
    { id: 'slate', label: '岩灰', hex: '#64748b' }
  ];
  const COLOR_TAG_MAP = Object.fromEntries(COLOR_TAGS.filter((c) => c.id).map((c) => [c.id, c.hex]));
  const COLOR_TAG_LABELS = Object.fromEntries(COLOR_TAGS.map((c) => [c.id, c.label]));
  const AUTO_COLOR_PALETTE = ['emerald', 'sky', 'amber', 'rose', 'violet', 'cyan', 'slate'];
  const QUICK_TAG_PRESETS = ['主力', '备机', '中转', '落地', '国际0.5刀', '抢占', '养号', '高危勿动'];

  const colorTagHex = (token) => COLOR_TAG_MAP[String(token || '').toLowerCase()] || '';
  const colorTagLabel = (token) => COLOR_TAG_LABELS[String(token || '').toLowerCase()] || '默认';
  const hashColorToken = (seed) => {
    const s = String(seed || '');
    let h = 2166136261;
    for (let i = 0; i < s.length; i++) {
      h ^= s.charCodeAt(i);
      h = Math.imul(h, 16777619);
    }
    return AUTO_COLOR_PALETTE[Math.abs(h) % AUTO_COLOR_PALETTE.length];
  };
  const parseTagTokens = (raw) => String(raw || '')
    .replace(/[，、;；]+/g, ',')
    .split(',')
    .map((s) => s.trim().slice(0, 20))
    .filter(Boolean);

  const b64uToBuf = (val) => {
    const pad = '='.repeat((4 - (val.length % 4)) % 4);
    const base64 = (val + pad).replace(/-/g, '+').replace(/_/g, '/');
    const raw = atob(base64);
    const out = new Uint8Array(raw.length);
    for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
    return out.buffer;
  };

  const bufToB64u = (buf) => {
    const bytes = new Uint8Array(buf);
    let bin = '';
    for (let i = 0; i < bytes.byteLength; i++) bin += String.fromCharCode(bytes[i]);
    return btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
  };

  const defaultConfig = () => ({
    admin_password: '********',
    admin_password_set: true,
    password_login_enabled: true,
    passkey_count: 0,
    traffic_threshold: 95, traffic_warnings: '',
    RemoteBackup:{enabled:false,provider:'webdav',url:'',user:'',password:'',secret:'',region:'',time:'03:00'},
    shutdown_mode: 'KeepCharging',
    force_stop: false,
    auto_throttle_enabled: false,
    auto_throttle_percent: 85,
    auto_throttle_mbps: 50,
    threshold_action: 'stop_and_notify',
    keep_alive: false,
    monthly_auto_start: false,
    api_interval: 600,
    reconcile_offset: 0,
    public_url: '',
    enable_billing: false,
    auto_orphan_audit: false,
    probe_offline_seconds: 600,
    alert_dedup_seconds: 0,
    alert_storm_threshold: 3,
    cloud_assistant_enabled: false,
    eip_verify_port: 0,
    eip_verify_proto: 'tcp',
    bill_spike_pct: 200,
    AppBrand: { name: 'ECS 控制台', logo_url: '', logo_preset: 'umaru' },
    Ddns: { alidns:{id:'',secret:''},dnspod:{id:'',secret:''},huawei:{id:'',secret:''},enabled: false, provider: 'cloudflare', domain: '', cloudflare: { zone_id: '', token: '', proxied: false } },
    Notification: {
      email_enabled: true, email: '', host: '', port: 465, username: '', password: '', secure: 'ssl',
      daily_enabled: false, daily_time: '00:00',
      telegram: {
        enabled: false, control:true, token: '', chat_id: '', proxy_type: 'none', proxy_url: '',
        proxy_ip: '', proxy_port: '', proxy_user: '', proxy_pass: '',
        allowed_user_ids: '', confirm_ttl: 60
      },
      webhook: { enabled: false, preset: 'custom', url: '', method: 'POST', request_type: 'JSON', headers: '', body: '' },
      bark: { enabled: false, url: 'https://api.day.app', device_key: '', group: 'ECS控制台', sound: '', basic_user: '', basic_pass: '' }
    },
    Accounts: []
  });

  const app = createApp({
    setup() {
      const savedMode = localStore.getItem('ecs_theme');
      const themeMode = ref(['light','dark'].includes(savedMode) ? savedMode : 'system');
      const uiStyle = ref(ThemeEngine ? ThemeEngine.normalizeStyle(localStore.getItem('ecs_ui_style') || 'classic') : 'classic');
      const styleMenuOpen = ref(false);
      watch(styleMenuOpen, open => {
        if (open) nextTick(() => {
          const selected = document.querySelector('.style-popover .style-option.active');
          selected?.focus({ preventScroll:true });
          selected?.scrollIntoView({block:'nearest'});
        });
      });
      const themeList = ThemeEngine ? ThemeEngine.THEMES : [];
      const currentThemeMeta = computed(() => (ThemeEngine ? ThemeEngine.getThemeMeta(uiStyle.value) : { id: 'classic', name: '经典暖系', short: '经典', swatches: ['#FFF8F1', '#FFB36B', '#AC461E', '#157055'], logo: 'static/img/umaru-avatar.webp' }));
      const colorSchemeMedia = window.matchMedia?.('(prefers-color-scheme: dark)') || null;
      const systemDark = ref(!!colorSchemeMedia?.matches);
      const isDark = computed(() => themeMode.value === 'dark' || (themeMode.value === 'system' && systemDark.value));

      const applyTheme = () => {
        const scheme = isDark.value ? 'dark' : 'light';
        document.documentElement.style.colorScheme = scheme;
        document.documentElement.setAttribute('data-theme', scheme);
        document.documentElement.setAttribute('data-style', uiStyle.value);
      };
      applyTheme();
      const setTheme = (mode, ev) => {
        const commit = () => {
          themeMode.value = mode;
          localStore.setItem('ecs_theme', mode);
          applyTheme();
          return nextTick();
        };
        if (ThemeEngine?.runThemeTransition) ThemeEngine.runThemeTransition(commit, ev);
        else commit();
      };
      const setUiStyle = (style, ev) => {
        const next = ThemeEngine ? ThemeEngine.normalizeStyle(style) : 'classic';
        if (styleMenuOpen.value) document.querySelector('.style-trigger')?.focus({ preventScroll:true });
        styleMenuOpen.value = false;
        if (uiStyle.value === next) return;
        const commit = () => {
          uiStyle.value = next;
          localStore.setItem('ecs_ui_style', next);
          applyTheme();
          return nextTick();
        };
        if (ThemeEngine?.runThemeTransition) ThemeEngine.runThemeTransition(commit, ev);
        else commit();
      };
      const cycleTheme = (ev) => {
        const order = ['system', 'light', 'dark'];
        setTheme(order[(order.indexOf(themeMode.value) + 1) % order.length], ev);
      };

      // Auth & Init state
      const VALID_TABS = new Set(['dashboard', 'instances', 'accounts', 'rotation', 'logs', 'settings', 'about']);
      const VALID_SETTINGS_TABS = new Set(['protection', 'automation', 'ddns', 'notify', 'apikeys', 'security', 'brand']);
      const readBrandCache = () => {
        try {
          const raw = localStore.getItem('ecs_brand_cache');
          if (!raw) return null;
          const parsed = JSON.parse(raw);
          return parsed && typeof parsed === 'object' ? parsed : null;
        } catch (_) { return null; }
      };
      const persistBrandCache = (b) => {
        try {
          localStore.setItem('ecs_brand_cache', JSON.stringify({
            name: String(b?.name || 'ECS 控制台'),
            logo_url: String(b?.logo_url || ''),
            logo_preset: String(b?.logo_preset || 'umaru')
          }));
        } catch (_) {}
      };
      const cachedBrand = readBrandCache();
      const hadAuthHint = ref(localStore.getItem('ecs_auth_hint') === '1');
      const setAuthHint = (on) => {
        hadAuthHint.value = !!on;
        try {
          if (on) {
            localStore.setItem('ecs_auth_hint', '1');
            document.documentElement.dataset.authHint = '1';
          } else {
            localStore.removeItem('ecs_auth_hint');
            delete document.documentElement.dataset.authHint;
          }
        } catch (_) {}
      };
      const booting = ref(true);
      const bootError = ref('');
      const initialDataLoaded = ref(false);
      const initialized = ref(true);
      const loggedIn = ref(false);
      const passwordLoginEnabled = ref(true);
      const passkeyEnabled = ref(false);
      const passkeySupported = ref(typeof window.PublicKeyCredential !== 'undefined');
      const brand = reactive({
        name: cachedBrand?.name || 'ECS 控制台',
        logo_url: cachedBrand?.logo_url || '',
        logo_preset: cachedBrand?.logo_preset || 'umaru'
      });
      const loginPassword = ref('');
      const loginBusy = ref(false);
      const loginError = ref('');
      const setupForm = reactive({ setup_token: '', admin_password: '', confirm_password: '', traffic_threshold: 95 });

      // Navigation & UI chrome
      const savedTab = sessionStore.getItem('ecs_active_tab') || '';
      const activeTab = ref(hadAuthHint.value && VALID_TABS.has(savedTab) ? savedTab : 'dashboard');
      const privacy = ref(sessionStore.getItem('ecs_share_mask') === 'on');
      const showBrand = computed(()=>privacy.value?'ECS 控制台':brand.name);
      const togglePrivacy = () => {
        privacy.value=!privacy.value;
        getSelection()?.removeAllRanges();
        sessionStore.setItem('ecs_share_mask',privacy.value?'on':'off');
        toasts.value=[];
        if(privacy.value){
          instanceSearch.value='';
          instanceTagFilter.value='';
          logController.state.search='';
          menuAccount.value=-1;
          editingPasskeyId.value=0;
          selectedInstanceIds.value=[];
          batchFailures.value=[];
          labelModal.open=false;
          batchLabelModal.open=false;
          accountLabelModal.open=false;
          closePalette();
          sim.result=null;
        }
      };
      const privateText=text=>window.ECSDashboard.privateLabel(text,config.value.Accounts);
      const protectedLabel=text=>!!(privacy.value && String(text||'').trim());
      const protectedName=i=>{
        if(!privacy.value || !i) return false;
        if(i.customName) return true;
        const base=i.instanceName||'';
        return !base || base===i.instanceId || base===i.publicIp || base===i.privateIp || privateText(base);
      };
      // Only explicit disclosure releases the mask. Navigation never changes it.
      const protectClick=e=>{
        if(!privacy.value)return;
        const el=e.target.closest('button,input,select,textarea');
        if(!el||el.closest('.mask-switch,.identity,.primary,.mobile-dock,.settings-pill,.theme-control,.style-switcher-wrap,.theme-studio-card,.safe-export,[data-share-safe]'))return;
        if(el.matches('.ip,.domain-chip,.copy-tag,.copy-domain')||el.closest('.ip,.domain-chip,.copy-tag,.copy-domain')){
          e.preventDefault();e.stopPropagation();return;
        }
        if(!window.confirm('此操作需要退出打码，会显示账号和 IP。继续吗？')){
          e.preventDefault(); e.stopPropagation();return;
        }
        togglePrivacy();
      };
      const safeLog=window.ECSDashboard.safeLog;
      const savedSettingsSubTab = sessionStore.getItem('ecs_settings_sub_tab') || '';
      const settingsSubTab = ref(hadAuthHint.value && VALID_SETTINGS_TABS.has(savedSettingsSubTab) ? savedSettingsSubTab : 'protection');
      const mobileMenuOpen = ref(false);
      const menuAccount=ref(-1);
      const toasts = ref([]);
      let toastSeq = 1;

      const notifyToast = (message, type = 'info', shareSafeOrDuration = false, duration = 4200) => {
        const shareSafe = typeof shareSafeOrDuration === 'boolean' ? shareSafeOrDuration : false;
        const ms = typeof shareSafeOrDuration === 'number' ? shareSafeOrDuration : duration;
        if (privacy.value && loggedIn.value && !shareSafe) return;
        const id = toastSeq++;
        if (toasts.value.length >= 2) toasts.value.shift();
        toasts.value.push({ id, message, type, shareSafe });
        if (ms > 0) {
          setTimeout(() => dismissToast(id), ms);
        }
      };
      const visibleToasts = computed(() => (privacy.value && loggedIn.value) ? toasts.value.filter((t) => t.shareSafe) : toasts.value);
      const dismissToast = (id) => {
        toasts.value = toasts.value.filter((t) => t.id !== id);
      };

      // Confirm dialog
      const confirmDialog = reactive({
        open: false, title: '', message: '', confirmText: '确认', danger: false,
        inputLabel: '', inputExpected: '', inputValue: '', extraCheckboxLabel: '', extraCheckbox: false,
        resolver: null
      });
      const askConfirm = (opts) => new Promise((resolve) => {
        if (confirmDialog.open && confirmDialog.resolver) {
          confirmDialog.resolver({ ok: false, extra: false });
        }
        Object.assign(confirmDialog, {
          open: true,
          title: opts.title || '请确认操作',
          message: opts.message || '',
          confirmText: opts.confirmText || '确认',
          danger: !!opts.danger,
          inputLabel: opts.inputLabel || '',
          inputExpected: opts.inputExpected || '',
          inputValue: '',
          extraCheckboxLabel: opts.extraCheckboxLabel || '',
          extraCheckbox: false,
          resolver: resolve
        });
      });
      const resolveConfirm = (ok) => {
        if (ok && confirmDialog.inputExpected && confirmDialog.inputValue.trim() !== confirmDialog.inputExpected) {
          notifyToast(`请输入 ${confirmDialog.inputExpected} 以确认`, 'warning');
          return;
        }
        const cb = confirmDialog.resolver;
        const extra = confirmDialog.extraCheckbox;
        confirmDialog.open = false;
        confirmDialog.resolver = null;
        cb?.(ok ? { ok: true, extra } : { ok: false, extra: false });
      };

      // Core Data
      const config = ref(defaultConfig());
      watch(showBrand,title=>{document.title=title},{immediate:true,flush:'sync'});
      const configBaseline = ref(API.buildSettingsSnapshot(config.value));
      const settingsDirty = computed(() => API.buildSettingsSnapshot(config.value) !== configBaseline.value);
      const instances = ref([]);
      const systemLastRun = ref('');
      const syncInterval = ref(600);
      const syncingAll = ref(false);
      const versionInfo = reactive({
        version: 'dev',
        commit: 'dev',
        build_date: '',
        deployment: null,
        release: null,
        checking: false
      });
      const releaseModal = reactive({ open: false, selectedMode: '' });
      const dismissedReleaseVer = ref(localStore.getItem('ecs_dismissed_release') || '');
      const hasNewContainerRelease = computed(() => !!(versionInfo.release?.updateAvailable && !versionInfo.release?.localDev));
      const showReleaseBanner = computed(() => {
        if (!hasNewContainerRelease.value) return false;
        const key = versionInfo.release?.latestVersion || versionInfo.release?.latestDigest || 'latest';
        return dismissedReleaseVer.value !== key;
      });
      const activeUpgradeOption = computed(() => {
        const cmds = versionInfo.deployment?.commands || [];
        return cmds.find((c) => c.mode === releaseModal.selectedMode) || cmds[0] || null;
      });

      // Charts state
      const overviewCharts = reactive({ history_24h: [], history_30d: [], account_bars: [], events: [] });
      const dashboardChartRange = ref('24h');
      const trendChartEl = ref(null);
      const motion=ref(localStore.getItem('ecs_motion')!=='off' && localStore.getItem('ecs_fx_level')!=='off');
      watch(motion,v=>{localStore.setItem('ecs_motion',v?'on':'off');if(v)localStore.removeItem('ecs_fx_level')});
      const {nav, issue, logos, logo, bandwidth} = window.ECSDashboard;
      const previousLogo = localStore.getItem('ecs_logo_style');
      const logoChoice = ref(logos.some(l=>l.id===previousLogo) ? previousLogo : 'umaru');
      const reducedMedia=window.matchMedia?.('(prefers-reduced-motion: reduce)') || { matches: false };
      const reduce=ref(reducedMedia.matches);
      const reducedChanged=e=>{reduce.value=e.matches};
      const allowMotion=computed(()=>motion.value&&!reduce.value);
      // This browser's optional, user-provided GIF never goes to the server.
      const localGif=ref(localStore.getItem('ecs_local_logo_gif')||'');
      const gifSelected=ref(localStore.getItem('ecs_logo_source')==='gif' && !!localGif.value);
      const displayedLogo=computed(()=>{
        const fallbackLogo = logo(logoChoice.value);
        if(!privacy.value && gifSelected.value)return allowMotion.value?localGif.value:fallbackLogo;
        return !privacy.value && brand.logo_url ? brand.logo_url : fallbackLogo;
      });
      const syncFavicon = () => {
        const customHref = (!privacy.value && brand.logo_url) ? brand.logo_url : '';
        const href = customHref || logo(logoChoice.value);
        const lower = href.split('?')[0].toLowerCase();
        const mime = lower.endsWith('.webp') ? 'image/webp' : lower.endsWith('.svg') ? 'image/svg+xml' : lower.endsWith('.png') ? 'image/png' : (lower.endsWith('.jpg') || lower.endsWith('.jpeg')) ? 'image/jpeg' : lower.endsWith('.ico') ? 'image/x-icon' : '';
        const icoEl = document.getElementById('app-favicon-ico');
        if (icoEl) {
          if (!customHref && logoChoice.value === 'umaru') {
            icoEl.href = '/favicon.ico';
            icoEl.type = 'image/x-icon';
          } else {
            icoEl.href = href;
            icoEl.type = mime;
          }
        }
        const iconEl = document.getElementById('app-favicon');
        if (iconEl) {
          iconEl.href = href;
          iconEl.type = mime;
        }
        const touchEl = document.getElementById('app-touch-icon');
        if (touchEl) touchEl.href = href;
      };
      watch([displayedLogo, privacy, logoChoice], syncFavicon, { immediate: true });
      const useGif=value=>{
        gifSelected.value=value;
        localStore.setItem('ecs_logo_source',value?'gif':'static');
      };
      const selectPortrait = async (id) => {
        const valid = logos.some((l) => l.id === id) ? id : 'umaru';
        const hadDirty = settingsDirty.value;
        const clearingCustom = !!brand.logo_url;
        logoChoice.value = valid;
        brand.logo_preset = valid;
        if (config.value.AppBrand) config.value.AppBrand.logo_preset = valid;
        if (clearingCustom) {
          brand.logo_url = '';
          if (config.value.AppBrand) config.value.AppBrand.logo_url = '';
        }
        useGif(false);
        if (loggedIn.value) {
          try {
            await API.postJSON('save_logo_preset', { preset: valid, clearCustom: clearingCustom });
            persistBrandCache(brand);
            if (!hadDirty) configBaseline.value = API.buildSettingsSnapshot(config.value);
            const meta = logos.find((l) => l.id === valid);
            notifyToast(`全局默认 Logo 与网站图标已设为「${meta ? meta.label : valid}」`, 'success', 2200);
          } catch (err) {
            notifyToast(err.message || '保存全局 Logo 失败', 'error');
          }
        }
      };
      const importLogoGif=async event=>{
        const file=event.target.files?.[0];
        event.target.value='';
        if(!file)return;
        try{
          if(file.size>2*1024*1024)throw new Error('GIF 文件不能超过 2 MB');
          const header=new Uint8Array(await file.slice(0,10).arrayBuffer());
          const width=header[6]+256*header[7],height=header[8]+256*header[9];
          if(!/^GIF8[79]a$/.test(String.fromCharCode(...header.slice(0,6))) || !width || !height || width>2048 || height>2048){
            throw new Error('请选择有效的 GIF，尺寸不超过 2048 × 2048');
          }
          const src=await new Promise((resolve,reject)=>{
            const reader=new FileReader();
            reader.onload=()=>resolve(reader.result);
            reader.onerror=()=>reject(new Error('读取 GIF 失败'));
            reader.readAsDataURL(new Blob([file],{type:'image/gif'}));
          });
          const image=new Image();image.src=src;
          await image.decode();
          if (!localStore.setItem('ecs_local_logo_gif',src)) {
            notifyToast('无法保存 GIF，请检查浏览器存储权限和剩余空间','error');
            return;
          }
          localGif.value=src;useGif(true);
          notifyToast(allowMotion.value?'本机 GIF 已启用':'GIF 已保存，减少动效时显示静态头像','success');
        }catch(error){notifyToast(error.name==='QuotaExceededError'?'浏览器空间不足，请使用较小的 GIF':error.message,'error')}
      };
      const removeLogoGif=()=>{
        useGif(false);localGif.value='';
        localStore.removeItem('ecs_local_logo_gif');
      };
      watch(logoChoice,id=>localStore.setItem('ecs_logo_style',id));
      const shortcutKey = /Mac/.test(navigator.platform) ? '⌘ K' : 'Ctrl K';
      const themeText = computed(()=>({dark:'深色',light:'浅色',system:'跟随系统'})[themeMode.value]);
      const pageTitle=computed(()=>({dashboard:'流量总览',accounts:'账号与费用',rotation:'自动化',logs:'运行日志',settings:'设置',instances:'实例管理',about:'版本信息'})[activeTab.value]);
      const readError=ref(''), backupStatus=ref(''), activity=ref([]);
      const poolKey=ref(''), savedThreshold=ref(95), savedAction=ref('stop_and_notify');
      const pools=computed(()=>overviewCharts.account_bars);
      const poolIndex=computed({
        get:()=>pools.value.findIndex(p=>p.groupKey===poolKey.value),
        set:index=>{poolKey.value=pools.value[index]?.groupKey||''}
      });
      const byMember=computed(()=>window.ECSDashboard.poolIndexByMember(pools.value,instances.value));
      const rowPool=i=>byMember.value.get(i.groupKey);
      const selectedPool=computed(()=>pools.value.find(p=>p.groupKey===poolKey.value));
      const visiblePools=computed(()=>selectedPool.value?[selectedPool.value]:pools.value);
      const multiPool=computed(()=>visiblePools.value.length>1);
      const summary=computed(()=>window.ECSDashboard.summary(visiblePools.value));
      // Safety-critical amounts always show the exact latest value.
      const displayUsedGb=computed(()=>summary.value.valid && Number.isFinite(summary.value.used)
        ? summary.value.used.toFixed(2) : '—');
      const protectionText=(list)=>window.ECSDashboard.protectionLabel(list,savedThreshold.value,savedAction.value,config.value.dry_run);
      const protectionLabel=computed(()=>protectionText(visiblePools.value));
      const poolProtection=p=>p?protectionText([p]):'';
      const gb=v=>v==null||!Number.isFinite(Number(v))?'—':formatGB(v);
      const meterState=p=>p>=savedThreshold.value?'danger':p>=Math.min(85,savedThreshold.value*0.9)?'warn':'';
      const poolWarning=p=>{
        const label='流量池 '+(pools.value.indexOf(p)+1);
        const msg=!p.available?'暂无可用数据':p.mixed?'分组额度不同，按最低额度估算':
          p.percent>=savedThreshold.value?'已达保护阈值':window.ECSDashboard.forecast(p,new Date());
        return msg?label+' · '+msg:'';
      };
      const poolWarnings=computed(()=>(selectedPool.value?[selectedPool.value]:pools.value).map(poolWarning).filter(Boolean));
      const poolWarningSummary = computed(() => {
        const list = poolWarnings.value;
        if (!list.length) return '';
        return list.length > 1 ? `${list[0]}（共 ${list.length} 个流量池预警）` : list[0];
      });
      const trafficSourceLabel = (src) => ({
        probe: '本地 15s 探针',
        cms: '云监控 CMS (1–2m)',
        cdt: 'CDT 官方账单 (5–15m)',
        none: '待采样'
      })[src] || '待采样';
      const trafficSourceShort = (inst) => {
        if (!inst) return '—';
        if (inst.probe?.online) {
          return inst.probe.lastRateBps > 0 ? ('探针 · ' + formatRate(inst.probe.lastRateBps)) : '探针 15s 实时';
        }
        if (inst.effectiveTrafficSource === 'cdt' || inst.trafficScope === 'account') return 'CDT 账单 (5–15m延迟)';
        if (inst.effectiveTrafficSource === 'cms') return 'CMS (1–2m延迟)';
        return '等待采集';
      };
      const protectionGradeMeta = (grade) => ({
        realtime: { label: '探针准实时兜底', cls: 'tag-live' },
        guarded: { label: '探针守护中', cls: 'tag-signal' },
        delayed: { label: '云端监控 (5–15m)', cls: 'tag-muted' },
        risk: { label: '云端监控 · 高带宽', cls: 'tag-muted' },
        notify_only: { label: '仅告警 · 不停机', cls: 'tag-warn' },
        dry_run: { label: '演练模拟中 · 未保护', cls: 'tag-warn' }
      })[grade] || { label: '常规监控', cls: 'tag-muted' };
      const formatBurnMinutes = (min) => {
        if (min == null || !Number.isFinite(Number(min))) return '—';
        let minutes = Number(min);
        if (minutes < 1) return '不到 1 分钟';
        minutes = Math.round(minutes);
        if (minutes < 60) return `约 ${minutes} 分钟`;
        const days = Math.floor(minutes / 1440);
        const hours = Math.round((minutes - days * 1440) / 60);
        if (days > 0) return hours >= 24 ? `约 ${days + 1} 天` : `约 ${days} 天${hours ? ` ${hours} 小时` : ''}`;
        if (hours >= 24) return '约 1 天';
        return `约 ${Math.max(1, hours)} 小时`;
      };
      const formatHumanDurationMinutes = (min) => formatBurnMinutes(min);
      const formatCooldownSeconds = (sec) => {
        const s = Number(sec);
        if (!Number.isFinite(s) || s <= 0) return '0 秒';
        if (s < 60) return `${Math.round(s)} 秒`;
        return formatHumanDurationMinutes(s / 60);
      };
      const formatBurstRate = (gbPerHour) => {
        const value = Number(gbPerHour);
        if (!Number.isFinite(value) || value <= 0) return '—';
        return value >= 1024 ? `约 ${(value / 1024).toFixed(2)} TB/小时` : `约 ${value.toFixed(1)} GB/小时`;
      };
      const formatRuntimeHours = (hours) => {
        const value = Number(hours);
        return !Number.isFinite(value) || value <= 0 ? '0 小时' : formatBurnMinutes(value * 60);
      };
      const isInternationalSite = (site, currency) => String(site || '').toLowerCase() === 'international' || (!site && String(currency || '').toUpperCase() === 'USD');
      const bandwidthBurstPreview = (mbps, inst) => {
        const bw = Number(mbps) || 0;
        const gbPerMin = bw > 0 ? (bw * 60) / (8 * 1073.741824) : 0;
        const gbPerHour = gbPerMin * 60;
        const pool = inst ? rowPool(inst) : null;
        const headroom = pool?.available ? Number(pool.headroom || 0) : null;
        const burnMin = (headroom != null && headroom > 0 && gbPerMin > 0) ? (headroom / gbPerMin) : null;
        return { bw, gbPerMin, gbPerHour, headroom, burnMin };
      };
      const overviewTrafficCertainty = computed(() => {
        const list = visiblePools.value || [];
        const severity = { dry_run: 5, notify_only: 4, risk: 3, delayed: 2, guarded: 1, realtime: 0 };
        let worstGrade = config.value.dry_run ? 'dry_run' : (savedAction.value === 'notify_only' ? 'notify_only' : 'realtime');
        let note = '';
        let probeOnline = 0, running = 0, throttled = 0, maxBwMbps = 0, newestTs = 0;
        let minBurstBurnMin = null;
        let dominantSource = 'none';
        const sourceRank = { probe: 3, cms: 2, cdt: 1, none: 0 };
        for (const p of list) {
          probeOnline += Number(p.probeOnlineCount || 0);
          running += Number(p.runningCount || 0);
          throttled += Number(p.throttledCount || 0);
          if ((p.maxBandwidthMbps || 0) > maxBwMbps) maxBwMbps = p.maxBandwidthMbps;
          if ((p.newestSampleAt || 0) > newestTs) newestTs = p.newestSampleAt;
          if (p.burstBurnMin != null && Number.isFinite(p.burstBurnMin)) {
            minBurstBurnMin = minBurstBurnMin == null ? p.burstBurnMin : Math.min(minBurstBurnMin, p.burstBurnMin);
          }
          if ((sourceRank[p.dominantSource] || 0) > (sourceRank[dominantSource] || 0)) {
            dominantSource = p.dominantSource || 'none';
          }
          const g = p.protectionGrade || 'delayed';
          if ((severity[g] ?? 2) > (severity[worstGrade] ?? -1) || ((severity[g] ?? 2) === (severity[worstGrade] ?? -1) && !note && p.protectionNote)) {
            worstGrade = g;
            note = p.protectionNote || note;
          }
        }
        if (!list.length) {
          worstGrade = config.value.dry_run ? 'dry_run' : 'guarded';
        }
        const ageSec = newestTs > 0 ? Math.max(0, nowTick.value - newestTs) : null;
        const ageText = ageSec == null ? '' : (ageSec < 10 ? '刚刚' : ageSec < 60 ? `${Math.max(1, Math.floor(ageSec / 10) * 10)} 秒前` : ageSec < 3600 ? `${Math.floor(ageSec / 60)} 分钟前` : ageSec < 86400 ? `${Math.floor(ageSec / 3600)} 小时前` : `${Math.floor(ageSec / 86400)} 天前`);
        return { dominantSource, probeOnline, running, throttled, worstGrade, note, maxBwMbps, minBurstBurnMin, ageText };
      });
      const fleetProtectionAudit = computed(() => {
        const runningList = instances.value.filter((i) => i.status === 'Running' && i.cloudPresence !== 'missing');
        const noProbeList = runningList.filter((i) => !i.probe?.online);
        const highBwNoProbe = noProbeList.filter((i) => (Number(i.internetMaxBandwidthOut) || 0) >= 200);
        const maxBw = runningList.reduce((m, i) => Math.max(m, Number(i.internetMaxBandwidthOut) || 0), 0);
        const items = [];
        if (config.value.dry_run) items.push({ level: 'cutoff', text: '当前处于「模拟演练模式 (Dry-Run)」，所有自动停机/断网保护均暂停！' });
        if (config.value.threshold_action === 'notify_only') items.push({ level: 'warn', text: '超限动作设为「仅告警通知」，达线不会自动停机或断网。' });
        if (highBwNoProbe.length) items.push({ level: 'cutoff', text: `${highBwNoProbe.length} 台 ≥200M 高带宽运行中实例尚未安装 15s 探针，纯云端 CDT 有 5–15 分钟延迟，满速跑极易超量。` });
        else if (noProbeList.length) items.push({ level: 'warn', text: `${noProbeList.length} / ${runningList.length} 台运行中实例未安装 15s 探针，当前依赖云端延迟采样。` });
        else if (runningList.length) items.push({ level: 'live', text: `全部 ${runningList.length} 台运行中实例均已接入 15s 本地探针（超线 6 秒快确）。` });
        if (maxBw >= 500 && Number(config.value.traffic_threshold) > 90 && !config.value.auto_throttle_enabled) {
          items.push({ level: 'warn', text: `检测到最高 ${maxBw} Mbps 实例且阈值设为 ${config.value.traffic_threshold}%：建议开启下方「临近阈值自动限速」或将熔断阈值降至 85%–88%。` });
        }
        if (config.value.threshold_action === 'stop_and_notify' && !config.value.force_stop) {
          items.push({ level: 'signal', text: '建议开启「强制停机 (ForceStop)」，防止高负载下系统优雅关机耗时 30–60 秒导致多跑流量。' });
        }
        if (config.value.auto_throttle_enabled) {
          items.push({ level: 'live', text: `临近阈值自动限速已启用：到达 ${config.value.auto_throttle_percent}% 时自动降至 ${config.value.auto_throttle_mbps} Mbps 拉长缓冲。` });
        }
        return { runningCount: runningList.length, noProbeCount: noProbeList.length, maxBw, items };
      });
      const alertList=computed(()=>scopeInstances.value.filter(issue));
      const regionName=r=>REGIONS.find(a=>a.id===r)?.name.split(' (')[0]||
        (privacy.value&&!/^[a-z]{2}-[a-z]+(?:-[a-z]+)?(?:-\d)?$/.test(r)?'其他地域':r);
      const trendPoints=computed(()=>{
        const k=dashboardChartRange.value;
        const data=k==='24h'?overviewCharts.history_24h:overviewCharts.history_30d;
        return k==='7d'?data.slice(-7):data;
      });
      const sparkline=computed(()=>window.ECSDashboard.sparkline(trendPoints.value));
      const lastSample=computed(()=>{
        const stamps=scopeInstances.value.map(i=>Number(i.sample?.lastGood??i.updatedAt)||0);
        const ts=stamps.length?Math.min(...stamps):0;
        return ts?new Date(ts*1000).toLocaleString('zh-CN',{timeZone:'Asia/Shanghai',month:'2-digit',day:'2-digit',hour:'2-digit',minute:'2-digit',hour12:false}):'';
      });
      const tasks=reactive({open:false,items:[]});
      const showTasks=async()=>{
        try{tasks.items=(await API.getJSON('recent_tasks')).data;tasks.open=true}
        catch(e){notifyToast(e.message,'error')}
      };
      const resumeTask=t=>{
        tasks.open=false;
        Object.assign(createModal,{taskId:t.taskId,task:t,consumed:false,showPassword:false,open:true,step:3});
        pollCreateTask();
      };
      const revealTask=async()=>{
        const id=createModal.taskId;
        createModal.busy=true;
        try {
          const r=await API.postJSON('consume_ecs_create_task',{taskId:id});
          if(createModal.taskId===id){createModal.task=r.data;createModal.consumed=true;createModal.showPassword=true}
        } catch(e){notifyToast(e.message,'error')}
        finally{createModal.busy=false}
      };
      const sim=reactive({groupKey:'',used:'',result:null,busy:false});
      const simulate=async()=>{
        sim.busy=true;
        try {sim.result=(await API.postJSON('simulate_traffic',{groupKey:sim.groupKey,used:sim.used})).data}
        catch(e){notifyToast(e.message,'error')}finally{sim.busy=false}
      };
      const uploadBackup=async()=>{
        const res=await askConfirm({title:'上传加密备份',message:'向已保存的远端目录上传包含账号和配置的加密备份。请确认地址与备份密码。',confirmText:'立即上传'});
        if(!res.ok)return;
        backupState.busy=true;
        try{await API.postJSON('upload_backup');notifyToast('加密备份已上传','success');await fetchConfig(true)}
        catch(e){notifyToast(e.message,'error')}finally{backupState.busy=false}
      };
      const toggleDay=(slot,d)=>{
        const days=slot.days.split(',').filter(Boolean);
        slot.days=(days.includes(d)?days.filter(v=>v!==d):days.concat(d)).join(',');
      };
      const recommended=computed(()=>window.ECSDashboard.regions(accountModal.form.regionId));
      const recommendQuota=()=>{if(accountModal.editIndex<0&&!accountModal.customQuota)accountModal.form.maxTraffic=recommended.value};
      const discover=async()=>{
        accountModal.discovering=true;
        try{
          const {data}=await API.postJSON('discover_regions',{...accountModal.form});
          accountModal.regions=data;notifyToast('已获取 '+data.length+' 个地域，点击地域输入框选择','success')
        }catch(e){notifyToast(e.message,'error')}finally{accountModal.discovering=false}
      };
      const openInstanceLogs=i=>{
        closeInstanceDrawer();logController.state.level='all';logController.selectTab('action');
        logController.state.search=i.instanceId;activeTab.value='logs';
      };

      // Slide-Over Instance Detail Drawer
      const drawerOpen = ref(false);
      const drawerInstId = ref(null);
      const drawerInst = computed(() => instances.value.find((i) => i.id === drawerInstId.value) || null);
      const drawerChartRange = ref('24h');
      const drawerChartEl = ref(null);
      const drawerHistoryLoading = ref(false);
      const drawerHistory = reactive({ history_24h: [], history_30d: [] });

      const renderDrawerChart = () => {
        if (!drawerOpen.value || !drawerChartEl.value) return;
        const pts = drawerChartRange.value === '30d' ? drawerHistory.history_30d : drawerHistory.history_24h;
        Charts.renderTrafficTrend(drawerChartEl.value, pts, drawerChartRange.value, isDark.value, uiStyle.value);
      };

      let drawerSeq=0;
      const openInstanceDrawer = async (inst) => {
        const seq=++drawerSeq;
        activity.value=[];
        API.getJSON('get_logs',{q:inst.instanceId,tab:'action',limit:8}).then(r=>{
          if(seq===drawerSeq)activity.value=r.data||[];
        }).catch(e=>{if(seq===drawerSeq)notifyToast(e.message,'warning')});
        drawerInstId.value = inst.id;
        drawerChartRange.value = '24h';
        drawerOpen.value = true;
        drawerMetrics.data = null;
        drawerMetrics.error = '';
        loadInstanceMetrics(inst, false);
        drawerHistoryLoading.value = true;
        drawerHistory.history_24h = [];
        drawerHistory.history_30d = [];
        try {
          const res = await API.getJSON('get_history', { id: inst.id });
          if(seq!==drawerSeq)return;
          drawerHistory.history_24h = res.data?.history_24h || [];
          drawerHistory.history_30d = res.data?.history_30d || [];
        } catch (e) {if(seq===drawerSeq)notifyToast(e.message,'error')} finally {
          if(seq!==drawerSeq)return;
          drawerHistoryLoading.value = false;
          nextTick(() => renderDrawerChart());
        }
      };
      const closeInstanceDrawer = () => {
        drawerSeq++; drawerOpen.value = false;
        Charts.dispose(drawerChartEl.value);
      };

      // Command Palette (Cmd/Ctrl + K)
      const paletteOpen = ref(false);
      const paletteQuery = ref('');
      const paletteInputEl = ref(null);
      const openPalette = () => {
        if(privacy.value)return;
        paletteQuery.value = '';
        paletteOpen.value = true;
        nextTick(() => paletteInputEl.value?.focus());
      };
      const closePalette = () => { paletteOpen.value = false; };
      // --- Universal Display Name, Account Identity & Color Helpers ---
      const accountGroupOf = (inst) => {
        if (!inst) return null;
        const list = config.value.Accounts || [];
        if (inst.groupKey) {
          const hit = list.find((a) => a.groupKey === inst.groupKey);
          if (hit) return hit;
        }
        if (inst.accountId) {
          const matchedInst = instances.value.find((x) => x.id === inst.accountId);
          if (matchedInst?.groupKey) return list.find((a) => a.groupKey === matchedInst.groupKey) || null;
        }
        return null;
      };
      const accountIndexOf = (groupKeyOrInst) => {
        const list = config.value.Accounts || [];
        const gk = typeof groupKeyOrInst === 'string'
          ? groupKeyOrInst
          : (groupKeyOrInst?.groupKey || (groupKeyOrInst?.accountId ? instances.value.find((x) => x.id === groupKeyOrInst.accountId)?.groupKey : '') || '');
        const idx = gk ? list.findIndex((a) => a.groupKey === gk) : -1;
        if (idx >= 0) return idx + 1;
        return 1;
      };
      const instDisplayName = (inst) => {
        if (!inst) return '';
        const idNum = inst.id || inst.accountId || '';
        return inst.customName || inst.displayName || inst.instanceName || inst.instanceId || (idNum ? `实例 #${idNum}` : '未命名实例');
      };
      const instAccountLabel = (inst) => {
        if (!inst) return '账号';
        if (privacy.value) return `账号 #${accountIndexOf(inst)}`;
        const grp = accountGroupOf(inst);
        return inst.accountRemark || grp?.remark || inst.remark || (inst.accountAkTail ? `AK..${inst.accountAkTail}` : '') || '账号';
      };
      const instAccountSite = (inst) => {
        const grp = accountGroupOf(inst);
        const st = inst?.siteType || grp?.siteType || 'china';
        return st === 'china' ? '国内' : '国际';
      };
      const accountGroupColor = (acc) => {
        if (acc?.colorTag && COLOR_TAG_MAP[acc.colorTag]) return acc.colorTag;
        return hashColorToken(acc?.groupKey || acc?.AccessKeyId || acc?.remark || 'default');
      };
      const instAccountColor = (inst) => {
        const grp = accountGroupOf(inst);
        const explicit = inst?.accountColor || grp?.colorTag || '';
        if (explicit && COLOR_TAG_MAP[explicit]) return explicit;
        const seed = inst?.groupKey || grp?.groupKey || inst?.accountRemark || inst?.remark || String(inst?.accountId || inst?.id || '');
        return hashColorToken(seed);
      };
      const instOptionLabel = (inst) => {
        if (!inst) return '';
        const site = instAccountSite(inst);
        if (privacy.value) {
          return `[账号 #${accountIndexOf(inst)}·${site}] 实例 #${inst.id} (${regionName(inst.regionId)})`;
        }
        const acct = instAccountLabel(inst);
        const name = instDisplayName(inst);
        const ipPart = inst.publicIp ? ` · ${inst.publicIp}` : '';
        return `[${acct}·${site}] ${name} (${inst.regionId || ''}${ipPart})`;
      };

      const paletteMatchedInstances = computed(() => {
        const q = paletteQuery.value.trim().toLowerCase();
        const list = instances.value || [];
        if (!q) return list.slice(0, 6);
        return list.filter((i) =>
          [
            i.customName, i.displayName, i.instanceName, i.instanceId,
            i.accountRemark, i.remark, i.customNote, ...(i.customTags || []),
            i.publicIp, i.regionId, ...(i.boundDomains || [])
          ].join(' ').toLowerCase().includes(q)
        ).slice(0, 8);
      });
      const paletteActions = computed(() => {
        const q = paletteQuery.value.trim().toLowerCase();
        const all = [
          { id: 'tab-dashboard', label: '前往 流量总览', hint: '页面', run: () => { activeTab.value = 'dashboard'; } },
          { id: 'tab-instances', label: '前往 实例管理', hint: '页面', run: () => { activeTab.value = 'instances'; } },
          { id: 'tab-rotation', label: '前往 编排与抢占重建', hint: '页面', run: () => { activeTab.value = 'rotation'; } },
          { id: 'tab-accounts', label: '前往 账号与费用中心', hint: '页面', run: () => { activeTab.value = 'accounts'; } },
          { id: 'tab-settings', label: '前往 系统设置', hint: '页面', run: () => { activeTab.value = 'settings'; } },
          { id: 'tab-logs', label: '前往 运行日志', hint: '页面', run: () => { activeTab.value = 'logs'; } },
          { id: 'tab-about', label: '前往 镜像与版本信息', hint: '页面', run: () => { activeTab.value = 'about'; } },
          { id: 'act-sync', label: '立即同步全部云端实例', hint: '操作', run: () => syncAllInstances() },
          { id: 'act-create', label: '创建新的阿里云 ECS 实例', hint: '向导', run: () => openCreateModal() },
          { id: 'act-theme', label: '切换主题', hint: '外观', run: () => cycleTheme() },
        ];
        if (!q) return all;
        return all.filter((a) => a.label.toLowerCase().includes(q) || a.hint.toLowerCase().includes(q));
      });
      const runPaletteAction = (item) => {
        closePalette();
        item.run();
      };

      // Instance filtering, grouping, busy map & overflow action popover
      const instanceSearch = ref('');
      const instanceFilter = ref('all');
      const instanceOwnerFilter = ref('all');
      const instanceAccountFilter = ref('all');
      const instanceTagFilter = ref('');
      const instanceGroupByAccount = ref(localStore.getItem('ecs_inst_group_acct') === '1');
      const toggleGroupByAccount = () => {
        instanceGroupByAccount.value = !instanceGroupByAccount.value;
        localStore.setItem('ecs_inst_group_acct', instanceGroupByAccount.value ? '1' : '0');
      };
      const jumpToAccountInstances = (groupKey) => {
        if (!groupKey) return;
        const idx = accountFilterOptions.value.findIndex((o) => o.groupKey === groupKey);
        instanceAccountFilter.value = idx >= 0 ? accountFilterOptions.value[idx].groupKey : groupKey;
        activeTab.value = 'instances';
      };
      const clearInstanceFilters = () => {
        instanceSearch.value = '';
        instanceFilter.value = 'all';
        instanceOwnerFilter.value = 'all';
        instanceAccountFilter.value = 'all';
        instanceTagFilter.value = '';
        poolKey.value = '';
      };
      const hasActiveInstanceFilters = computed(() =>
        !!(instanceSearch.value || instanceFilter.value !== 'all' || instanceOwnerFilter.value !== 'all' || instanceAccountFilter.value !== 'all' || instanceTagFilter.value || poolKey.value)
      );
      const instanceViewMode = ref(localStore.getItem('ecs_inst_view') === 'cards' ? 'cards' : 'table');
      const setInstanceViewMode = (mode) => {
        instanceViewMode.value = mode === 'cards' ? 'cards' : 'table';
        localStore.setItem('ecs_inst_view', instanceViewMode.value);
      };
      const draggingInstId = ref(null);
      const busyIds = reactive({});
      const openMenuId = ref(null);
      const toggleActionMenu = (id) => {
        openMenuId.value = openMenuId.value === id ? null : id;
      };
      const closeActionMenu = () => { openMenuId.value = null; };

      // Extra data sets
      const rotationGroups = ref([]);
      const rotationSubView = ref('all');
      const keepaliveRules = ref([]);
      const dnsRecords = ref([]);
      const spotTemplates = ref([]);
      const apiKeys = ref([]);
      const sessions = ref([]);
      const nowTick = ref(Math.floor(Date.now() / 1000));

      // Logs integration (reuses ECSLogView + ECSLogMotion)
      const logTab = ref('action');
      const logItems = ref([]);
      const logAuto = ref(true);
      const logController = LogView.create({
        Vue: window.Vue,
        tab: logTab,
        items: logItems,
        auto: logAuto,
        fetch: (...args) => API.request(...args),
        confirm: async (msg, opts) => {
          const res = await askConfirm({ title: opts?.title || '请确认', message: msg, confirmText: opts?.confirmLabel || '确认', danger: true });
          return res.ok;
        },
        notify: (msg, type) => notifyToast(msg, type || 'info'),
        copy: (text) => copyText(text, '日志已复制（已脱敏）'),
        onUnauthorized: () => verifyUnauthorizedAndLogout()
      });

      // --- Computed KPIs & Filtered Lists ---
      const scopeInstances=computed(()=>instances.value.filter(i=>activeTab.value!=='dashboard'||!selectedPool.value||selectedPool.value.members.includes(i.groupKey)));
      const runningCount = computed(() => scopeInstances.value.filter((i) => i.status === 'Running').length);
      const stoppedCount = computed(() => instances.value.filter((i) => i.status === 'Stopped').length);
      const spotCount = computed(() => instances.value.filter((i) => i.spotStrategy && i.spotStrategy !== 'NoSpot').length);
      const onlineProbeCount = computed(() => instances.value.filter((i) => i.probe?.online).length);
      const configuredProbeCount = computed(() => instances.value.filter((i) => i.probe).length);
      const softBreakerCount = computed(() => instances.value.filter((i) => i.softBreakerState).length);

      let extra = null;
      const effectiveUsdRate = computed(() =>
        Number(extra?.insights?.rate?.usd) ||
        Number((config.value.Accounts || []).find((a) => a.rate?.usd > 0)?.rate?.usd) ||
        window.ECSDashboard.referenceRate.usd
      );
      const accountTotal=computed(()=>window.ECSDashboard.monthlySpend(
        config.value.Accounts,
        instances.value,
        null,
        extra && extra.insights.rate?.usd > 0 ? extra.insights.rate : null
      ));
      const savedBillingEnabled=computed(()=>{
        try { return !!JSON.parse(configBaseline.value).enable_billing; } catch (_) { return false; }
      });
      const billingSummary = computed(() => ({
        enabled:savedBillingEnabled.value,
        ...(activeTab.value==='dashboard'&&selectedPool.value
          ? window.ECSDashboard.monthlySpend(
              config.value.Accounts,
              instances.value,
              selectedPool.value.members,
              extra && extra.insights.rate?.usd > 0 ? extra.insights.rate : null
            )
          : accountTotal.value)
      }));
      extra = window.ECSInsights.setup({
        API, activeTab, loggedIn, notifyToast, askConfirm,
        fetchConfig: (...args) => fetchConfig(...args),
        fetchStatusData: (...args) => fetchStatusData(...args),
        summary, billingSummary, scopeInstances, isDark, config, pools, privacy
      });
      const costLabel=window.ECSDashboard.costLabel;
      const allInstanceTags = computed(() => {
        if (privacy.value) return [];
        const counts = new Map();
        for (const inst of instances.value) {
          for (const tag of (inst.customTags || [])) {
            const t = String(tag || '').trim();
            if (!t) continue;
            counts.set(t, (counts.get(t) || 0) + 1);
          }
        }
        return [...counts.entries()]
          .map(([tag, count]) => ({ tag, count }))
          .sort((a, b) => b.count - a.count || a.tag.localeCompare(b.tag, 'zh-CN'));
      });
      const accountFilterOptions = computed(() => {
        const counts = new Map();
        for (const inst of instances.value) {
          const gk = inst.groupKey || '';
          if (gk) counts.set(gk, (counts.get(gk) || 0) + 1);
        }
        const out = [];
        const seen = new Set();
        (config.value.Accounts || []).forEach((acc, idx) => {
          const gk = acc.groupKey || '';
          if (!gk || seen.has(gk)) return;
          seen.add(gk);
          out.push({
            groupKey: gk,
            label: privacy.value ? `账号 #${idx + 1}` : (acc.remark || acc.AccessKeyId || `账号 ${idx + 1}`),
            site: (acc.siteType || 'china') === 'china' ? '国内' : '国际',
            count: counts.get(gk) ?? (Number(acc.instanceCount) || 0),
            color: accountGroupColor(acc)
          });
        });
        for (const inst of instances.value) {
          const gk = inst.groupKey || '';
          if (!gk || seen.has(gk)) continue;
          seen.add(gk);
          out.push({
            groupKey: gk,
            label: privacy.value ? `账号 #${out.length + 1}` : (inst.accountRemark || inst.remark || '账号'),
            site: instAccountSite(inst),
            count: counts.get(gk) || 1,
            color: instAccountColor(inst)
          });
        }
        return out;
      });
      const instanceAccountFilterIdx = computed({
        get: () => {
          if (instanceAccountFilter.value === 'all' || !instanceAccountFilter.value) return '';
          const idx = accountFilterOptions.value.findIndex((o) => o.groupKey === instanceAccountFilter.value);
          return idx >= 0 ? String(idx) : '';
        },
        set: (v) => {
          if (v === '' || v === 'all' || v == null) {
            instanceAccountFilter.value = 'all';
            return;
          }
          const opt = accountFilterOptions.value[Number(v)];
          instanceAccountFilter.value = opt ? opt.groupKey : 'all';
        }
      });
      const filteredInstances = computed(() => {
        const q = instanceSearch.value.trim().toLowerCase();
        return instances.value.filter((inst) => {
          if (instanceFilter.value === 'running' && inst.status !== 'Running') return false;
          if (instanceFilter.value === 'stopped' && inst.status !== 'Stopped') return false;
          if (instanceFilter.value === 'spot' && (!inst.spotStrategy || inst.spotStrategy === 'NoSpot')) return false;
          if (instanceFilter.value === 'alert' && !issue(inst)) return false;
          if (instanceAccountFilter.value !== 'all' && inst.groupKey !== instanceAccountFilter.value) return false;
          if (instanceTagFilter.value && !(inst.customTags || []).includes(instanceTagFilter.value)) return false;
          if (instanceOwnerFilter.value !== 'all') {
            const kind = inst.owner?.kind || 'free';
            if (instanceOwnerFilter.value === 'failover' && !['failover', 'runtime'].includes(kind)) return false;
            if (instanceOwnerFilter.value !== 'failover' && kind !== instanceOwnerFilter.value) return false;
          }
          if (!q) return true;
          const hay = [
            inst.customName, inst.displayName, inst.instanceName, inst.instanceId,
            inst.accountRemark, inst.remark, inst.customNote, ...(inst.customTags || []),
            inst.publicIp, inst.privateIp, inst.regionId, inst.instanceType, ...(inst.boundDomains || [])
          ].join(' ').toLowerCase();
          return hay.includes(q);
        });
      });

      const visibleInstances=computed(()=>activeTab.value==='dashboard'?scopeInstances.value:filteredInstances.value);
      const groupedVisibleInstances = computed(() => {
        const byKey = new Map();
        const accounts = config.value.Accounts || [];
        for (const inst of visibleInstances.value) {
          const gk = inst.groupKey || '__ungrouped__';
          if (!byKey.has(gk)) {
            const accIdx = accounts.findIndex((a) => a.groupKey === gk);
            const acc = accIdx >= 0 ? accounts[accIdx] : null;
            const displayIdx = accIdx >= 0 ? accIdx + 1 : byKey.size + 1;
            const pool = rowPool(inst);
            let monthlyCostLabel = '';
            if (acc?.billing?.enabled && isFiniteMoney(acc.billing.monthly_cost)) {
              const cur = acc.billing.cost_currency || acc.billing.currency || ((acc.siteType || 'china') === 'china' ? 'CNY' : 'USD');
              const baseLabel = formatCurrencyWithCode(acc.billing.monthly_cost, cur);
              const cnyApprox = formatCnyApprox(acc.billing.monthly_cost, cur, true);
              monthlyCostLabel = (baseLabel && baseLabel !== '--' && cnyApprox) ? `${baseLabel} (${cnyApprox})` : baseLabel;
            }
            byKey.set(gk, {
              groupKey: gk,
              account: acc,
              accountIdx: displayIdx,
              remark: privacy.value ? `账号 #${displayIdx}` : (acc?.remark || inst.accountRemark || inst.remark || `账号 ${displayIdx}`),
              site: instAccountSite(inst),
              regionId: acc?.regionId || inst.regionId || '',
              color: acc ? accountGroupColor(acc) : instAccountColor(inst),
              note: privacy.value ? '' : (acc?.note || ''),
              pool,
              monthlyCostLabel,
              runningCount: 0,
              items: []
            });
          }
          const bucket = byKey.get(gk);
          bucket.items.push(inst);
          if (inst.status === 'Running') bucket.runningCount++;
        }
        return [...byKey.values()];
      });
      // --- Formatting Helpers ---
      const formatGB = (v) => `${(Number(v) || 0).toFixed(2)} GB`;
      const formatPct = (v) => `${Math.min(999, Number(v) || 0).toFixed(1)}%`;
      const formatRate = (bps) => {
        const n = Number(bps) || 0;
        if (n <= 0) return '0 bps';
        if (n >= 1e9) return `${(n / 1e9).toFixed(2)} Gbps`;
        if (n >= 1e6) return `${(n / 1e6).toFixed(2)} Mbps`;
        if (n >= 1e3) return `${(n / 1e3).toFixed(1)} Kbps`;
        return `${Math.round(n)} bps`;
      };
      const formatTime = (ts) => {
        if (!ts) return '--';
        const d = typeof ts === 'number' ? new Date(ts > 1e12 ? ts : ts * 1000) : new Date(ts);
        if (Number.isNaN(d.getTime())) return String(ts);
        return d.toLocaleString('zh-CN', { hour12: false });
      };
      const isFiniteMoney = (value) => value != null && typeof value !== 'boolean' && (typeof value !== 'string' || value.trim() !== '') && Number.isFinite(Number(value));
      const formatCurrencyValue = (value, currency = 'CNY') => API.formatCurrencyValue(value, currency);
      const formatCurrencyWithCode = (value, currency = 'CNY') => {
        const formatted = formatCurrencyValue(value, currency);
        if (!formatted || formatted === '--' || formatted === '—') return formatted;
        const cur = String(currency || 'CNY').trim().toUpperCase();
        if (!cur || formatted.toUpperCase().includes(cur)) return formatted;
        return `${formatted} ${cur}`;
      };
      const formatCnyApprox = (value, currency = 'CNY', compact = false) => {
        if (value == null || typeof value === 'boolean' || (typeof value === 'string' && !value.trim())) return '';
        const num = Number(value);
        if (!Number.isFinite(num)) return '';
        if (String(currency || '').trim().toUpperCase() !== 'USD') return '';
        const rate = Number(effectiveUsdRate.value);
        if (!Number.isFinite(rate) || rate <= 0) return '';
        const cny = num * rate;
        if (Math.abs(cny) > 0 && Math.abs(cny) < 0.01) {
          return cny < 0
            ? (compact ? '约 -<¥0.01' : '约 -<¥0.01 人民币')
            : (compact ? '约 <¥0.01' : '约 <¥0.01 人民币');
        }
        const abs = Math.abs(cny);
        const formatted = abs.toFixed(2);
        const sign = cny < 0 && Number(formatted) !== 0 ? '-' : '';
        return compact ? `约 ${sign}¥${formatted}` : `约 ${sign}¥${formatted} 人民币`;
      };
      const formatUsdApproxFromCny = (cnyVal) => {
        if (cnyVal == null || typeof cnyVal === 'boolean' || (typeof cnyVal === 'string' && !cnyVal.trim())) return '';
        const num = Number(cnyVal);
        const rate = Number(effectiveUsdRate.value);
        if (!Number.isFinite(num) || !Number.isFinite(rate) || rate <= 0) return '';
        const usd = num / rate;
        const abs = Math.abs(usd);
        if (abs > 0 && abs < 0.01) {
          return usd < 0 ? '约 -<$0.01 USD' : '约 <$0.01 USD';
        }
        const formatted = abs.toFixed(2);
        const sign = usd < 0 && Number(formatted) !== 0 ? '-' : '';
        return `约 ${sign}$${formatted} USD`;
      };
      const refreshingFxRate = ref(false);
      let fxRateSeq = 0;
      const refreshFxRateNow = async () => {
        if (refreshingFxRate.value || !loggedIn.value) return;
        const seq = ++fxRateSeq;
        refreshingFxRate.value = true;
        try {
          const res = await API.postJSON('refresh_fx_rate', {});
          if (seq !== fxRateSeq || !loggedIn.value) return;
          const nextRate = res?.rate && Number(res.rate.usd) > 0
            ? {
                usd: Number(res.rate.usd),
                date: res.rate.date || extra.insights.rate?.date || window.ECSDashboard.referenceRate.date,
                source: res.rate.source || extra.insights.rate?.source || '官方参考汇率'
              }
            : null;
          if (nextRate) {
            const formatted = nextRate.usd.toFixed(4);
            const syncedRate = { ...nextRate, usd: Number(formatted) };
            extra.syncRate(syncedRate);
            for (const acc of (config.value.Accounts || [])) {
              acc.rate = { ...syncedRate };
            }
          }
          notifyToast(privacy.value ? '已同步最新官方参考汇率' : (res?.message || '已同步最新官方参考汇率'), 'success', true);
        } catch (e) {
          if (seq === fxRateSeq && loggedIn.value) {
            notifyToast(privacy.value ? '同步汇率失败，请稍后重试' : (e?.message || '同步汇率失败'), 'error', true);
          }
        } finally {
          if (seq === fxRateSeq) refreshingFxRate.value = false;
        }
      };
      const billingCurrencySuffix = (value, currency = 'CNY') => {
        if (!isFiniteMoney(value)) return '';
        const cur = String(currency || 'CNY').trim().toUpperCase();
        return (cur === 'USD' || cur === 'CNY') ? ` ${cur}` : '';
      };
      const billingFooterCurrencyNote = (acc) => {
        const cur = String(acc?.billing?.cost_currency || acc?.billing?.currency || siteDefaultCurrency(acc?.siteType)).trim().toUpperCase();
        if (cur === 'USD') {
          const src = extra?.insights?.rate?.source || accountTotal.value.rate?.source || '官方参考中间价';
          return `参考汇率：${src} 1 USD ≈ ${Number(effectiveUsdRate.value).toFixed(4)} CNY`;
        }
        if (cur === 'CNY') return '币种：人民币 (CNY)';
        return `币种：${cur}`;
      };
      const formatBillingAmount = (value, currency = 'CNY') => BillingDisplay?.amount ? BillingDisplay.amount(value, currency) : formatCurrencyValue(value, currency);
      const statusText = (s) => ({ Running: '运行中', Stopped: '已停止', Starting: '启动中', Stopping: '停止中', Releasing: '释放中', Pending: '创建中' }[s] || (privacy.value ? '未知' : s) || '未知');
      const statusBadgeClass = (s) => ({ Running: 'tag-live', Stopped: 'tag-muted', Starting: 'tag-signal', Stopping: 'tag-warn', Releasing: 'tag-cutoff' }[s] || 'tag-muted');
      const softBreakerLabel = (state) => ({ eip_unbound: 'EIP 已解绑', sg_blocked: '安全组出站拦截', sg_pending: '安全组部分完成或待复核' }[state] || state);
      const thresholdActionLabel = (a) => ({
        stop_and_notify: '自动停机',
        unbind_eip_and_notify: '解绑 EIP 软熔断',
        block_sg_and_notify: '安全组断网软熔断',
        notify_only: '仅告警'
      }[a] || (privacy.value ? '保护策略' : a));
      const ddnsConfigured = computed(() => {
        const d = config.value?.Ddns;
        if (!d || !String(d.domain || '').trim()) return false;
        const p = d.provider || 'cloudflare';
        if (p === 'cloudflare') return !!String(d.cloudflare?.token || '').trim();
        return !!String(d[p]?.id || '').trim() && !!String(d[p]?.secret || '').trim();
      });
      const goConfigureDDNS = () => {
        rotationModal.open = false;
        activeTab.value = 'settings';
        settingsSubTab.value = 'ddns';
      };

      const rotationModeLabel = (m) => ({ budget: '月费预算接力', composite: '复合条件轮换', runtime: '时长均衡', shift: '联合换班', balance: '流量均衡', failover: '主备切换' }[m] || m);
      const formatDutyDuration = (hours) => {
        const h = Number(hours) || 0;
        if (h <= 0) return '0 小时';
        if (h >= 24) {
          const days = h / 24;
          return Number.isInteger(days) ? `${days} 天` : `${days.toFixed(1)} 天`;
        }
        return Number.isInteger(h) ? `${h} 小时` : `${h.toFixed(1)} 小时`;
      };
      const ownerBadgeText = (inst) => {
        const own = inst?.owner;
        if (!own || !own.kind || own.kind === 'free') return '闲散手动';
        const base = own.label || ({ keepalive: '单机保活', shift: '联合换班', balance: '流量均衡', budget: '预算接力', composite: '复合轮换', failover: '主备切换', runtime: '时长均衡' }[own.kind] || '闲散手动');
        return own.duty && own.kind !== 'keepalive' ? `${base} · 当班` : base;
      };
      const formatMoneyPrecise = (val, currency = 'USD', withCode = false) => {
        if (val == null || typeof val === 'boolean' || (typeof val === 'string' && !val.trim()) || !Number.isFinite(Number(val))) return '—';
        const n = Number(val);
        const cur = String(currency || 'USD').trim().toUpperCase();
        const sym = cur === 'CNY' ? '¥' : cur === 'USD' ? '$' : (cur ? cur + ' ' : '');
        const abs = Math.abs(n);
        const digits = (abs > 0 && abs < 0.01) ? 4 : (cur === 'USD' && abs < 10 ? 3 : 2);
        const formatted = abs.toFixed(digits);
        const sign = n < 0 && Number(formatted) !== 0 ? '-' : '';
        const out = `${sign}${sym}${formatted}`;
        if (withCode && (cur === 'USD' || cur === 'CNY')) return `${out} ${cur}`;
        return out;
      };
      const healthStateLabel = (st) => ({ ok: '探活正常', degraded: '探活波动', failed: '探活异常', paused: '已暂停', unknown: '待探测' }[st?.state] || '待探测');
      const healthStateClass = (st) => ({ ok: 'tag-live', degraded: 'tag-warn', failed: 'tag-cutoff', paused: 'tag-muted', unknown: 'tag-muted' }[st?.state] || 'tag-muted');
      const ownerBadgeClass = (inst) => {
        const kind = inst?.owner?.kind || 'free';
        return ['owner-chip', 'owner-' + kind, inst?.owner?.duty ? 'duty' : ''].filter(Boolean).join(' ');
      };
      const formatCountdown = (targetUnix) => {
        const target = Number(targetUnix) || 0;
        if (!target) return '';
        const diff = target - nowTick.value;
        if (diff <= 0) return '即将执行';
        const totalMin = Math.max(1, Math.ceil(diff / 60));
        const d = Math.floor(totalMin / 1440);
        const h = Math.floor((totalMin % 1440) / 60);
        const m = totalMin % 60;
        if (d > 0) return h > 0 ? `${d}天${h}小时` : `${d}天`;
        if (h > 0) return m > 0 ? `${h}小时${m}分` : `${h}小时`;
        return `${m}分钟`;
      };

      const copyPhase = ref('');
      let copyTick = 0;
      const copyPolicy = async (text) => {
        const tick = ++copyTick;
        copyPhase.value = 'pending';
        const ok = await copyText(text, 'RAM 策略 JSON 已复制');
        if (tick !== copyTick) return;
        copyPhase.value = ok ? 'success' : 'failed';
        setTimeout(() => { if (tick === copyTick) copyPhase.value = ''; },2200);
      };
      const copyText = async (text, label = '已复制到剪贴板') => {
        if (privacy.value || !text) return;
        try {
          await navigator.clipboard.writeText(String(text));
          notifyToast(label, 'success', 2200);
          return true;
        } catch (_) {
          const ta = document.createElement('textarea');
          ta.value = String(text);
          document.body.appendChild(ta);
          ta.select();
          let copied = false;
          try { copied = document.execCommand('copy'); } catch (_) {}
          finally { ta.remove(); }
          if (copied) notifyToast(label, 'success', 2200);
          else notifyToast('浏览器未允许复制，请手动选中内容复制', 'warning');
          return copied;
        }
      };

      // --- Data Fetching ---
      let configSeq = 0;
      let statusSeq = 0;
      let rotationSeq = 0;
      let keepaliveSeq = 0;
      let dnsSeq = 0;
      let spotTplSeq = 0;
      let apiKeySeq = 0;
      let sessionSeq = 0;
      let passkeySeq = 0;
      let accountAssetsSeq = 0;
      let orphanSeq = 0;
      let batchAuditSeq = 0;
      let priceQuoteSeq = 0;
      let spotRadarSeq = 0;
      let createDiskSeq = 0;
      let budgetSimSeq = 0;
      let accountTestSeq = 0;
      let caExecSeq = 0;

      const fetchConfig = async (preserveDirtySettings = false) => {
        const seq = ++configSeq;
        const data = await API.getJSON('get_config');
        if (seq !== configSeq || !loggedIn.value) return;
        backupStatus.value=data.backup_status||'';
        delete data.backup_status;
        savedThreshold.value=Number(data.traffic_threshold)||95;
        savedAction.value=data.threshold_action||'stop_and_notify';
        const merged = { ...defaultConfig(), ...data };
        merged.AppBrand = { ...defaultConfig().AppBrand, ...(data.AppBrand || {}) };
        merged.Ddns = { ...defaultConfig().Ddns, ...(data.Ddns || {}), cloudflare: { ...defaultConfig().Ddns.cloudflare, ...(data.Ddns?.cloudflare || {}) } };
        merged.Notification = {
          ...defaultConfig().Notification,
          ...(data.Notification || {}),
          telegram: { ...defaultConfig().Notification.telegram, ...(data.Notification?.telegram || {}) },
          webhook: { ...defaultConfig().Notification.webhook, ...(data.Notification?.webhook || {}) },
          bark: { ...defaultConfig().Notification.bark, ...(data.Notification?.bark || {}) }
        };
        merged.Accounts = Array.isArray(data.Accounts) ? data.Accounts : [];

        if (preserveDirtySettings && settingsDirty.value) {
          const baseObj = JSON.parse(configBaseline.value || '{}');
          config.value.dry_run = merged.dry_run;
          config.value.passkey_count = merged.passkey_count;
          passkeyEnabled.value = (merged.passkey_count || 0) > 0;
          if (config.value.enable_billing === baseObj.enable_billing) {
            config.value.enable_billing = merged.enable_billing;
          }
          configBaseline.value = JSON.stringify({ ...baseObj, dry_run: merged.dry_run, enable_billing: merged.enable_billing });
          config.value.Accounts = merged.Accounts;
        } else {
          config.value = merged;
          configBaseline.value = API.buildSettingsSnapshot(config.value);
        }
        const accRate = merged.Accounts.find((a) => Number.isFinite(Number(a?.rate?.usd)) && Number(a.rate.usd) > 0)?.rate;
        if (accRate && extra?.insights) {
          const cur = extra.insights.rate;
          const nextUsd = Number(accRate.usd);
          const nextDate = accRate.date || '';
          const nextSource = accRate.source || '';
          if (!cur || Number(cur.usd) !== nextUsd || (cur.date || '') !== nextDate || (cur.source || '') !== nextSource) {
            extra.syncRate({ usd: nextUsd, date: nextDate, source: nextSource }, { cancelLoad: false, preserveDirty: true });
          }
        }
        brand.name = merged.AppBrand.name || 'ECS 控制台';
        brand.logo_url = merged.AppBrand.logo_url || '';
        if (merged.AppBrand.logo_preset && logos.some(l => l.id === merged.AppBrand.logo_preset)) {
          brand.logo_preset = merged.AppBrand.logo_preset;
          logoChoice.value = merged.AppBrand.logo_preset;
        }
        persistBrandCache(brand);

      };

      const fetchStatusData = async () => {
        const seq = ++statusSeq;
        const res = await API.getJSON('get_status');
        if (seq !== statusSeq || !loggedIn.value) return;
        if(!Array.isArray(res.data))throw new Error('实例数据格式异常');
        instances.value = res.data.map(i=>({...i,stale:!!i.sample&&i.status==='Running'&&(!i.sample.lastGood||Date.now()/1000-i.sample.lastGood>Math.max(180,2*(res.sync_interval||600)))}));
        systemLastRun.value = res.system_last_run || '';
        syncInterval.value = Number(res.sync_interval) || 600;
      };

      const monitor = window.ECSOverview.setup({Vue:window.Vue, Charts,pools,visiblePools,poolIndex,nowTick,savedThreshold,syncInterval,
        overviewCharts,trendPoints,dashboardChartRange,activeTab,loggedIn,allowMotion});
      let overviewSeq=0;
      const fetchOverviewCharts = async () => {
        const seq=++overviewSeq;
        try {
          const requested=poolKey.value;
          const res = await API.getJSON('get_overview_charts', {groupKey:requested});
          if(seq!==overviewSeq || requested!==poolKey.value)return;
          if(!loggedIn.value)return;
          overviewCharts.events = Array.isArray(res.events) ? res.events : [];
          overviewCharts.history_24h = res.history_24h || [];
          overviewCharts.history_30d = res.history_30d || [];
          overviewCharts.account_bars = res.account_bars || [];
          if (requested && !selectedPool.value) poolKey.value='';
          nextTick(() => renderDashboardCharts());
        } catch (e) {throw e}
      };

      const renderDashboardCharts = () => {
        if (activeTab.value !== 'dashboard') return;
        if (trendChartEl.value) {
          Charts.renderTrafficTrend(trendChartEl.value,trendPoints.value,dashboardChartRange.value,isDark.value,uiStyle.value,monitor.pins.value);
        }
      };

      const fetchRotationGroups = async () => {
        const seq = ++rotationSeq;
        try {
          const res = await API.getJSON('get_rotation_groups');
          if (seq !== rotationSeq || !loggedIn.value) return;
          rotationGroups.value = (res.data || []).map(g=>({...g,preview:res.plans?.[g.id]}));
        } catch (e) { if (seq !== rotationSeq || !loggedIn.value) return; readError.value='读取失败，请重试。'+e.message;throw e }
      };

      const fetchKeepalives = async () => {
        const seq = ++keepaliveSeq;
        try {
          const res = await API.getJSON('get_keepalives');
          if (seq !== keepaliveSeq || !loggedIn.value) return;
          keepaliveRules.value = res.data || [];
        } catch (e) { if (seq !== keepaliveSeq || !loggedIn.value) return; readError.value = '读取失败，请重试。' + e.message; throw e; }
      };

      const fetchDNSRecords = async () => {
        const seq = ++dnsSeq;
        try {
          const res = await API.getJSON('get_dns_records');
          if (seq !== dnsSeq || !loggedIn.value) return;
          dnsRecords.value = res.data || [];
        } catch (e) { if (seq !== dnsSeq || !loggedIn.value) return; readError.value = '读取失败，请重试。' + e.message; throw e; }
      };

      const fetchSpotTemplates = async () => {
        const seq = ++spotTplSeq;
        try {
          const res = await API.getJSON('get_spot_templates');
          if (seq !== spotTplSeq || !loggedIn.value) return;
          spotTemplates.value = res.data || [];
        } catch (e) { if (seq !== spotTplSeq || !loggedIn.value) return; readError.value='读取失败，请重试。'+e.message;throw e }
      };

      const fetchAPIKeys = async () => {
        const seq = ++apiKeySeq;
        try {
          const res = await API.getJSON('get_api_keys');
          if (seq !== apiKeySeq || !loggedIn.value) return;
          apiKeys.value = res.data || [];
        } catch (e) { if (seq !== apiKeySeq || !loggedIn.value) return; readError.value='读取失败，请重试。'+e.message;throw e }
      };

      const fetchSessions = async () => {
        const seq = ++sessionSeq;
        try {
          const res = await API.getJSON('get_sessions');
          if (seq !== sessionSeq || !loggedIn.value) return;
          sessions.value = res.data || [];
        } catch (e) { if (seq !== sessionSeq || !loggedIn.value) return; readError.value='读取失败，请重试。'+e.message;throw e }
      };

      const fetchVersionInfo = async (opts = {}) => {
        if (opts.refresh) versionInfo.checking = true;
        try {
          const query = opts.refresh ? { refresh: '1' } : (opts.remote ? { remote: '1' } : {});
          const res = await API.getJSON('version_info', query);
          versionInfo.version = res.version || 'dev';
          versionInfo.commit = res.commit || 'dev';
          versionInfo.build_date = res.build_date || '';
          if (res.deployment) {
            versionInfo.deployment = res.deployment;
            if (!releaseModal.selectedMode && res.deployment.commands?.length) {
              releaseModal.selectedMode = res.deployment.commands[0].mode;
            }
          }
          if (res.release) versionInfo.release = res.release;
          return res;
        } catch (e) {
          if (!opts.silent) {
            readError.value = '读取失败，请重试。' + e.message;
            throw e;
          }
          return null;
        } finally {
          if (opts.refresh) versionInfo.checking = false;
        }
      };
      const refreshReleaseNow = async () => {
        const res = await fetchVersionInfo({ refresh: true, silent: true });
        if (!res) { notifyToast('版本检测请求失败，请稍后重试', 'error'); return; }
        const rel = res.release || {};
        if (rel.error) { notifyToast(rel.error, 'warning', 4000); return; }
        if (rel.updateAvailable && !rel.localDev) {
          dismissedReleaseVer.value = '';
          localStore.removeItem('ecs_dismissed_release');
          notifyToast(`发现新版本容器 ${rel.latestVersion || 'latest'}`, 'success', 4000);
        } else if (rel.localDev) {
          notifyToast(`当前为本地开发构建，最新容器镜像为 ${rel.latestVersion || 'latest'}`, 'info', 3500);
        } else {
          notifyToast(`当前已是最新容器镜像（${rel.currentVersion || versionInfo.version}）`, 'success', 3000);
        }
      };
      const onReleaseRedDotClick = (openExternal = true) => {
        if (!releaseModal.selectedMode && versionInfo.deployment?.commands?.length) {
          releaseModal.selectedMode = versionInfo.deployment.commands[0].mode;
        }
        releaseModal.open = true;
        if (openExternal) {
          const targetUrl = versionInfo.release?.containerPageUrl || versionInfo.deployment?.containerPageUrl || 'https://github.com/clawpai/CDT-ecs/pkgs/container/cdt-ecs';
          try { window.open(targetUrl, '_blank', 'noopener,noreferrer'); } catch (_) {}
        }
      };
      const dismissReleaseBanner = () => {
        const key = versionInfo.release?.latestVersion || versionInfo.release?.latestDigest || 'latest';
        dismissedReleaseVer.value = key;
        localStore.setItem('ecs_dismissed_release', key);
      };

      let pollTimer=null, refreshing=false, lastConfigRead=0;
      const reloadView=async(force=true)=>{
        if(!loggedIn.value||refreshing)return;
        refreshing=true;
        try{
          const actions=[fetchStatusData()];
          if(force || activeTab.value==='accounts'||Date.now()-lastConfigRead>120000){
            actions.push(fetchConfig(true).then(()=>{lastConfigRead=Date.now()}));
          }
          if(['dashboard','instances','accounts'].includes(activeTab.value))actions.push(fetchOverviewCharts());
          if(activeTab.value==='accounts' && (force || !v4?.cdtDiag?.loaded))actions.push(v4?.loadCDTDiagnostics(false));
          if(activeTab.value==='instances' && (force || !v4?.swasState?.loaded))actions.push(v4?.loadSWASInstances());
          if(activeTab.value==='rotation')actions.push(fetchRotationGroups(),fetchSpotTemplates(),fetchKeepalives(),fetchDNSRecords(),v4?.loadStockWatches());
          if(activeTab.value==='settings'&&settingsSubTab.value==='ddns')actions.push(fetchDNSRecords(),fetchRotationGroups());
          if(activeTab.value==='settings'&&settingsSubTab.value==='security')actions.push(fetchSessions(),fetchPasskeys());
          if(activeTab.value==='settings'&&settingsSubTab.value==='apikeys')actions.push(fetchAPIKeys());
          const results=await Promise.allSettled(actions);
          const fail=results.find(r=>r.status==='rejected');
          readError.value=fail?'更新失败，当前数据可能过期。'+fail.reason.message:'';
        }finally{refreshing=false}
      };
      const loadAllAuthenticatedData=async()=>{
        try {
          await reloadView(true);
        } finally {
          if (loggedIn.value) initialDataLoaded.value = true;
        }
        if(!loggedIn.value)return;
        if (activeTab.value === 'logs') {
          if (privacy.value) logController.state.search = '';
          logController.start();
        }
        nextTick(() => renderDashboardCharts());
        await Promise.allSettled([fetchVersionInfo({ remote: true, silent: true }),fetchSpotTemplates()]);
        stopPolling();
        pollTimer=setInterval(()=>{if(!document.hidden)reloadView(false)},30000);
      };
      const stopPolling=()=>{clearInterval(pollTimer);pollTimer=null};

      let v4 = null;

      // --- Auth Actions ---
      const handleLogoutLocal = () => {
        drawerSeq++;
        probeSeq++;
        eipPreviewSeq++;
        pollSequence++;
        wizardPreflightSeq++;
        billSequence++;
        metricsSeq++;
        sgSeq++;
        opsSnapSeq++;
        caSeq++;
        caExecSeq++;
        fxRateSeq++;
        priceQuoteSeq++;
        spotRadarSeq++;
        createDiskSeq++;
        budgetSimSeq++;
        accountTestSeq++;
        statusSeq++;
        configSeq++;
        rotationSeq++;
        keepaliveSeq++;
        dnsSeq++;
        spotTplSeq++;
        apiKeySeq++;
        sessionSeq++;
        passkeySeq++;
        accountAssetsSeq++;
        orphanSeq++;
        batchAuditSeq++;
        refreshingFxRate.value = false;
        setAuthHint(false);
        initialDataLoaded.value = false;
        bootError.value = '';
        loggedIn.value = false;
        try {
          sessionStore.removeItem('ecs_active_tab');
          sessionStore.removeItem('ecs_settings_sub_tab');
        } catch (_) {}
        keyCreateSeq++;newKeyForm.busy=false;newKeyForm.createdRawKey='';tasks.open=false;tasks.items=[];
        backupState.exportPassword='';backupCurrentPassword.value='';backupState.restorePassword='';backupState.restoreFile=null;
        sim.result=null;poolKey.value='';activity.value=[];readError.value='';
        overviewSeq++;Object.assign(overviewCharts,{history_24h:[],history_30d:[],account_bars:[],events:[]});
        activeTab.value='dashboard';settingsSubTab.value='protection';
        stopPolling();
        logController.stop();
        API.clearCsrfToken();
        instances.value = [];
        config.value = defaultConfig();
        configBaseline.value = API.buildSettingsSnapshot(config.value);
        rotationGroups.value = [];
        keepaliveRules.value = [];
        dnsRecords.value = [];
        spotTemplates.value = [];
        apiKeys.value = [];
        sessions.value = [];
        passkeys.value = [];
        newPasskeyName.value = '';
        editingPasskeyId.value = 0;
        editingPasskeyName.value = '';
        Object.assign(versionInfo, { version: 'dev', commit: 'dev', build_date: '', deployment: null, release: null, checking: false });
        Object.assign(releaseModal, { open: false, selectedMode: '' });
        Object.assign(eipModal, { open: false, step: 1, loading: false, busy: false, inst: null, instId: 0, preview: null, keepOld: true, confirmedConfig: false, task: null });
        Object.assign(orphanAudit, { scanning: false, scannedAt: 0, items: [], wasteByCurrency: {}, warnings: [], error: '', cleaningKey: '' });
        Object.assign(dnsTestState, { busy: false, ok: false, message: '' });
        backupState.preview = null;
        Object.assign(drawerMetrics, { loading: false, data: null, error: '', calibrating: false });
        Object.assign(accountAssets, { loading: false, loaded: false, groups: [], prepaidEcs: [], error: '' });
        Object.assign(batchAudit, { open: false, running: false, passed: 0, total: 0, results: [] });
        Object.assign(budgetSim, { open: false, loading: false, title: '', data: null, error: '' });
        Object.assign(priceQuote, { loading: false, data: null, error: '' });
        Object.assign(spotRadar, { loading: false, items: [], error: '' });
        Object.assign(sgModal, { open: false, inst: null, direction: 'ingress', loading: false, busy: false, sgId: '', clientIp: '', rules: [] });
        Object.assign(sgModal.form, { ipProtocol: 'tcp', portRange: '22', cidr: '', useClientIp: true, ttlMinutes: 60, ddnsDomain: '', description: '', policy: 'accept', priority: 1 });
        Object.assign(opsModal, { open: false, inst: null, instId: 0, busy: false, loadingSnaps: false, disks: [], snapshots: [] });
        opsModal.attr.password = '';
        opsModal.reinstall.password = '';
        opsModal.reinstall.confirmInstanceId = '';
        Object.assign(caModal, { open: false, inst: null, loading: false, running: '', status: null, output: null, error: '' });
        clearProbeModalSensitive();
        clearAccountModalSensitive();
        spotModal.form.loginPassword = '';
        batchFailures.value = [];
        labelModal.open = false;
        labelModal.busy = false;
        labelModal.inst = null;
        Object.assign(labelModal.form, { accountId: 0, customName: '', customTags: [], tagInput: '', customNote: '', colorTag: '', syncCloudName: false });
        Object.assign(batchLabelModal, { open: false, busy: false, mode: 'add_tags', tags: [], tagInput: '', colorTag: '' });
        accountLabelModal.open = false;
        accountLabelModal.busy = false;
        Object.assign(accountLabelModal.form, { groupKey: '', remark: '', colorTag: '', note: '' });
        cancelEditDNSRecord();
        wizardModal.preflight = null;
        wizardModal.form.note = '';
        rotationModal.form.note = '';
        for (const k of Object.keys(dnsVerifyMap)) delete dnsVerifyMap[k];
        selectedInstanceIds.value = [];
        instanceSearch.value = '';
        instanceFilter.value = 'all';
        instanceOwnerFilter.value = 'all';
        instanceAccountFilter.value = 'all';
        instanceTagFilter.value = '';
        v4?.resetV4OnLogout();
        closeAllModals();
      };

      const submitSetup = async () => {
        loginError.value = '';
        if (!setupForm.setup_token.trim()) { loginError.value = '请输入初始化 Token'; return; }
        if (setupForm.admin_password.length < 6 || setupForm.admin_password.length > 72) {
          loginError.value = '管理员密码长度需要 6 到 72 字符'; return;
        }
        if (setupForm.admin_password !== setupForm.confirm_password) {
          loginError.value = '两次输入的密码不一致'; return;
        }
        loginBusy.value = true;
        try {
          const res = await API.request('index.php?action=setup', {
            method: 'POST',
            skipAuthHook: true,
            headers: { 'X-Setup-Token': setupForm.setup_token.trim() },
            body: JSON.stringify({
              admin_password: setupForm.admin_password,
              traffic_threshold: Number(setupForm.traffic_threshold) || 95
            })
          });
          const data = await res.json().catch(() => ({}));
          if (!res.ok || !data.success) throw new Error(data.error || data.message || '初始化失败');
          initialized.value = true;
          setAuthHint(true);
          initialDataLoaded.value = false;
          loggedIn.value = true;
          setupForm.setup_token = '';
          setupForm.admin_password = '';
          setupForm.confirm_password = '';
          notifyToast('初始化完成，欢迎使用 ECS 控制台', 'success');
          await loadAllAuthenticatedData();
        } catch (err) {
          loginError.value = err.message;
        } finally {
          loginBusy.value = false;
        }
      };

      const submitPasswordLogin = async () => {
        loginError.value = '';
        if (!loginPassword.value) { loginError.value = '请输入管理员密码'; return; }
        loginBusy.value = true;
        try {
          const data = await API.postJSON('login', { password: loginPassword.value }, { skipAuthHook: true });
          if (!data.success) throw new Error(data.message || '密码错误');
          loginPassword.value = '';
          setAuthHint(true);
          initialDataLoaded.value = false;
          loggedIn.value = true;
          notifyToast('登录成功', 'success', 2000);
          await loadAllAuthenticatedData();
        } catch (err) {
          loginError.value = err.message;
        } finally {
          loginBusy.value = false;
        }
      };

      const loginWithPasskey = async () => {
        loginError.value = '';
        loginBusy.value = true;
        try {
          const options = await API.postJSON('passkey_login_start', {}, { skipAuthHook: true });
          const pk = options.publicKey || options;
          pk.challenge = b64uToBuf(pk.challenge);
          if (Array.isArray(pk.allowCredentials)) {
            pk.allowCredentials = pk.allowCredentials.map((c) => ({ ...c, id: b64uToBuf(c.id) }));
          }
          const cred = await navigator.credentials.get({ publicKey: pk });
          const payload = {
            id: cred.id,
            rawId: bufToB64u(cred.rawId),
            type: cred.type,
            response: {
              authenticatorData: bufToB64u(cred.response.authenticatorData),
              clientDataJSON: bufToB64u(cred.response.clientDataJSON),
              signature: bufToB64u(cred.response.signature),
              userHandle: cred.response.userHandle ? bufToB64u(cred.response.userHandle) : null
            }
          };
          const res = await API.postJSON('passkey_login_finish', payload, { skipAuthHook: true });
          if (!res.success) throw new Error(res.message || 'Passkey 验证失败');
          setAuthHint(true);
          initialDataLoaded.value = false;
          loggedIn.value = true;
          notifyToast('Passkey 登录成功', 'success', 2000);
          await loadAllAuthenticatedData();
        } catch (err) {
          loginError.value = err?.name === 'NotAllowedError' ? '已取消 Passkey 验证' : (err.message || 'Passkey 登录失败');
        } finally {
          loginBusy.value = false;
        }
      };

      const passkeys = ref([]);
      const passkeyBusy = ref(false);
      const newPasskeyName = ref('');
      const editingPasskeyId = ref(0);
      const editingPasskeyName = ref('');

      const fetchPasskeys = async () => {
        const seq = ++passkeySeq;
        try {
          const res = await API.getJSON('list_passkeys');
          if (seq !== passkeySeq || !loggedIn.value) return;
          passkeys.value = res.data || [];
        } catch (_) {}
      };
      const startRenamePasskey = (pk) => {
        editingPasskeyId.value = pk.id;
        editingPasskeyName.value = pk.name || '';
      };
      const saveRenamePasskey = async (pk) => {
        const name = String(editingPasskeyName.value || '').trim();
        if (!name) { notifyToast('设备备注不能为空', 'warning'); return; }
        passkeyBusy.value = true;
        try {
          await API.postJSON('rename_passkey', { id: pk.id, name });
          editingPasskeyId.value = 0;
          notifyToast('通行密钥备注已更新', 'success');
          await fetchPasskeys();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          passkeyBusy.value = false;
        }
      };
      const deletePasskey = async (pk) => {
        const res = await askConfirm({ title: '移除通行密钥', message: `确定删除通行密钥「${pk.name}」？删除后该设备将无法免密登录。`, confirmText: '删除', danger: true });
        if (!res.ok) return;
        passkeyBusy.value = true;
        try {
          const out = await API.postJSON('delete_passkey', { id: pk.id });
          config.value.passkey_count = out.count ?? Math.max(0, (config.value.passkey_count || 1) - 1);
          passkeyEnabled.value = config.value.passkey_count > 0;
          notifyToast('通行密钥已移除', 'success');
          await fetchPasskeys();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          passkeyBusy.value = false;
        }
      };

      const registerPasskey = async () => {
        try {
          const options = await API.postJSON('passkey_register_start', {});
          const pk = options.publicKey || options;
          pk.challenge = b64uToBuf(pk.challenge);
          pk.user.id = b64uToBuf(pk.user.id);
          if (Array.isArray(pk.excludeCredentials)) {
            pk.excludeCredentials = pk.excludeCredentials.map((c) => ({ ...c, id: b64uToBuf(c.id) }));
          }
          const cred = await navigator.credentials.create({ publicKey: pk });
          const payload = {
            id: cred.id,
            rawId: bufToB64u(cred.rawId),
            type: cred.type,
            response: {
              attestationObject: bufToB64u(cred.response.attestationObject),
              clientDataJSON: bufToB64u(cred.response.clientDataJSON)
            }
          };
          const devName = newPasskeyName.value.trim();
          const res = await API.postJSON('passkey_register_finish', payload, devName ? { params: { name: devName } } : {});
          config.value.passkey_count = res.count ?? (config.value.passkey_count + 1);
          passkeyEnabled.value = config.value.passkey_count > 0;
          newPasskeyName.value = '';
          notifyToast('Passkey 注册成功', 'success');
          await fetchPasskeys();
        } catch (err) {
          notifyToast(err?.name === 'NotAllowedError' ? '已取消注册' : err.message, 'error');
        }
      };

      const doLogout = async () => {
        try { await API.postJSON('logout', {}); } catch (_) {}
        handleLogoutLocal();
        notifyToast('已安全退出登录', 'info', 2500);
      };

      // --- Instance Actions ---
      const syncAllInstances = async () => {
        syncingAll.value = true;
        try {
          const res = await API.postJSON('sync_instances', {});
          if (Array.isArray(res.data)) instances.value = res.data.map(i=>({...i,stale:!!i.sample&&i.status==='Running'&&(!i.sample.lastGood||Date.now()/1000-i.sample.lastGood>Math.max(180,2*(res.sync_interval||600)))}));
          await Promise.all([fetchConfig(true),fetchOverviewCharts()]);
          notifyToast('实例已同步', 'success');
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          syncingAll.value = false;
        }
      };

      const refreshInstance = async (inst) => {
        busyIds[inst.id] = true;
        try {
          const res = await API.postJSON('refresh_account', { id: inst.id });
          await fetchStatusData();
          if(res.traffic_status==='error')notifyToast(res.traffic_message||'流量更新失败','warning');
          else if (res.billing_error) notifyToast(res.billing_error, 'warning');
          else notifyToast(`已刷新 ${inst.instanceName || inst.instanceId}`, 'success', 2200);
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          busyIds[inst.id] = false;
        }
      };

      const controlInstance = async (inst, action) => {
        let forceStop = false;
        if (action === 'stop') {
          const res = await askConfirm({
            title: '确认停止实例',
            message: `确定停止实例 ${inst.instanceName || inst.instanceId} (${inst.regionId})？当前全局停机模式为「${config.value.shutdown_mode === 'StopCharging' ? '省钱停机' : '普通停机'}」。`,
            confirmText: '确认停机',
            danger: true,
            extraCheckboxLabel: '强制停机（ForceStop，相当于直接断电，防止系统挂起卡住）'
          });
          if (!res.ok) return;
          forceStop = res.extra;
        }
        busyIds[inst.id] = true;
        try {
          await API.postJSON('control_instance', { accountId: inst.id, action, forceStop });
          notifyToast(action === 'start' ? '已提交开机指令' : '已提交停机指令', 'success');
          await fetchStatusData();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          busyIds[inst.id] = false;
        }
      };

      const rebootInstance = async (inst) => {
        const res = await askConfirm({
          title: '重启实例',
          message: `确定重启实例 ${inst.instanceName || inst.instanceId}？`,
          confirmText: '确认重启',
          extraCheckboxLabel: '强制重启（ForceStop）'
        });
        if (!res.ok) return;
        busyIds[inst.id] = true;
        try {
          await API.postJSON('reboot_instance', { accountId: inst.id, forceStop: res.extra });
          notifyToast('重启指令已提交', 'success');
          await fetchStatusData();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          busyIds[inst.id] = false;
        }
      };

      const runMonitorNow = async () => {
        syncingAll.value = true;
        try {
          const res = await API.postJSON('run_monitor_now', {});
          notifyToast(res.message || '已触发立即巡检', 'success');
          setTimeout(() => { if (loggedIn.value) reloadView(false); }, 1500);
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          syncingAll.value = false;
        }
      };

      const updatePreferredStopMode = async (inst, mode) => {
        try {
          await API.postJSON('set_preferred_stop_mode', { accountId: inst.id, preferredStopMode: mode });
          inst.preferredStopMode = mode;
          notifyToast('实例停机偏好已更新', 'success', 2000);
        } catch (err) {
          notifyToast(err.message, 'error');
        }
      };

      const canDragInstances = computed(() =>
        !privacy.value && !instanceSearch.value && instanceFilter.value === 'all' && instanceOwnerFilter.value === 'all' && instanceAccountFilter.value === 'all' && !instanceTagFilter.value && !instanceGroupByAccount.value && instances.value.length > 1
      );
      const onInstanceDragStart = (inst) => { draggingInstId.value = inst.id; };
      const onInstanceDrop = async (targetInst) => {
        const fromId = draggingInstId.value;
        draggingInstId.value = null;
        if (!fromId || !targetInst || fromId === targetInst.id) return;
        const list = instances.value.slice();
        const fromIdx = list.findIndex((x) => x.id === fromId);
        const toIdx = list.findIndex((x) => x.id === targetInst.id);
        if (fromIdx < 0 || toIdx < 0) return;
        const [moved] = list.splice(fromIdx, 1);
        list.splice(toIdx, 0, moved);
        instances.value = list;
        try {
          await API.postJSON('reorder_instances', { ids: list.map((x) => x.id) });
          notifyToast('实例排序已保存', 'success', 1800);
        } catch (err) {
          notifyToast(err.message, 'error');
          await fetchStatusData();
        }
      };

      // --- 4-Step One-Click EIP Replacement Wizard ---
      const eipModal = reactive({
        open: false, step: 1, loading: false, busy: false,
        inst: null, instId: 0, preview: null, keepOld: true, confirmedConfig: false, task: null
      });
      const eipModalInst = computed(() => instances.value.find((x) => x.id === eipModal.instId) || eipModal.inst);
      let eipPollTimer = null;
      const stopEipPoll = () => { clearTimeout(eipPollTimer); eipPollTimer = null; };
      const isTerminalEipState = (st) => ['old_kept', 'completed', 'rolled_back', 'failed'].includes(st);
      const eipStateLabel = (st) => ({
        preparing: '环境校验中', allocating: '申请新 EIP 中', switching: '解绑切换与带宽包入组中',
        sync_dns: '同步域名解析中', cleanup_old: '释放旧 EIP 中', releasing_old: '释放保留旧 EIP 中',
        rolling_back: '回退至旧 EIP 中', old_kept: '新 IP 已生效 · 旧 IP 已保留',
        completed: '更换完成', rolled_back: '已回退至原 IP', failed: '执行中止（请核对日志）'
      }[st] || st);

      const pollEipTask = (accountId) => {
        stopEipPoll();
        const tick = async () => {
          if (!loggedIn.value) return;
          try {
            const res = await API.getJSON('get_eip_replace', { accountId });
            if (res.data) {
              if (eipModal.open && (eipModal.instId === accountId || eipModal.inst?.id === accountId)) eipModal.task = res.data;
              if (isTerminalEipState(res.data.state)) {
                await fetchStatusData();
                if (activeTab.value === 'rotation' || settingsSubTab.value === 'ddns') await fetchDNSRecords().catch(() => {});
                return;
              }
            }
          } catch (_) {}
          if (eipModal.open && (eipModal.instId === accountId || eipModal.inst?.id === accountId)) {
            eipPollTimer = setTimeout(tick, 1800);
          }
        };
        eipPollTimer = setTimeout(tick, 1200);
      };

      let eipPreviewSeq = 0;
      const closeEipModal = () => {
        eipPreviewSeq++;
        stopEipPoll();
        eipModal.loading = false;
        eipModal.open = false;
      };

      const replaceInstanceIP = async (inst, forceFresh = false) => {
        if (!inst) return;
        const seq = ++eipPreviewSeq;
        const targetId = inst.id;
        stopEipPoll();
        eipModal.inst = inst;
        eipModal.instId = targetId;
        eipModal.preview = null;
        eipModal.keepOld = true;
        eipModal.confirmedConfig = false;
        eipModal.task = inst.eipTask || null;
        eipModal.open = true;
        if (!forceFresh && inst.eipTask && !['completed', 'rolled_back'].includes(inst.eipTask.state)) {
          eipModal.loading = false;
          eipModal.step = 4;
          if (!isTerminalEipState(inst.eipTask.state)) pollEipTask(targetId);
          return;
        }
        eipModal.step = 1;
        eipModal.loading = true;
        try {
          const res = await API.getJSON('preview_eip_replace', { accountId: targetId });
          if (seq !== eipPreviewSeq || !eipModal.open || eipModal.instId !== targetId) return;
          eipModal.preview = res.data || null;
          if (res.data?.profile?.deletionProtection) eipModal.keepOld = true;
        } catch (err) {
          if (seq === eipPreviewSeq && eipModal.open && eipModal.instId === targetId) {
            notifyToast(err.message, 'error');
          }
        } finally {
          if (seq === eipPreviewSeq) eipModal.loading = false;
        }
      };

      const startFreshEipReplace = (inst) => replaceInstanceIP(inst, true);

      const retryFailedEip = async (inst) => {
        if (!inst) return;
        busyIds[inst.id] = true;
        try {
          const res = await API.postJSON('retry_eip_replace', { accountId: inst.id });
          eipPreviewSeq++;
          eipModal.loading = false;
          eipModal.inst = inst;
          eipModal.instId = inst.id;
          eipModal.task = res.data;
          eipModal.step = 4;
          eipModal.open = true;
          pollEipTask(inst.id);
          notifyToast('已从失败阶段重新发起重试', 'info');
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          busyIds[inst.id] = false;
        }
      };

      const refreshEipPreview = async () => {
        const target = eipModalInst.value;
        if (!target) return;
        const seq = ++eipPreviewSeq;
        const targetId = target.id;
        eipModal.loading = true;
        try {
          const res = await API.getJSON('preview_eip_replace', { accountId: targetId });
          if (seq !== eipPreviewSeq || !eipModal.open || eipModal.instId !== targetId) return;
          eipModal.preview = res.data || null;
          eipModal.confirmedConfig = false;
          notifyToast('已刷新云端 EIP 配置核对单', 'success', 1800);
        } catch (err) {
          if (seq === eipPreviewSeq && eipModal.open && eipModal.instId === targetId) {
            notifyToast(err.message, 'error');
          }
        } finally {
          if (seq === eipPreviewSeq) eipModal.loading = false;
        }
      };

      const submitEipReplace = async () => {
        const target = eipModalInst.value;
        if (!target) return;
        if (!eipModal.preview?.confirmToken) { notifyToast('请先完成配置核对', 'warning'); return; }
        eipModal.busy = true;
        try {
          const res = await API.postJSON('start_eip_replace', {
            accountId: target.id,
            keepOld: !!eipModal.keepOld,
            confirmToken: eipModal.preview.confirmToken
          });
          eipPreviewSeq++;
          eipModal.loading = false;
          eipModal.task = res.data;
          eipModal.step = 4;
          pollEipTask(target.id);
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          eipModal.busy = false;
        }
      };

      const rollbackRetainedEip = async (inst) => {
        if (!inst) return;
        const modalTask = (eipModal.open && (eipModal.instId === inst.id || eipModal.inst?.id === inst.id)) ? eipModal.task : null;
        const oldIp = inst.eipTask?.oldIp || modalTask?.oldIp || '原 IP';
        const newIp = inst.eipTask?.newIp || modalTask?.newIp || inst.publicIp || '新 IP';
        const ok = await askConfirm({
          title: '确认回退至旧公网 IP',
          message: `将把实例 ${inst.instanceName || inst.instanceId} 重新绑定回保留的旧 EIP (${oldIp})，恢复域名解析，并自动移出共享带宽包、释放新申请的 EIP (${newIp})。`,
          confirmText: '确认回退 IP',
          danger: true
        });
        if (!ok.ok) return;
        busyIds[inst.id] = true;
        try {
          const res = await API.postJSON('rollback_eip_replace', { accountId: inst.id });
          eipPreviewSeq++;
          eipModal.loading = false;
          eipModal.inst = inst;
          eipModal.instId = inst.id;
          eipModal.task = res.data;
          eipModal.step = 4;
          eipModal.open = true;
          pollEipTask(inst.id);
          notifyToast('已开始回退至旧公网 IP', 'info');
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          busyIds[inst.id] = false;
        }
      };

      const releaseRetainedEip = async (inst) => {
        if (!inst) return;
        const modalTask = (eipModal.open && (eipModal.instId === inst.id || eipModal.inst?.id === inst.id)) ? eipModal.task : null;
        const oldIp = inst.eipTask?.oldIp || modalTask?.oldIp || '旧 IP';
        const ok = await askConfirm({
          title: '确认释放保留的旧 EIP',
          message: `确认新 IP 业务正常后，将从云端彻底释放保留的旧 EIP (${oldIp}) 以停止空置占压费。释放后不可再找回该旧 IP。`,
          confirmText: '确认释放旧 IP',
          danger: true
        });
        if (!ok.ok) return;
        busyIds[inst.id] = true;
        try {
          const res = await API.postJSON('release_old_eip', { accountId: inst.id });
          if (eipModal.open && (eipModal.instId === inst.id || eipModal.inst?.id === inst.id)) {
            eipModal.task = res.data;
            pollEipTask(inst.id);
          } else {
            setTimeout(() => fetchStatusData(), 1500);
          }
          notifyToast('已提交释放保留的旧 EIP', 'success');
          await fetchStatusData();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          busyIds[inst.id] = false;
        }
      };

      // --- Per-Instance Single Keepalive Modal ---
      const keepaliveModal = reactive({
        open: false, busy: false,
        form: {
          accountId: 0, enabled: true,
          allDay: true, startTime: '08:00', endTime: '23:00',
          allMonth: true, startDay: 1, endDay: 31,
          preferredStopMode: ''
        }
      });

      const applyKeepaliveAccountToForm = (accountId) => {
        const inst = instances.value.find((i) => i.id === Number(accountId)) || null;
        const rule = inst?.keepalive || keepaliveRules.value.find((r) => r.accountId === Number(accountId)) || null;
        const hasClock = !!(rule && (rule.startTime || rule.endTime) && !(rule.startTime === '00:00' && rule.endTime === '24:00'));
        const hasDays = !!(rule && (rule.startDay > 0 || rule.endDay > 0) && !(rule.startDay === 1 && rule.endDay === 31));
        Object.assign(keepaliveModal.form, {
          accountId: inst?.id || rule?.accountId || Number(accountId) || 0,
          enabled: rule ? !!rule.enabled : true,
          allDay: !hasClock,
          startTime: hasClock ? (rule.startTime || '08:00') : '08:00',
          endTime: hasClock ? (rule.endTime || '23:00') : '23:00',
          allMonth: !hasDays,
          startDay: hasDays ? (rule.startDay || 1) : 1,
          endDay: hasDays ? (rule.endDay || 31) : 31,
          preferredStopMode: inst?.preferredStopMode || ''
        });
      };

      const onKeepaliveAccountChange = () => {
        applyKeepaliveAccountToForm(keepaliveModal.form.accountId);
      };

      const openKeepaliveModal = (instOrRule = null) => {
        let targetId = 0;
        if (instOrRule && instOrRule.instanceId) {
          targetId = instOrRule.id;
        } else if (instOrRule && instOrRule.accountId) {
          targetId = instOrRule.accountId;
        } else {
          const inst = instances.value.find((i) => !i.owner || i.owner.kind === 'free' || i.owner.kind === 'keepalive') || instances.value[0] || null;
          targetId = inst?.id || 0;
        }
        applyKeepaliveAccountToForm(targetId);
        keepaliveModal.open = true;
      };

      const saveKeepaliveModal = async () => {
        if (!keepaliveModal.form.accountId) { notifyToast('请选择目标实例', 'warning'); return; }
        keepaliveModal.busy = true;
        try {
          await API.postJSON('save_keepalive', {
            accountId: Number(keepaliveModal.form.accountId),
            enabled: !!keepaliveModal.form.enabled,
            startTime: keepaliveModal.form.allDay ? '' : keepaliveModal.form.startTime,
            endTime: keepaliveModal.form.allDay ? '' : keepaliveModal.form.endTime,
            startDay: keepaliveModal.form.allMonth ? 0 : Number(keepaliveModal.form.startDay) || 1,
            endDay: keepaliveModal.form.allMonth ? 0 : Number(keepaliveModal.form.endDay) || 31,
            preferredStopMode: keepaliveModal.form.preferredStopMode || ''
          });
          notifyToast('单机保活策略已保存', 'success');
          keepaliveModal.open = false;
          await Promise.all([fetchKeepalives(), fetchStatusData()]);
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          keepaliveModal.busy = false;
        }
      };

      const toggleKeepaliveEnabled = async (rule) => {
        try {
          await API.postJSON('save_keepalive', { ...rule, enabled: !rule.enabled });
          await Promise.all([fetchKeepalives(), fetchStatusData()]);
          notifyToast(!rule.enabled ? '单机保活已启用' : '单机保活已暂停', 'success', 2000);
        } catch (err) {
          notifyToast(err.message, 'error');
        }
      };

      const removeKeepaliveRule = async (accountId) => {
        const res = await askConfirm({ title: '移除单机保活规则', message: '确定移除该实例的独立单机保活与运行窗口规则？', confirmText: '确认移除', danger: true });
        if (!res.ok) return;
        try {
          await API.postJSON('delete_keepalive', { accountId });
          await Promise.all([fetchKeepalives(), fetchStatusData()]);
          notifyToast('单机保活规则已移除', 'success');
        } catch (err) {
          notifyToast(err.message, 'error');
        }
      };

      // --- Explicit Multi-Record DNS Management ---
      const dnsForm = reactive({ id: 0, record: '', recordType: 'A', targetValue: '', note: '', proxied: false, ttl: 120, busy: false, syncingAll: false });
      watch(() => config.value.Ddns?.provider, (provider) => {
        if (provider !== 'cloudflare' && Number(dnsForm.ttl) === 1) {
          dnsForm.ttl = 120;
        }
      });
      const draggingDnsId = ref(null);
      const parseDnsTargetValue = (val) => {
        if (!val || !val.includes(':')) return { targetKind: '', targetId: 0 };
        const [kind, idStr] = val.split(':');
        return { targetKind: kind, targetId: Number(idStr) || 0 };
      };
      const formatDnsTargetValue = (rec) => (rec?.targetKind && rec?.targetId ? `${rec.targetKind}:${rec.targetId}` : '');

      const editDNSRecord = (rec) => {
        dnsForm.id = rec.id || 0;
        dnsForm.record = rec.record || '';
        dnsForm.recordType = String(rec.recordType || 'A').toUpperCase();
        dnsForm.targetValue = formatDnsTargetValue(rec);
        dnsForm.note = rec.note || '';
        dnsForm.proxied = !!rec.proxied;
        dnsForm.ttl = Number(rec.ttl) || 120;
      };
      const cancelEditDNSRecord = () => {
        dnsForm.id = 0;
        dnsForm.record = '';
        dnsForm.recordType = 'A';
        dnsForm.targetValue = '';
        dnsForm.note = '';
        dnsForm.proxied = false;
        dnsForm.ttl = 120;
      };

      const saveDNSRecordForm = async () => {
        if (!dnsForm.record.trim()) { notifyToast('请输入子域名前缀或完整域名', 'warning'); return; }
        dnsForm.busy = true;
        try {
          const { targetKind, targetId } = parseDnsTargetValue(dnsForm.targetValue);
          const res = await API.postJSON('save_dns_record', {
            id: dnsForm.id || 0,
            record: dnsForm.record.trim(),
            recordType: dnsForm.recordType || 'A',
            targetKind,
            targetId,
            note: (dnsForm.note || '').trim(),
            proxied: !!dnsForm.proxied,
            ttl: Number(dnsForm.ttl) || 120
          });
          cancelEditDNSRecord();
          if (res.warning) notifyToast(`记录已保存，但立即解析同步提示：${res.warning}`, 'warning');
          else notifyToast('DNS 域名绑定已保存', 'success');
          await Promise.all([fetchDNSRecords(), fetchStatusData(), fetchRotationGroups()]);
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          dnsForm.busy = false;
        }
      };

      const quickBindDNSRecord = async (rec, newTargetVal) => {
        const { targetKind, targetId } = parseDnsTargetValue(newTargetVal);
        busyIds['dns-' + rec.id] = true;
        try {
          const res = await API.postJSON('bind_dns_record', { id: rec.id, targetKind, targetId });
          if (res.warning) notifyToast(`绑定已更新，解析同步提示：${res.warning}`, 'warning');
          else notifyToast(targetKind ? '绑定已更新并触发解析同步' : '已解除绑定', 'success', 2200);
          await Promise.all([fetchDNSRecords(), fetchStatusData(), fetchRotationGroups()]);
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          busyIds['dns-' + rec.id] = false;
        }
      };

      const syncOneDNSRecord = async (rec) => {
        busyIds['dns-' + rec.id] = true;
        try {
          const res = await API.postJSON('sync_dns_record', { id: rec.id });
          notifyToast(res.message || '域名解析已校验同步', 'success', 2200);
          await fetchDNSRecords();
        } catch (err) {
          notifyToast(err.message, 'error');
          await fetchDNSRecords().catch(() => {});
        } finally {
          busyIds['dns-' + rec.id] = false;
        }
      };

      const syncAllDNSRecordsNow = async () => {
        dnsForm.syncingAll = true;
        try {
          const res = await API.postJSON('sync_all_dns_records', {});
          notifyToast(`${res.message || '同步完成'}（${res.synced || 0} 条）`, 'success');
          await fetchDNSRecords();
        } catch (err) {
          notifyToast(err.message, 'error');
          await fetchDNSRecords().catch(() => {});
        } finally {
          dnsForm.syncingAll = false;
        }
      };

      const removeDNSRecord = async (rec) => {
        const ok = await askConfirm({ title: '删除域名记录绑定', message: `确定从面板移除域名记录「${rec.record}」的管理？`, confirmText: '移除', danger: true });
        if (!ok.ok) return;
        try {
          await API.postJSON('delete_dns_record', { id: rec.id });
          await Promise.all([fetchDNSRecords(), fetchStatusData(), fetchRotationGroups()]);
          notifyToast('域名记录已移除', 'success');
        } catch (err) {
          notifyToast(err.message, 'error');
        }
      };

      const onDnsDragStart = (rec) => { draggingDnsId.value = rec.id; };
      const onDnsDrop = async (targetRec) => {
        const fromId = draggingDnsId.value;
        draggingDnsId.value = null;
        if (!fromId || !targetRec || fromId === targetRec.id) return;
        const list = dnsRecords.value.slice();
        const fromIdx = list.findIndex((x) => x.id === fromId);
        const toIdx = list.findIndex((x) => x.id === targetRec.id);
        if (fromIdx < 0 || toIdx < 0) return;
        const [moved] = list.splice(fromIdx, 1);
        list.splice(toIdx, 0, moved);
        dnsRecords.value = list;
        try {
          await API.postJSON('reorder_dns_records', { ids: list.map((x) => x.id) });
        } catch (err) {
          notifyToast(err.message, 'error');
          await fetchDNSRecords();
        }
      };

      const openVnc = async (inst) => {
        busyIds[inst.id] = true;
        try {
          const res = await API.postJSON('get_vnc_url', { accountId: inst.id });
          if (res.url) {
            let u;
            try {
              u = new URL(res.url);
            } catch (_) {
              throw new Error('VNC 连接地址格式无效');
            }
            if (u.protocol !== 'https:' || u.hostname !== 'g.alicdn.com') {
              throw new Error('不受信任的 VNC 连接地址');
            }
            window.open(u.toString(), '_blank', 'noopener,noreferrer');
            notifyToast('已在新窗口打开阿里云 Web VNC', 'success', 2500);
          }
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          busyIds[inst.id] = false;
        }
      };

      const recoverSoftBreaker = async (inst) => {
        const res = await askConfirm({
          title: '解除软熔断并恢复网络',
          message: `将恢复实例 ${inst.instanceName || inst.instanceId} 的网络状态（${softBreakerLabel(inst.softBreakerState)}），并解除流量封锁标记。`,
          confirmText: '立即恢复'
        });
        if (!res.ok) return;
        busyIds[inst.id] = true;
        try {
          const out = await API.postJSON('recover_soft_breaker', { accountId: inst.id });
          notifyToast(out.message || '软熔断已解除', 'success');
          await fetchStatusData();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          busyIds[inst.id] = false;
        }
      };

      const releaseInstance = async (inst) => {
        const res = await askConfirm({
          title: '永久释放实例（不可撤销）',
          message: `此操作将销毁云端 ECS 实例 ${inst.instanceName || inst.instanceId} 及本控制台托管的 EIP 并清理 DDNS。`,
          confirmText: '确认永久释放',
          danger: true,
          inputLabel: `请输入实例 ID (${inst.instanceId}) 确认释放`,
          inputExpected: inst.instanceId
        });
        if (!res.ok) return;
        busyIds[inst.id] = true;
        try {
          await API.postJSON('delete_instance', { accountId: inst.id, forceStop: true });
          notifyToast('实例已进入后台释放队列', 'warning');
          await fetchStatusData();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          busyIds[inst.id] = false;
        }
      };

      // --- Bandwidth Modal (single instance or batch) ---
      const bwModal = reactive({ open: false, inst: null, batchIds: [], bandwidth: 100, busy: false });
      const openBandwidthModal = (inst) => {
        bwModal.batchIds = [];
        bwModal.inst = inst;
        bwModal.bandwidth = Number(inst.internetMaxBandwidthOut) || 100;
        bwModal.open = true;
      };
      const openBatchBandwidthModal = () => {
        const ids = selectedInstanceIds.value.slice();
        if (!ids.length) { notifyToast('请先勾选至少一台实例', 'warning'); return; }
        bwModal.inst = null;
        bwModal.batchIds = ids;
        bwModal.bandwidth = 50;
        bwModal.open = true;
      };
      const saveBandwidth = async () => {
        bwModal.busy = true;
        try {
          const targetBw = Number(bwModal.bandwidth);
          if (!Number.isInteger(targetBw) || targetBw < 1 || targetBw > (bwModal.batchIds.length ? 500 : (bwModal.inst?.bandwidthLimit || 100))) return notifyToast('带宽超出当前实例限制', 'warning');
          if (bwModal.batchIds.length > 0) {
            const out = await API.postJSON('batch_instance_action', { ids: bwModal.batchIds, op: 'modify_bandwidth', bandwidth: targetBw });
            applyBatchActionOutcome(out, `已批量调整带宽为 ${targetBw} Mbps`);
          } else {
            await API.postJSON('modify_bandwidth', { accountId: bwModal.inst.id, bandwidth: targetBw });
            notifyToast(`公网带宽峰值已调整为 ${targetBw} Mbps`, 'success');
          }
          bwModal.open = false;
          await Promise.all([fetchStatusData(), fetchOverviewCharts()]);
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          bwModal.busy = false;
        }
      };
      const restoreThrottledBandwidth = async (inst) => {
        if (!inst) return;
        const orig = Number(inst.throttledOrigBandwidth || 0);
        const res = await askConfirm({
          title: '一键恢复限速前原带宽',
          message: `将把实例 ${instDisplayName(inst)} 的公网带宽峰值恢复为 ${orig || '原'} Mbps，并解除本月自动限速标记。若本月流量仍高于自动限速触发线，请先确认是否需要调整策略。`,
          confirmText: '确认恢复'
        });
        if (!res.ok) return;
        busyIds[inst.id] = true;
        try {
          const out = await API.postJSON('restore_throttled_bandwidth', { accountId: inst.id });
          notifyToast(out.message || '已恢复原公网带宽', 'success');
          if (bwModal.open && bwModal.inst?.id === inst.id) bwModal.open = false;
          await Promise.all([fetchStatusData(), fetchOverviewCharts()]);
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          busyIds[inst.id] = false;
        }
      };
      const unlockTrafficBlock = async (inst) => {
        if (!inst?.groupKey) return;
        const res = await askConfirm({
          title: '解除流量保护锁定',
          message: `将解除实例 ${instDisplayName(inst)} 所属分组的流量封锁标记，恢复自动开机/编排调度。若当前流量仍高于阈值，下轮监控可能会再次触发保护。`,
          confirmText: '确认解除'
        });
        if (!res.ok) return;
        busyIds[inst.id] = true;
        try {
          await API.postJSON('restore_schedule_block', { groupKey: inst.groupKey });
          notifyToast('已解除流量保护锁定', 'success');
          await Promise.all([fetchConfig(true), fetchStatusData(), fetchOverviewCharts()]);
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          busyIds[inst.id] = false;
        }
      };

      // --- Local Traffic Probe Modal ---
      const probeModal = reactive({
        open: false, inst: null, loading: false, saving: false, probe: null,
        netMode: 'eip', offsetGb: 0, apiGb: 0,
        installCmd: '', headerInstallCmd: '', uninstallCmd: '', useHeaderCmd: false
      });
      let probeSeq = 0;
      const clearProbeModalSensitive = () => {
        probeModal.inst = null;
        probeModal.probe = null;
        probeModal.installCmd = '';
        probeModal.headerInstallCmd = '';
        probeModal.uninstallCmd = '';
        probeModal.useHeaderCmd = false;
      };
      const closeProbeModal = () => {
        probeSeq++;
        probeModal.open = false;
        probeModal.loading = false;
        clearProbeModalSensitive();
      };
      watch(() => probeModal.open, (v) => {
        if (!v) {
          probeSeq++;
          probeModal.loading = false;
          clearProbeModalSensitive();
        }
      });
      const openProbeModal = async (inst) => {
        if (!inst) return;
        const seq = ++probeSeq;
        const targetId = inst.id;
        probeModal.inst = inst;
        probeModal.open = true;
        probeModal.loading = true;
        probeModal.probe = null;
        probeModal.netMode = 'eip';
        probeModal.offsetGb = 0;
        probeModal.apiGb = Number(inst.trafficUsed || 0);
        probeModal.installCmd = '';
        probeModal.headerInstallCmd = '';
        probeModal.uninstallCmd = '';
        probeModal.useHeaderCmd = false;
        try {
          const res = await API.getJSON('get_probe', { accountId: targetId });
          if (seq !== probeSeq || !probeModal.open || probeModal.inst?.id !== targetId) return;
          probeModal.probe = res.data || null;
          probeModal.apiGb = Number(res.apiGb ?? inst.trafficUsed ?? 0);
          probeModal.netMode = res.data?.netMode || 'eip';
          if (res.data) {
            probeModal.offsetGb = Number((((res.data.calibrationOffsetBytes || 0)) / (1024 * 1024 * 1024)).toFixed(3));
          } else {
            probeModal.offsetGb = Number(probeModal.apiGb.toFixed(3));
          }
          probeModal.installCmd = res.installCmd || '';
          probeModal.headerInstallCmd = res.headerInstallCmd || '';
          probeModal.uninstallCmd = res.uninstallCmd || '';
        } catch (err) {
          if (seq === probeSeq && probeModal.open && probeModal.inst?.id === targetId) {
            notifyToast(err.message, 'error');
          }
        } finally {
          if (seq === probeSeq) probeModal.loading = false;
        }
      };
      const generateProbeToken = async (rotate = false) => {
        const targetId = probeModal.inst?.id;
        if (!targetId || probeModal.loading) return;
        const seq = ++probeSeq;
        const netMode = probeModal.netMode;
        probeModal.loading = true;
        try {
          const initialOffset = Number(probeModal.offsetGb) || 0;
          const res = await API.postJSON('create_probe_token', { accountId: targetId, rotate, netMode });
          let nextProbe = res.data;
          if (!rotate && initialOffset > 0) {
            const modeRes = await API.postJSON('set_probe_mode', {
              accountId: targetId,
              netMode: res.data?.netMode || netMode,
              calibrationOffsetGb: initialOffset
            }).catch(() => null);
            if (modeRes?.data) nextProbe = modeRes.data;
          }
          if (seq === probeSeq && probeModal.open && probeModal.inst?.id === targetId) {
            probeModal.probe = nextProbe;
            probeModal.netMode = nextProbe?.netMode || netMode;
            probeModal.installCmd = res.installCmd || '';
            probeModal.headerInstallCmd = res.headerInstallCmd || '';
            probeModal.uninstallCmd = res.uninstallCmd || '';
          }
          notifyToast(rotate ? '探针密钥已重置，请重新运行安装命令' : '探针安装命令已生成', 'success');
          await fetchStatusData();
        } catch (err) {
          if (seq === probeSeq && probeModal.open && probeModal.inst?.id === targetId) {
            notifyToast(err.message, 'error');
          }
        } finally {
          if (seq === probeSeq) probeModal.loading = false;
        }
      };
      const saveProbeSettings = async () => {
        if (!probeModal.inst) return;
        probeModal.saving = true;
        try {
          const res = await API.postJSON('set_probe_mode', {
            accountId: probeModal.inst.id,
            netMode: probeModal.netMode,
            calibrationOffsetGb: Number(probeModal.offsetGb) || 0
          });
          probeModal.probe = res.data || probeModal.probe;
          notifyToast('探针统计口径与初始校准值已保存', 'success');
          await fetchStatusData();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          probeModal.saving = false;
        }
      };
      const removeProbe = async () => {
        const targetId = probeModal.inst?.id;
        if (!targetId || probeModal.loading) return;
        const res = await askConfirm({ title: '停用并删除探针记录', message: '删除后该实例的旧探针 Token 将立即失效。', confirmText: '删除探针', danger: true });
        if (!res.ok || !probeModal.open || probeModal.inst?.id !== targetId) return;
        const seq = ++probeSeq;
        probeModal.loading = true;
        try {
          await API.postJSON('delete_probe', { accountId: targetId });
          if (seq === probeSeq && probeModal.open && probeModal.inst?.id === targetId) {
            probeModal.probe = null;
            probeModal.installCmd = '';
            probeModal.headerInstallCmd = '';
            probeModal.uninstallCmd = '';
          }
          notifyToast('探针记录已删除', 'success');
          await fetchStatusData();
        } catch (err) {
          if (seq === probeSeq && probeModal.open && probeModal.inst?.id === targetId) {
            notifyToast(err.message, 'error');
          }
        } finally {
          if (seq === probeSeq) probeModal.loading = false;
        }
      };

      // --- Create ECS Wizard Modal (with Spot support + one-time password reveal) ---
      const createModal = reactive({
        open: false, step: 1, busy: false, loadingDisks: false,
        diskOptions: [{ value: 'cloud_essd_entry', label: 'ESSD Entry', min: 20, max: 32768 }],
        previewId: '', previewSummary: null, previewWarnings: [], confirmed: false,
        taskId: '', task: null, showPassword: false,
        form: {
          accountGroupKey: '', regionId: '', zoneId: '', instanceName: '',
          instanceType: 'ecs.e-c1m1.large', osKey: 'debian_12', imageId: '',
          publicIpMode: 'eip', internetMaxBandwidthOut: 100,
          systemDiskCategory: 'cloud_essd_entry', systemDiskSize: 20,
          clientCidrIp: '', loginPassword: '',
          spotStrategy: 'NoSpot', spotPriceLimit: 0, spotDuration: 1, saveSpotTemplate: false
        }
      });
      let createPollTimer = null;

      const openCreateModal = () => {
        const firstAcc = config.value.Accounts?.[0];
        if (!firstAcc) {
          notifyToast('请先在「账号与费用」中添加阿里云账号组', 'warning');
          activeTab.value = 'accounts';
          return;
        }
        createModal.consumed=false;
        createModal.step = 1;
        createModal.diskOptions = [{ value: 'cloud_essd_entry', label: 'ESSD Entry', min: 20, max: 32768 }];
        priceQuoteSeq++; spotRadarSeq++; createDiskSeq++;
        priceQuote.loading = false; priceQuote.data = null; priceQuote.error = '';
        spotRadar.loading = false; spotRadar.items = []; spotRadar.error = '';
        createModal.loadingDisks = false;
        createModal.previewId = '';
        createModal.previewSummary = null;
        createModal.previewWarnings = [];
        createModal.confirmed = false;
        createModal.taskId = '';
        createModal.task = null;
        createModal.showPassword = false;
        Object.assign(createModal.form, {
          accountGroupKey: firstAcc.groupKey,
          regionId: firstAcc.regionId,
          zoneId: '',
          instanceName: '',
          instanceType: 'ecs.e-c1m1.large',
          osKey: 'debian_12',
          imageId: '',
          publicIpMode: 'eip',
          internetMaxBandwidthOut: 100,
          systemDiskCategory: 'cloud_essd_entry',
          systemDiskSize: 20,
          clientCidrIp: '',
          loginPassword: '',
          spotStrategy: 'NoSpot',
          spotPriceLimit: 0,
          spotDuration: 1,
          saveSpotTemplate: false
        });
        createModal.open = true;
      };

      const createModalCurrency = computed(() => {
        const acc = (config.value.Accounts || []).find((a) => a.groupKey === createModal.form.accountGroupKey);
        return String(acc?.billing?.cost_currency || acc?.billing?.currency || siteDefaultCurrency(acc?.siteType)).trim().toUpperCase();
      });

      let pickingSpotRadar = false;
      const onCreateAccountChange = () => {
        const acc = (config.value.Accounts || []).find((a) => a.groupKey === createModal.form.accountGroupKey);
        if (acc) createModal.form.regionId = acc.regionId;
        createModal.form.zoneId = '';
        createModal.diskOptions = [{ value: 'cloud_essd_entry', label: 'ESSD Entry', min: 20, max: 32768 }];
        createModal.form.systemDiskCategory = 'cloud_essd_entry';
        priceQuoteSeq++; spotRadarSeq++; createDiskSeq++;
        createModal.loadingDisks = false;
        priceQuote.loading = false; priceQuote.data = null; priceQuote.error = '';
        spotRadar.loading = false; spotRadar.items = []; spotRadar.error = '';
      };

      watch(() => [createModal.form.regionId, createModal.form.instanceType, createModal.form.spotStrategy], () => {
        createModal.form.zoneId = '';
        priceQuoteSeq++;
        priceQuote.loading = false; priceQuote.data = null; priceQuote.error = '';
        if (!pickingSpotRadar) {
          createDiskSeq++; spotRadarSeq++;
          createModal.loadingDisks = false;
          createModal.diskOptions = [{ value: 'cloud_essd_entry', label: 'ESSD Entry', min: 20, max: 32768 }];
          createModal.form.systemDiskCategory = 'cloud_essd_entry';
          spotRadar.loading = false; spotRadar.items = []; spotRadar.error = '';
        }
      });

      watch(
        () => [
          createModal.form.systemDiskCategory,
          createModal.form.systemDiskSize,
          createModal.form.internetMaxBandwidthOut,
          createModal.form.publicIpMode,
          createModal.form.spotDuration,
          createModal.form.zoneId
        ],
        () => {
          priceQuoteSeq++;
          priceQuote.loading = false;
          priceQuote.data = null;
          priceQuote.error = '';
        }
      );

      const selectSpotRadarZone = async (pt) => {
        if (!pt) return;
        pickingSpotRadar = true;
        try {
          createModal.form.spotStrategy = 'SpotWithPriceLimit';
          createModal.form.spotPriceLimit = Number((Number(pt.spotPrice || 0) * 1.15).toFixed(4));
          await nextTick();
          createModal.form.zoneId = pt.zoneId || '';
        } finally {
          pickingSpotRadar = false;
        }
      };

      const fetchCreateDiskOptions = async () => {
        const seq = ++createDiskSeq;
        const snap = `${createModal.form.accountGroupKey}|${createModal.form.regionId}|${createModal.form.instanceType}|${createModal.form.spotStrategy}`;
        createModal.loadingDisks = true;
        try {
          const res = await API.postJSON('get_ecs_disk_options', {
            accountGroupKey: createModal.form.accountGroupKey,
            regionId: createModal.form.regionId,
            zoneId: '',
            instanceType: createModal.form.instanceType,
            systemDiskCategory: createModal.form.systemDiskCategory,
            spotStrategy: createModal.form.spotStrategy
          });
          const curSnap = `${createModal.form.accountGroupKey}|${createModal.form.regionId}|${createModal.form.instanceType}|${createModal.form.spotStrategy}`;
          if (seq !== createDiskSeq || !loggedIn.value || !createModal.open || curSnap !== snap) return;
          const opts = res.data?.options || [];
          if (opts.length) {
            createModal.diskOptions = opts;
            createModal.form.systemDiskCategory = opts[0].value;
            if (createModal.form.systemDiskSize < (opts[0].min || 20)) {
              createModal.form.systemDiskSize = opts[0].min || 20;
            }
          }
          createModal.form.zoneId = res.data?.zoneId || '';
          notifyToast(`已检测到 ${opts.length} 种可用系统盘（可用区 ${res.data?.zoneId || '自动'}）`, 'success', 2600);
        } catch (err) {
          if (seq === createDiskSeq && loggedIn.value && createModal.open) notifyToast(err.message, 'error');
        } finally {
          if (seq === createDiskSeq) createModal.loadingDisks = false;
        }
      };

      const previewCreateECS = async () => {
        createModal.busy = true;
        try {
          const res = await API.postJSON('preview_ecs_create', { ...createModal.form });
          createModal.previewId = res.previewId;
          createModal.previewSummary = res.summary;
          createModal.previewWarnings = res.warnings || [];
          createModal.confirmed = false;
          createModal.step = 2;
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          createModal.busy = false;
        }
      };

      const submitCreateECS = async () => {
        if (!createModal.confirmed) { notifyToast('请勾选确认创建清单', 'warning'); return; }
        createModal.busy = true;
        try {
          const res = await API.postJSON('create_ecs', { previewId: createModal.previewId, confirmed: true });
          createModal.taskId = res.taskId;
          createModal.task = { status: 'queued', step: '已加入后台创建队列...' };
          createModal.step = 3;
          pollCreateTask();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          createModal.busy = false;
        }
      };

      let pollSequence=0;
      const pollCreateTask = () => {
        clearTimeout(createPollTimer);
        const seq=++pollSequence;
        const id=createModal.taskId;
        const tick=async()=>{
          if(!createModal.open||seq!==pollSequence)return;
          try{
            const {data}=await API.getJSON('get_ecs_create_task',{taskId:id,peek:1});
            if(seq!==pollSequence)return;
            createModal.task=data;
            if(data.status==='success'||data.status==='failed'){
              if(data.status==='success')await Promise.allSettled([fetchStatusData(),fetchSpotTemplates()]);
              return;
            }
          }catch(e){if(seq===pollSequence)notifyToast('任务查询失败，可从创建记录重试。'+e.message,'error');return}
          createPollTimer=setTimeout(tick,2500);
        };
        tick();
      };
      const closeCreateModal=()=>{
        pollSequence++;clearTimeout(createPollTimer);
        priceQuoteSeq++; spotRadarSeq++; createDiskSeq++;
        createModal.loadingDisks = false;
        priceQuote.loading = false; spotRadar.loading = false;
        createModal.task=null;createModal.taskId='';createModal.form.loginPassword='';
        createModal.open=false;
      };

      // --- Spot Auto-Rebuild Template Modal ---
      const spotModal = reactive({
        open: false, busy: false,
        form: {
          id: 0, accountId: 0, groupKey: '', instanceId: '', enabled: true,
          regionId: '', zoneId: '', instanceType: '', fallbackInstanceTypesText: '', imageId: '', osKey: 'debian_12',
          instanceName: '', vpcId: '', vswitchId: '', securityGroupId: '',
          systemDiskCategory: 'cloud_essd_entry', systemDiskSize: 20, internetMaxBandwidthOut: 100,
          publicIpMode: 'eip', eipAllocationId: '', spotStrategy: 'SpotAsPriceGo',
          spotPriceLimit: 0, spotDuration: 1, loginPort: 22, clientCidrIp: '0.0.0.0/0',
          loginPassword: '', cooldownSeconds: 300, maxRebuildsPerDay: 3
        }
      });
      const spotModalCurrency = computed(() => {
        const acc = (config.value.Accounts || []).find((a) => a.groupKey === spotModal.form.groupKey)
          || (spotModal.form.accountId ? accountGroupOf({ accountId: spotModal.form.accountId }) : null);
        return String(acc?.billing?.cost_currency || acc?.billing?.currency || siteDefaultCurrency(acc?.siteType)).trim().toUpperCase();
      });
      watch(() => spotModal.open, (v) => {
        if (!v) {
          spotRadarSeq++;
          spotRadar.loading = false;
          spotModal.form.loginPassword = '';
        }
      });
      const openSpotModalForInstance = (inst) => {
        spotRadarSeq++;
        spotRadar.loading = false; spotRadar.items = []; spotRadar.error = '';
        const existing = spotTemplates.value.find((t) => t.accountId === inst.id || (t.instanceId && t.instanceId === inst.instanceId));
        if (existing) {
          Object.assign(spotModal.form, { ...existing, fallbackInstanceTypesText: (existing.fallbackInstanceTypes || []).join(', '), loginPassword: '' });
        } else {
          Object.assign(spotModal.form, {
            id: 0, accountId: inst.id, groupKey: inst.groupKey, instanceId: inst.instanceId, enabled: true,
            regionId: inst.regionId, zoneId: inst.zoneId || '', instanceType: inst.instanceType || 'ecs.e-c1m1.large',
            fallbackInstanceTypesText: '',
            imageId: '', osKey: 'debian_12', instanceName: inst.instanceName || '',
            vpcId: inst.vpcId || '', vswitchId: inst.vswitchId || '', securityGroupId: inst.securityGroupId || '',
            systemDiskCategory: 'cloud_essd_entry', systemDiskSize: 20, internetMaxBandwidthOut: inst.internetMaxBandwidthOut || 100,
            publicIpMode: inst.publicIpMode || 'eip', eipAllocationId: inst.eipAllocationId || '',
            spotStrategy: inst.spotStrategy && inst.spotStrategy !== 'NoSpot' ? inst.spotStrategy : 'SpotAsPriceGo',
            spotPriceLimit: Number(inst.spotPriceLimit) || 0, spotDuration: 1, loginPort: 22, clientCidrIp: '0.0.0.0/0',
            loginPassword: '', cooldownSeconds: 300, maxRebuildsPerDay: 3
          });
        }
        spotModal.open = true;
      };
      const editSpotTemplate = (tpl) => {
        spotRadarSeq++;
        spotRadar.loading = false; spotRadar.items = []; spotRadar.error = '';
        Object.assign(spotModal.form, { ...tpl, fallbackInstanceTypesText: (tpl.fallbackInstanceTypes || []).join(', '), loginPassword: '' });
        spotModal.open = true;
      };
      const onSpotOsChange = () => {
        spotModal.form.imageId = '';
        const isWin = String(spotModal.form.osKey || '').toLowerCase().startsWith('windows');
        if (isWin && (!spotModal.form.loginPort || Number(spotModal.form.loginPort) === 22)) {
          spotModal.form.loginPort = 3389;
        } else if (!isWin && Number(spotModal.form.loginPort) === 3389) {
          spotModal.form.loginPort = 22;
        }
      };
      const saveSpotTemplate = async () => {
        spotModal.busy = true;
        try {
          const fallbacks = String(spotModal.form.fallbackInstanceTypesText || '').split(/[,，;\s]+/).map((s) => s.trim()).filter(Boolean);
          await API.postJSON('save_spot_template', { ...spotModal.form, fallbackInstanceTypes: fallbacks });
          notifyToast('抢占式自动重建模板已保存', 'success');
          spotModal.form.loginPassword = '';
          spotModal.open = false;
          await fetchSpotTemplates();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          spotModal.busy = false;
        }
      };
      const deleteSpotTemplate = async (tpl) => {
        const res = await askConfirm({ title: '删除重建模板', message: `确认删除模板 ${tpl.instanceName || tpl.instanceType}？`, confirmText: '删除', danger: true });
        if (!res.ok) return;
        try {
          await API.postJSON('delete_spot_template', { id: tpl.id });
          notifyToast('模板已删除', 'success');
          await fetchSpotTemplates();
        } catch (err) {
          notifyToast(err.message, 'error');
        }
      };
      const triggerSpotRebuild = async (tpl) => {
        const res = await askConfirm({ title: '手动触发抢占式重建', message: `将立即在后台按模板「${tpl.instanceName || tpl.instanceType}」创建新抢占式实例并尝试复用原 EIP 与 DDNS。`, confirmText: '立即重建' });
        if (!res.ok) return;
        try {
          const out = await API.postJSON('trigger_spot_rebuild', { id: tpl.id });
          notifyToast(out.message || '已加入后台重建队列', 'success');
        } catch (err) {
          notifyToast(err.message, 'error');
        }
      };

      // --- Rotation Group Modal ---
      const rotationModal = reactive({
        open: false, busy: false,
        form: {
          id: 0, name: '', note: '', mode: 'shift', enabled: false, shiftHours: 6, balanceDiffGb: 10,
          shiftScheduleType: 'timetable', // 'timetable' | 'month' | 'hours'
          windowAllDay: true, windowStart: '08:00', windowEnd: '24:00',
          runWindowEnabled: false, runWindowStart: '10:00', runWindowEnd: '02:30',
          evalIntervalHours: 1, failoverEnabled: true,
          budgetLimit: 0.42, budgetCurrency: 'USD', budgetStrategy: 'relay', budgetDiff: 0.05,
          budgetIncludeUnposted: true, budgetBasis: 'pretax', budgetExhaustedAction: 'stop_all', budgetRefreshMinutes: 15,
          triggerLogic: 'or',
          triggerTrafficEnabled: true, triggerTrafficGb: 180,
          triggerDurationEnabled: true, triggerDurationValue: 3, triggerDurationUnit: 'day',
          triggerBudgetEnabled: false, triggerBudgetLimit: 0.42,
          compositeExhaustedAction: 'stop_all',
          hcEnabled: false, hcProtocol: 'tcp', hcPort: 443, hcPath: '/', hcIntervalSec: 60, hcTimeoutSec: 5, hcFailThreshold: 3, hcAction: 'alert_only',
          plan:{port:0,warm:0,grace:0,cooldown:0,simulate:false,hours:[]},
          fallbackIp:'', domainRecord: '', dnsMode: 'single_active', dnsProxied: false,
          memberIds: [], memberConfigs: []
        }
      });
      const draggingRotMemberIdx = ref(-1);

      const durationToHours = (val, unit) => {
        const n = Number(val) || 0;
        if (n <= 0) return 0;
        return unit === 'day' ? Number((n * 24).toFixed(2)) : Number(n.toFixed(2));
      };
      const unpackDurationHours = (hours) => {
        const h = Number(hours) || 0;
        if (h <= 0) return { enabled: false, value: 3, unit: 'day' };
        if (h >= 12 && Math.abs(h / 12 - Math.round(h / 12)) < 0.001) {
          return { enabled: true, value: Number((h / 24).toFixed(2)), unit: 'day' };
        }
        return { enabled: true, value: Number(h.toFixed(2)), unit: 'hour' };
      };
      const setCompositeDurationPreset = (days) => {
        rotationModal.form.triggerDurationEnabled = true;
        rotationModal.form.triggerDurationUnit = 'day';
        rotationModal.form.triggerDurationValue = days;
      };
      const setWizardDurationPreset = (days) => {
        wizardModal.form.triggerDurationEnabled = true;
        wizardModal.form.triggerDurationUnit = 'day';
        wizardModal.form.triggerDurationValue = days;
      };
      const onDurationUnitSwitch = (formObj, nextUnit) => {
        const prev = formObj.triggerDurationUnit;
        if (prev === nextUnit) return;
        const val = Number(formObj.triggerDurationValue) || 0;
        if (val > 0) {
          if (nextUnit === 'hour' && prev === 'day') {
            formObj.triggerDurationValue = Math.round(val * 24 * 10) / 10;
          } else if (nextUnit === 'day' && prev === 'hour') {
            formObj.triggerDurationValue = Math.max(0.05, Number((val / 24).toFixed(2)));
          }
        }
        formObj.triggerDurationUnit = nextUnit;
      };
      const buildCompositeRuleSummary = (f, fallbackCurrency = 'USD') => {
        const parts = [];
        if (f.triggerTrafficEnabled && Number(f.triggerTrafficGb) > 0) {
          parts.push(`【本月流量 ≥ ${Number(f.triggerTrafficGb)} GB】`);
        }
        const durHrs = f.triggerDurationEnabled ? durationToHours(f.triggerDurationValue, f.triggerDurationUnit) : 0;
        if (durHrs > 0) {
          const desc = f.triggerDurationUnit === 'day'
            ? `${Number(f.triggerDurationValue)} 天 (${durHrs}h)`
            : `${durHrs} 小时`;
          parts.push(`【本轮连续值班 ≥ ${desc}】`);
        }
        if (f.triggerBudgetEnabled && Number(f.triggerBudgetLimit) > 0) {
          const cur = (f.budgetCurrency || fallbackCurrency || 'USD').toUpperCase();
          parts.push(`【单号月费 ≥ ${formatMoneyPrecise(f.triggerBudgetLimit, cur)}】`);
        }
        if (!parts.length) {
          return '请至少勾选启用 1 项切换条件（流量红线 / 连续值班时长 / 月费红线）。';
        }
        const joiner = f.triggerLogic === 'and' ? ' 且同时满足 ' : ' 或 ';
        const tail = f.compositeExhaustedAction === 'keep_lowest'
          ? '；若全员均触及月度红线，保留余量最充裕节点继续服役。'
          : '；若全员均触及月度红线，全组省钱停机保护。';
        return `当前规则：当值班账号满足 ${parts.join(joiner)} 时，自动省钱停机并切换下一台健康备机${tail}`;
      };
      const siteDefaultCurrency = (siteType) => (siteType === 'china' || siteType === 'domestic') ? 'CNY' : 'USD';
      const rotationGroupCurrency = (rg) => {
        const explicit = String(rg?.plan?.budgetCurrency || rg?.poolSummary?.budgetCurrency || '').toUpperCase();
        if (explicit === 'USD' || explicit === 'CNY') return explicit;
        const accs = config.value.Accounts || [];
        const accByKey = new Map(accs.map((a) => [a.groupKey, a]));
        for (const m of (rg?.members || [])) {
          const cur = String(m.costCurrency || '').toUpperCase();
          if (cur === 'USD' || cur === 'CNY') return cur;
          const inst = instances.value.find((i) => i.id === m.accountId);
          const g = inst && accByKey.get(inst.groupKey);
          const st = m.siteType || g?.siteType;
          if (st) return siteDefaultCurrency(st);
        }
        if (accs.length > 0 && accs.every((a) => a.siteType === 'china' || a.siteType === 'domestic')) return 'CNY';
        return 'USD';
      };
      const resolvedRotationCurrency = computed(() => {
        const raw = (rotationModal.form.budgetCurrency || '').toUpperCase();
        if (raw === 'USD' || raw === 'CNY') return raw;
        const accs = config.value.Accounts || [];
        const accByKey = new Map(accs.map((a) => [a.groupKey, a]));
        for (const id of rotationModal.form.memberIds) {
          const inst = instances.value.find((i) => i.id === id);
          const g = inst && accByKey.get(inst.groupKey);
          if (g) return (g.siteType === 'china' || g.siteType === 'domestic') ? 'CNY' : 'USD';
        }
        if (accs.length > 0 && accs.every((a) => a.siteType === 'china' || a.siteType === 'domestic')) return 'CNY';
        return 'USD';
      });
      watch(resolvedRotationCurrency, (next, prev) => {
        if (!rotationModal.open || !prev || next === prev) return;
        if (next === 'CNY' && prev === 'USD') {
          if (Number(rotationModal.form.budgetLimit) === 0.42) rotationModal.form.budgetLimit = 5;
          if (Number(rotationModal.form.triggerBudgetLimit) === 0.42) rotationModal.form.triggerBudgetLimit = 5;
        } else if (next === 'USD' && prev === 'CNY') {
          if (Number(rotationModal.form.budgetLimit) === 5) rotationModal.form.budgetLimit = 0.42;
          if (Number(rotationModal.form.triggerBudgetLimit) === 5) rotationModal.form.triggerBudgetLimit = 0.42;
        }
      }, { flush: 'sync' });
      const compositeRuleSummary = computed(() => buildCompositeRuleSummary(rotationModal.form, resolvedRotationCurrency.value));
      const wizardCompositeRuleSummary = computed(() => buildCompositeRuleSummary(wizardModal.form, resolvedWizardCurrency.value));

      const syncRotationMemberConfigs = () => {
        const byId = new Map(rotationModal.form.memberConfigs.map((c) => [c.accountId, c]));
        rotationModal.form.memberConfigs = rotationModal.form.memberIds.map((accId, idx) => {
          const existing = byId.get(accId);
          if (existing) return existing;
          return {
            accountId: accId,
            slotName: `班次 ${idx + 1}`,
            startTime: '',
            endTime: '',
            startDay: 0,
            endDay: 0,
            offAction: (rotationModal.form.mode === 'budget' || rotationModal.form.mode === 'composite') ? 'stop' : 'keep',
            disabled: false
          };
        });
      };
      watch(() => rotationModal.form.mode, (nextMode) => {
        if ((nextMode === 'budget' || nextMode === 'composite') && !rotationModal.form.id) {
          rotationModal.form.memberConfigs.forEach((c) => {
            if (!c.offAction || c.offAction === 'keep') c.offAction = 'stop';
          });
        }
      });

      const equalSplitShiftHours = () => {
        syncRotationMemberConfigs();
        const active = rotationModal.form.memberConfigs.filter((c) => !c.disabled);
        if (!active.length) return;
        const totalMin = 1440;
        const step = Math.floor(totalMin / active.length);
        const fmt = (m) => `${String(Math.floor(m / 60)).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`;
        active.forEach((c, i) => {
          const s = i * step;
          const e = i === active.length - 1 ? 1440 : (i + 1) * step;
          c.startTime = fmt(s);
          c.endTime = e === 1440 ? '24:00' : fmt(e);
        });
      };

      const equalSplitShiftDays = () => {
        syncRotationMemberConfigs();
        const active = rotationModal.form.memberConfigs.filter((c) => !c.disabled);
        if (!active.length) return;
        const total = 31;
        const base = Math.floor(total / active.length);
        let cur = 1;
        active.forEach((c, i) => {
          c.startDay = cur;
          c.endDay = i === active.length - 1 ? 31 : Math.min(31, cur + base - 1);
          cur = c.endDay + 1;
        });
      };

      const parseMin = (t, allow24 = false) => {
        if (!t) return -1;
        if (allow24 && t === '24:00') return 1440;
        const [h, m] = String(t).split(':').map(Number);
        if (!Number.isInteger(h) || !Number.isInteger(m) || h < 0 || h > 23 || m < 0 || m > 59) return -1;
        return h * 60 + m;
      };

      const shiftSchedulePreview = computed(() => {
        if (rotationModal.form.mode !== 'shift') return null;
        const active = rotationModal.form.memberConfigs.filter((c) => !c.disabled);
        if (!active.length) return { error: '请至少保留一名启用成员', gaps: [] };
        if (rotationModal.form.shiftScheduleType === 'month') {
          const owner = Array(32).fill(0);
          for (const c of active) {
            const sd = Number(c.startDay) || 0, ed = Number(c.endDay) || 0;
            if (sd < 1 || sd > 31 || ed < 1 || ed > 31 || sd > ed) {
              return { error: '每月值班日期需在 1–31 日之间且起始日不大于结束日', gaps: [] };
            }
            for (let d = sd; d <= ed; d++) {
              if (owner[d]) return { error: `第 ${d} 日存在值班重叠，请调整日期区间`, gaps: [] };
              owner[d] = c.accountId;
            }
          }
          const gaps = [];
          let gs = 0;
          for (let d = 1; d <= 31; d++) {
            if (!owner[d] && !gs) gs = d;
            if ((owner[d] || d === 31) && gs) {
              const ge = owner[d] ? d - 1 : 31;
              gaps.push(gs === ge ? `${gs}日` : `${gs}–${ge}日`);
              gs = 0;
            }
          }
          return { error: '', gaps, unit: '日' };
        }
        if (rotationModal.form.shiftScheduleType === 'timetable') {
          const owner = Array(1440).fill(0);
          for (const c of active) {
            const sm = parseMin(c.startTime, false);
            const em = parseMin(c.endTime, true);
            if (sm < 0 || em < 0 || (sm === em && !(sm === 0 && em === 1440))) {
              return { error: '请为每位成员填写有效排班时间（如 00:00 至 12:00，结束支持 24:00）', gaps: [] };
            }
            const fill = (a, b) => {
              for (let k = a; k < b; k++) {
                if (owner[k]) return `时段 ${String(Math.floor(k / 60)).padStart(2, '0')}:${String(k % 60).padStart(2, '0')} 存在成员重叠`;
                owner[k] = c.accountId;
              }
              return '';
            };
            const err = sm < em ? fill(sm, em) : (fill(sm, 1440) || fill(0, em));
            if (err) return { error: err, gaps: [] };
          }
          const fmt = (m) => `${String(Math.floor(m / 60)).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`;
          const gaps = [];
          let gs = -1;
          for (let m = 0; m < 1440; m++) {
            if (!owner[m] && gs < 0) gs = m;
            if ((owner[m] || m === 1439) && gs >= 0) {
              const ge = owner[m] ? m : 1440;
              gaps.push(`${fmt(gs)}–${ge === 1440 ? '24:00' : fmt(ge)}`);
              gs = -1;
            }
          }
          return { error: '', gaps, unit: '时段' };
        }
        return null;
      });

      const rotationTimelineSegments = (rg) => {
        if (rg.mode !== 'shift' || !Array.isArray(rg.members) || !rg.members.length) return [];
        const cycle = rg.cycle || rg.plan?.cycle || 'day';
        if (cycle === 'month') {
          const owner = Array(32).fill(0);
          for (const m of rg.members) {
            if (m.disabled || !m.startDay || !m.endDay) continue;
            for (let d = m.startDay; d <= Math.min(31, m.endDay); d++) owner[d] = m.accountId;
          }
          const segs = [];
          let cur = owner[1], len = 1;
          for (let d = 2; d <= 31; d++) {
            if (owner[d] === cur) len++;
            else { segs.push({ owner: cur, pct: (len / 31) * 100 }); cur = owner[d]; len = 1; }
          }
          segs.push({ owner: cur, pct: (len / 31) * 100 });
          return segs;
        }
        const hasClock = rg.members.some((m) => !m.disabled && (m.startTime || m.endTime));
        if (!hasClock) return [];
        const owner = Array(1440).fill(0);
        for (const m of rg.members) {
          if (m.disabled) continue;
          const sm = parseMin(m.startTime, false), em = parseMin(m.endTime, true);
          if (sm < 0 || em < 0) continue;
          if (sm < em) { for (let k = sm; k < em; k++) owner[k] = m.accountId; }
          else { for (let k = sm; k < 1440; k++) owner[k] = m.accountId; for (let k = 0; k < em; k++) owner[k] = m.accountId; }
        }
        const segs = [];
        let cur = owner[0], len = 1;
        for (let k = 1; k < 1440; k++) {
          if (owner[k] === cur) len++;
          else { segs.push({ owner: cur, pct: (len / 1440) * 100 }); cur = owner[k]; len = 1; }
        }
        segs.push({ owner: cur, pct: (len / 1440) * 100 });
        return segs;
      };

      const openRotationModal = (rg = null, presetMode = '') => {
        if (rg) {
          const cycle = rg.cycle || rg.plan?.cycle || 'day';
          const hasClock = (rg.members || []).some((m) => m.startTime || m.endTime);
          const schedType = cycle === 'month' ? 'month' : (hasClock ? 'timetable' : 'hours');
          const ws = rg.windowStart || rg.plan?.windowStart || '';
          const we = rg.windowEnd || rg.plan?.windowEnd || '';
          const hc = rg.plan?.healthCheck || {};
          const durUnpacked = unpackDurationHours(rg.plan?.triggerDurationHours);
          const tTraffic = Number(rg.plan?.triggerTrafficGb) || 0;
          const tBudget = Number(rg.plan?.triggerBudgetLimit) || 0;
          const defaultBudget = rotationGroupCurrency(rg) === 'CNY' ? 5 : 0.42;
          Object.assign(rotationModal.form, {
            id: rg.id, name: rg.name, note: rg.plan?.note || '', mode: rg.mode || 'shift', enabled: !!rg.enabled,
            shiftHours: rg.shiftHours || 6, balanceDiffGb: rg.balanceDiffGb || 10,
            shiftScheduleType: schedType,
            windowAllDay: !ws && !we,
            windowStart: ws || '08:00',
            windowEnd: we || '24:00',
            runWindowEnabled: !!(rg.runWindowEnabled || rg.plan?.runWindowEnabled),
            runWindowStart: rg.runWindowStart || rg.plan?.runWindowStart || '10:00',
            runWindowEnd: rg.runWindowEnd || rg.plan?.runWindowEnd || '02:30',
            evalIntervalHours: rg.evalIntervalHours ?? rg.plan?.evalIntervalHours ?? 0,
            failoverEnabled: rg.plan?.failoverEnabled !== false,
            budgetLimit: Number(rg.plan?.budgetLimit) || defaultBudget,
            budgetCurrency: rg.plan?.budgetCurrency || '',
            budgetStrategy: rg.plan?.budgetStrategy || 'relay',
            budgetDiff: Number(rg.plan?.budgetDiff) || 0.05,
            budgetIncludeUnposted: rg.plan?.budgetIncludeUnposted !== false,
            budgetBasis: rg.plan?.budgetBasis || 'pretax',
            budgetExhaustedAction: rg.plan?.budgetExhaustedAction || 'stop_all',
            budgetRefreshMinutes: Number(rg.plan?.budgetRefreshMinutes) || 15,
            triggerLogic: rg.plan?.triggerLogic === 'and' ? 'and' : 'or',
            triggerTrafficEnabled: tTraffic > 0,
            triggerTrafficGb: tTraffic > 0 ? tTraffic : 180,
            triggerDurationEnabled: durUnpacked.enabled,
            triggerDurationValue: durUnpacked.value,
            triggerDurationUnit: durUnpacked.unit,
            triggerBudgetEnabled: tBudget > 0,
            triggerBudgetLimit: tBudget > 0 ? tBudget : defaultBudget,
            compositeExhaustedAction: rg.plan?.compositeExhaustedAction || 'stop_all',
            hcEnabled: !!hc.enabled,
            hcProtocol: hc.protocol || 'tcp',
            hcPort: Number(hc.port) || 443,
            hcPath: hc.path || '/',
            hcIntervalSec: Number(hc.intervalSec) || 60,
            hcTimeoutSec: Number(hc.timeoutSec) || 5,
            hcFailThreshold: Number(hc.failThreshold) || 3,
            hcAction: hc.action || 'alert_only',
            fallbackIp: rg.fallbackIp || '', domainRecord: rg.domainRecord || '', dnsMode: rg.dnsMode || 'single_active',
            dnsProxied: !!rg.dnsProxied,
            memberIds: (rg.members || []).map((m) => m.accountId),
            memberConfigs: (rg.members || []).map((m, idx) => ({
              accountId: m.accountId,
              slotName: m.slotName || `班次 ${idx + 1}`,
              startTime: m.startTime || '',
              endTime: m.endTime || '',
              startDay: m.startDay || 1,
              endDay: m.endDay || 31,
              offAction: m.offAction || ((rg.mode === 'budget' || rg.mode === 'composite') ? 'stop' : 'keep'),
              disabled: !!m.disabled
            }))
          });
        } else {
          const accs = config.value.Accounts || [];
          const defaultBudget = (accs.length > 0 && accs.every((a) => a.siteType === 'china' || a.siteType === 'domestic')) ? 5 : 0.42;
          Object.assign(rotationModal.form, {
            id: 0, name: '', note: '', mode: presetMode || 'shift', enabled: true, shiftHours: 12, balanceDiffGb: 5,
            shiftScheduleType: 'timetable',
            windowAllDay: true, windowStart: '08:00', windowEnd: '24:00',
            runWindowEnabled: false, runWindowStart: '10:00', runWindowEnd: '02:30',
            evalIntervalHours: 1, failoverEnabled: true,
            budgetLimit: defaultBudget, budgetCurrency: '', budgetStrategy: 'relay', budgetDiff: 0.05,
            budgetIncludeUnposted: true, budgetBasis: 'pretax', budgetExhaustedAction: 'stop_all', budgetRefreshMinutes: 15,
            triggerLogic: 'or',
            triggerTrafficEnabled: true, triggerTrafficGb: 180,
            triggerDurationEnabled: true, triggerDurationValue: 3, triggerDurationUnit: 'day',
            triggerBudgetEnabled: false, triggerBudgetLimit: defaultBudget,
            compositeExhaustedAction: 'stop_all',
            hcEnabled: false, hcProtocol: 'tcp', hcPort: 443, hcPath: '/', hcIntervalSec: 60, hcTimeoutSec: 5, hcFailThreshold: 3, hcAction: 'alert_only',
            plan:{port:0,warm:0,grace:30,cooldown:60,simulate:false,hours:[]},
            fallbackIp:'', domainRecord: '', dnsMode: 'single_active', dnsProxied: false,
            memberIds: [], memberConfigs: []
          });
        }
        if (rg) {
          rotationModal.form.plan = { port: 0, warm: 0, grace: 0, cooldown: 0, simulate: false, ...rg.plan, hours: rg.plan?.hours?.slice() || [] };
        }
        rotationModal.open = true;
      };
      const toggleRotationMember = (accId) => {
        const idx = rotationModal.form.memberIds.indexOf(accId);
        if(idx>=0)rotationModal.form.plan.hours=rotationModal.form.plan.hours.map(v=>v===accId?0:v);
        if (idx >= 0) rotationModal.form.memberIds.splice(idx, 1);
        else rotationModal.form.memberIds.push(accId);
        syncRotationMemberConfigs();
        if (rotationModal.form.mode === 'shift' && !rotationModal.form.id) {
          if (rotationModal.form.shiftScheduleType === 'timetable') equalSplitShiftHours();
          if (rotationModal.form.shiftScheduleType === 'month') equalSplitShiftDays();
        }
      };
      const moveRotationMember = (idx, delta) => {
        const next = idx + delta;
        if (next < 0 || next >= rotationModal.form.memberIds.length) return;
        const arr = rotationModal.form.memberIds;
        [arr[idx], arr[next]] = [arr[next], arr[idx]];
        const cfgs = rotationModal.form.memberConfigs;
        if (cfgs[idx] && cfgs[next]) [cfgs[idx], cfgs[next]] = [cfgs[next], cfgs[idx]];
      };
      const onRotMemberDrop = (toIdx) => {
        const fromIdx = draggingRotMemberIdx.value;
        draggingRotMemberIdx.value = -1;
        if (fromIdx < 0 || fromIdx === toIdx) return;
        const ids = rotationModal.form.memberIds;
        const [movedId] = ids.splice(fromIdx, 1);
        ids.splice(toIdx, 0, movedId);
        syncRotationMemberConfigs();
      };
      const saveRotationGroup = async () => {
        if (!rotationModal.form.name.trim()) { notifyToast('请填写编排组名称', 'warning'); return; }
        if (!rotationModal.form.memberIds.length) { notifyToast('请至少选择一个成员实例', 'warning'); return; }
        syncRotationMemberConfigs();
        if (rotationModal.form.mode === 'shift' && shiftSchedulePreview.value?.error) {
          notifyToast(shiftSchedulePreview.value.error, 'warning');
          return;
        }
        const isComposite = rotationModal.form.mode === 'composite';
        const compTrafficGb = isComposite && rotationModal.form.triggerTrafficEnabled ? Math.max(0, Number(rotationModal.form.triggerTrafficGb) || 0) : 0;
        const compDurationHrs = isComposite && rotationModal.form.triggerDurationEnabled ? durationToHours(rotationModal.form.triggerDurationValue, rotationModal.form.triggerDurationUnit) : 0;
        const compBudgetLim = isComposite && rotationModal.form.triggerBudgetEnabled ? Math.max(0, Number(rotationModal.form.triggerBudgetLimit) || 0) : 0;
        if (isComposite && rotationModal.form.triggerDurationEnabled && !(compDurationHrs >= 1 / 60 && compDurationHrs <= 744)) {
          notifyToast('连续值班时长需在 1 分钟至 31 天（744 小时）之间', 'warning');
          return;
        }
        if (isComposite && compTrafficGb <= 0 && compDurationHrs <= 0 && compBudgetLim <= 0) {
          notifyToast('复合条件轮换需至少启用 1 项有效触发条件（流量红线 / 连续值班时长 / 月费红线）', 'warning');
          return;
        }
        if (rotationModal.form.mode === 'shift' && rotationModal.form.shiftScheduleType === 'hours' && rotationModal.form.runWindowEnabled) {
          const rws = (rotationModal.form.runWindowStart || '').trim();
          const rwe = (rotationModal.form.runWindowEnd || '').trim();
          if (!/^\d{1,2}:\d{2}$/.test(rws) || !/^\d{1,2}:\d{2}$/.test(rwe)) {
            notifyToast('运行窗口时间格式应为 HH:MM', 'warning');
            return;
          }
          if (rws === rwe) {
            notifyToast('运行窗口开始与结束不能相同；如需全天运行请关闭运行窗口', 'warning');
            return;
          }
        }
        rotationModal.busy = true;
        try {
          const isMonth = rotationModal.form.mode === 'shift' && rotationModal.form.shiftScheduleType === 'month';
          const isTimetable = rotationModal.form.mode === 'shift' && rotationModal.form.shiftScheduleType === 'timetable';
          const isBudgetLike = rotationModal.form.mode === 'budget' || (isComposite && compBudgetLim > 0);
          const planPayload = {
            ...rotationModal.form.plan,
            note: (rotationModal.form.note || '').trim(),
            cycle: isMonth ? 'month' : 'day',
            windowStart: isMonth && !rotationModal.form.windowAllDay ? rotationModal.form.windowStart : '',
            windowEnd: isMonth && !rotationModal.form.windowAllDay ? rotationModal.form.windowEnd : '',
            runWindowEnabled: rotationModal.form.mode === 'shift' && rotationModal.form.shiftScheduleType === 'hours' && !!rotationModal.form.runWindowEnabled,
            runWindowStart: (rotationModal.form.runWindowStart || '').trim(),
            runWindowEnd: (rotationModal.form.runWindowEnd || '').trim(),
            evalIntervalHours: (rotationModal.form.mode === 'balance' || (rotationModal.form.mode === 'budget' && rotationModal.form.budgetStrategy === 'equalize')) ? (Number(rotationModal.form.evalIntervalHours) || 0) : 0,
            failoverEnabled: rotationModal.form.failoverEnabled !== false,
            budgetLimit: rotationModal.form.mode === 'budget' ? (Number(rotationModal.form.budgetLimit) || 0) : 0,
            budgetCurrency: isBudgetLike ? (rotationModal.form.budgetCurrency || '') : '',
            budgetStrategy: rotationModal.form.mode === 'budget' ? (rotationModal.form.budgetStrategy || 'relay') : '',
            budgetDiff: rotationModal.form.mode === 'budget' ? (Number(rotationModal.form.budgetDiff) || 0.05) : 0,
            budgetIncludeUnposted: isBudgetLike ? !!rotationModal.form.budgetIncludeUnposted : undefined,
            budgetBasis: isBudgetLike ? (rotationModal.form.budgetBasis || 'pretax') : '',
            budgetExhaustedAction: rotationModal.form.mode === 'budget' ? (rotationModal.form.budgetExhaustedAction || 'stop_all') : '',
            budgetRefreshMinutes: isBudgetLike ? (Number(rotationModal.form.budgetRefreshMinutes) || 15) : 0,
            triggerLogic: isComposite ? (rotationModal.form.triggerLogic === 'and' ? 'and' : 'or') : '',
            triggerTrafficGb: isComposite ? compTrafficGb : 0,
            triggerDurationHours: isComposite ? compDurationHrs : 0,
            triggerBudgetLimit: isComposite ? compBudgetLim : 0,
            compositeExhaustedAction: isComposite ? (rotationModal.form.compositeExhaustedAction || 'stop_all') : '',
            healthCheck: rotationModal.form.hcEnabled ? {
              enabled: true,
              protocol: rotationModal.form.hcProtocol || 'tcp',
              port: Number(rotationModal.form.hcPort) || 443,
              path: rotationModal.form.hcPath || '/',
              intervalSec: Number(rotationModal.form.hcIntervalSec) || 60,
              timeoutSec: Number(rotationModal.form.hcTimeoutSec) || 5,
              failThreshold: Number(rotationModal.form.hcFailThreshold) || 3,
              action: rotationModal.form.hcAction || 'alert_only'
            } : { enabled: false }
          };
          const membersPayload = rotationModal.form.memberConfigs.map((cfg, idx) => ({
            accountId: cfg.accountId,
            priority: idx + 1,
            slotName: cfg.slotName || '',
            startTime: isTimetable ? (cfg.startTime || '') : '',
            endTime: isTimetable ? (cfg.endTime || '') : '',
            startDay: isMonth ? (Number(cfg.startDay) || 0) : 0,
            endDay: isMonth ? (Number(cfg.endDay) || 0) : 0,
            offAction: (rotationModal.form.mode === 'balance' || rotationModal.form.mode === 'budget' || isComposite) ? (cfg.offAction || ((rotationModal.form.mode === 'budget' || isComposite) ? 'stop' : 'keep')) : 'stop',
            disabled: !!cfg.disabled
          }));
          const payload = {
            plan: planPayload,
            id: rotationModal.form.id,
            name: rotationModal.form.name.trim(),
            mode: rotationModal.form.mode,
            cycle: planPayload.cycle,
            windowStart: planPayload.windowStart,
            windowEnd: planPayload.windowEnd,
            runWindowEnabled: planPayload.runWindowEnabled,
            runWindowStart: planPayload.runWindowStart,
            runWindowEnd: planPayload.runWindowEnd,
            evalIntervalHours: planPayload.evalIntervalHours,
            enabled: rotationModal.form.enabled,
            shiftHours: Number(rotationModal.form.shiftHours) || 6,
            balanceDiffGb: Number(rotationModal.form.balanceDiffGb) || 5,
            fallbackIp: rotationModal.form.fallbackIp.trim(),
            domainRecord: rotationModal.form.domainRecord.trim(),
            dnsMode: rotationModal.form.dnsMode,
            dnsProxied: rotationModal.form.dnsProxied,
            members: membersPayload
          };
          await API.postJSON('save_rotation_group', payload);
          notifyToast('编排组已保存', 'success');
          rotationModal.open = false;
          await Promise.all([fetchRotationGroups(), fetchStatusData(), fetchKeepalives().catch(() => {}), fetchDNSRecords().catch(() => {})]);
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          rotationModal.busy = false;
        }
      };
      const switchRotationNow = async (rg, forceAction = '') => {
        busyIds['rot-' + rg.id] = true;
        try {
          let action = forceAction || 'switch_rotation_group';
          if (!forceAction) {
            if (rg.mode === 'balance') action = 'balance_rotation_group';
            else if (rg.mode === 'budget' || rg.mode === 'composite') action = 'budget_rotation_group';
          }
          const res = await API.postJSON(action, { id: rg.id });
          notifyToast(res.message || '执行完成', 'success');
          await Promise.all([fetchRotationGroups(), fetchStatusData(), fetchDNSRecords().catch(() => {})]);
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          busyIds['rot-' + rg.id] = false;
        }
      };
      const probeRotationHealthNow = async (rg) => {
        busyIds['hc-' + rg.id] = true;
        try {
          const res = await API.postJSON('probe_rotation_health', { id: rg.id });
          const st = res.data;
          if (st?.state === 'ok') notifyToast(`探活正常 · 延迟 ${st.latencyMs} ms`, 'success');
          else notifyToast(st?.lastError || '探活异常', 'warning');
          await fetchRotationGroups();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          busyIds['hc-' + rg.id] = false;
        }
      };
      const refreshingBilling = ref(false);
      const refreshAllBilling = async (groupKey = '') => {
        refreshingBilling.value = true;
        try {
          const res = await API.postJSON('refresh_billing', { groupKey });
          notifyToast(res.message || '实时账单已刷新', 'success');
          await Promise.all([fetchConfig(true), fetchRotationGroups().catch(() => {})]);
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          refreshingBilling.value = false;
        }
      };

      // --- 4-Step Smart Rotation Wizard (Zero-touch on existing groups) ---
      const WIZARD_SCENARIOS = [
        {
          id: 'intl_budget_05',
          badge: '国际站推荐',
          title: '国际站小额月费控费接力（0.5 USD 参考线）',
          desc: '默认按 0.42 USD 单号红线接力（预留 1–3h BSS 出账延迟缓冲），下班自动 StopCharging 省钱停机，支持含估算在途费用，月底前无缝切号与 DDNS，锁定单号开销。'
        },
        {
          id: 'custom_budget',
          badge: '灵活控费',
          title: '多号自定义月预算控费 / 费用均摊',
          desc: '适合中国站 (CNY) 或高配国际站多号池，自由设定单号月消费红线或均摊差值，支持接力跑满或按整点把多号账单拉平。'
        },
        {
          id: 'cdt_balance',
          badge: '流量池最大化',
          title: 'CDT 账号剩余流量均衡接力（榨干每号 200G）',
          desc: '按各阿里云账号真实剩余流量额度排序，领先超过设定阈值自动切换值班节点与共享域名，避免单号超额断网、备号浪费免费额度。'
        },
        {
          id: 'shift_ha',
          badge: '定时排班',
          title: '多机定时联合换班 / 故障主备高可用',
          desc: '支持一键平摊 24 小时时刻表或每月 1–31 日排班，或按优先级自动主备转移，异常超时自动顺延接替。'
        },
        {
          id: 'composite_or_and',
          badge: '或 OR / 并 AND',
          title: '复合条件轮换（或/并 · 流量 N GB 或 N 天）',
          desc: '自由组合「本月流量红线 + 连续值班天数 + 单号月费红线」，支持满足任一即切（OR）或全部满足才切（AND），自动省钱停机并同步共享域名。'
        }
      ];
      const WIZARD_DEFAULT_NAMES = new Set(['', '国际站小额控费接力池', '多号预算控费池', 'CDT 流量均衡池', '多机定时换班池', '主备高可用池', '复合条件轮换池']);
      const wizardModal = reactive({
        open: false, step: 1, busy: false, testingBss: false, preflighting: false,
        scenario: 'intl_budget_05',
        membersTouched: false,
        preflight: null,
        form: {
          name: '', note: '', mode: 'budget',
          budgetLimit: 0.42, budgetCurrency: 'USD', budgetStrategy: 'relay', budgetDiff: 0.05,
          budgetIncludeUnposted: true, budgetBasis: 'pretax', budgetExhaustedAction: 'stop_all', budgetRefreshMinutes: 15,
          triggerLogic: 'or',
          triggerTrafficEnabled: true, triggerTrafficGb: 180,
          triggerDurationEnabled: true, triggerDurationValue: 3, triggerDurationUnit: 'day',
          triggerBudgetEnabled: true, triggerBudgetLimit: 0.42,
          compositeExhaustedAction: 'stop_all',
          balanceDiffGb: 10, evalIntervalHours: 1,
          shiftScheduleType: 'timetable', shiftHours: 12,
          domainRecord: '', dnsMode: 'single_active', dnsProxied: false, fallbackIp: '',
          grace: 30, port: 0,
          enableHealthCheck: false, hcProtocol: 'tcp', hcPort: 443, hcPath: '/', hcIntervalSec: 60, hcFailThreshold: 3, hcAction: 'failover',
          enableBilling: true, applyStopCharging: true,
          memberIds: []
        }
      });
      const wizardSelectableInstances = computed(() =>
        instances.value.filter((i) => i.cloudPresence !== 'missing' && i.status !== 'Releasing')
      );
      const applyWizardAutoMembers = (scenarioId) => {
        const freeInsts = wizardSelectableInstances.value.filter(
          (i) => !(i.owner?.groupId > 0 && i.owner?.groupEnabled) && i.owner?.kind !== 'keepalive'
        );
        if (scenarioId === 'intl_budget_05') {
          const intlFree = freeInsts.filter((i) => {
            const acc = config.value.Accounts.find((a) => a.groupKey === i.groupKey);
            return !acc || acc.siteType === 'international' || !acc.siteType;
          });
          wizardModal.form.memberIds = intlFree.length >= 2 ? intlFree.slice(0, 4).map((i) => i.id) : [];
        } else {
          wizardModal.form.memberIds = [];
        }
      };
      let hydratingWizard = false;
      let wizardPreflightSeq = 0;
      watch(() => wizardModal.open, (v) => {
        if (!v) {
          wizardPreflightSeq++;
          wizardModal.preflighting = false;
          wizardModal.testingBss = false;
        }
      });
      const selectWizardScenario = (id) => {
        hydratingWizard = true;
        try {
        wizardPreflightSeq++;
        wizardModal.scenario = id;
        wizardModal.preflight = null;
        wizardModal.preflighting = false;
        wizardModal.testingBss = false;
        const f = wizardModal.form;
        const replaceName = WIZARD_DEFAULT_NAMES.has((f.name || '').trim());
        if (id === 'intl_budget_05') {
          Object.assign(f, {
            name: replaceName ? '国际站小额控费接力池' : f.name,
            mode: 'budget', budgetLimit: 0.42, budgetCurrency: 'USD', budgetStrategy: 'relay',
            budgetDiff: 0.05, budgetIncludeUnposted: true, budgetBasis: 'pretax',
            budgetExhaustedAction: 'stop_all', budgetRefreshMinutes: 15,
            enableBilling: true, applyStopCharging: true, grace: 30
          });
        } else if (id === 'custom_budget') {
          Object.assign(f, {
            name: replaceName ? '多号预算控费池' : f.name,
            mode: 'budget', budgetLimit: 5, budgetCurrency: '', budgetStrategy: 'relay',
            budgetDiff: 0.5, budgetIncludeUnposted: true, budgetBasis: 'pretax',
            budgetExhaustedAction: 'stop_all', budgetRefreshMinutes: 15,
            enableBilling: true, applyStopCharging: true, grace: 30
          });
        } else if (id === 'cdt_balance') {
          Object.assign(f, {
            name: replaceName ? 'CDT 流量均衡池' : f.name,
            mode: 'balance', balanceDiffGb: 10, evalIntervalHours: 1,
            enableBilling: false, applyStopCharging: true, grace: 30
          });
        } else if (id === 'composite_or_and') {
          const accs = config.value.Accounts || [];
          const allChina = accs.length > 0 && accs.every((a) => a.siteType === 'china' || a.siteType === 'domestic');
          Object.assign(f, {
            name: replaceName ? '复合条件轮换池' : f.name,
            mode: 'composite', triggerLogic: 'or',
            triggerTrafficEnabled: true, triggerTrafficGb: 180,
            triggerDurationEnabled: true, triggerDurationValue: 3, triggerDurationUnit: 'day',
            triggerBudgetEnabled: true, triggerBudgetLimit: allChina ? 5 : 0.42,
            budgetCurrency: '', budgetIncludeUnposted: true, budgetBasis: 'pretax', budgetRefreshMinutes: 15,
            compositeExhaustedAction: 'stop_all',
            enableBilling: true, applyStopCharging: true, grace: 30
          });
        } else {
          Object.assign(f, {
            name: replaceName ? '多机定时换班池' : f.name,
            mode: 'shift', shiftScheduleType: 'timetable', shiftHours: 12,
            enableBilling: false, applyStopCharging: true, grace: 30
          });
        }
        if (!wizardModal.membersTouched) applyWizardAutoMembers(id);
        } finally {
          hydratingWizard = false;
        }
      };
      const openRotationWizard = (scenarioId = 'intl_budget_05') => {
        const accs = config.value.Accounts || [];
        const allChina = accs.length > 0 && accs.every((a) => a.siteType === 'china' || a.siteType === 'domestic');
        const rawScenario = scenarioId || 'intl_budget_05';
        const effectiveScenario = (rawScenario === 'intl_budget_05' && allChina) ? 'custom_budget' : rawScenario;
        wizardPreflightSeq++;
        wizardModal.step = 1;
        wizardModal.preflight = null;
        wizardModal.preflighting = false;
        wizardModal.testingBss = false;
        wizardModal.membersTouched = false;
        wizardModal.form.name = '';
        wizardModal.form.note = '';
        wizardModal.form.memberIds = [];
        wizardModal.form.domainRecord = '';
        wizardModal.form.dnsMode = 'single_active';
        wizardModal.form.dnsProxied = false;
        wizardModal.form.fallbackIp = '';
        wizardModal.form.enableHealthCheck = false;
        wizardModal.form.hcProtocol = 'tcp';
        wizardModal.form.hcPort = 443;
        wizardModal.form.hcPath = '/';
        wizardModal.form.hcIntervalSec = 60;
        wizardModal.form.hcFailThreshold = 3;
        wizardModal.form.hcAction = 'failover';
        selectWizardScenario(effectiveScenario);
        wizardModal.open = true;
      };
      const runWizardPreflight = async (checkBss = false) => {
        const seq = ++wizardPreflightSeq;
        if (!wizardModal.form.memberIds.length) {
          wizardModal.preflight = null;
          wizardModal.preflighting = false;
          wizardModal.testingBss = false;
          return;
        }
        if (checkBss) wizardModal.testingBss = true;
        else wizardModal.preflighting = true;
        try {
          const f = wizardModal.form;
          const payload = {
            memberIds: [...f.memberIds],
            checkBss,
            mode: f.mode
          };
          if (f.mode === 'composite') {
            payload.triggerLogic = f.triggerLogic === 'and' ? 'and' : 'or';
            payload.triggerTrafficGb = f.triggerTrafficEnabled ? Number(f.triggerTrafficGb) || 0 : 0;
            payload.triggerDurationHours = f.triggerDurationEnabled ? durationToHours(f.triggerDurationValue, f.triggerDurationUnit) : 0;
            payload.triggerBudgetLimit = f.triggerBudgetEnabled ? Number(f.triggerBudgetLimit) || 0 : 0;
            payload.compositeExhaustedAction = f.compositeExhaustedAction || 'stop_all';
          }
          const res = await API.postJSON('rotation_wizard_preflight', payload);
          if (seq !== wizardPreflightSeq || !wizardModal.open) return;
          wizardModal.preflight = res.data;
          if (checkBss) {
            const okCnt = (res.data?.bssChecks || []).filter((c) => c.ok).length;
            const totalCnt = (res.data?.bssChecks || []).length;
            notifyToast(`月度概览权限检测完成：${okCnt}/${totalCnt} 个账号通过`, okCnt === totalCnt ? 'success' : 'warning');
          }
        } catch (err) {
          if (seq === wizardPreflightSeq && wizardModal.open) {
            notifyToast(err.message || '预检请求失败，请重试', 'error');
          }
        } finally {
          if (seq === wizardPreflightSeq) {
            wizardModal.testingBss = false;
            wizardModal.preflighting = false;
          }
        }
      };
      const toggleWizardMember = (accId) => {
        wizardModal.membersTouched = true;
        const idx = wizardModal.form.memberIds.indexOf(accId);
        if (idx >= 0) wizardModal.form.memberIds.splice(idx, 1);
        else wizardModal.form.memberIds.push(accId);
        runWizardPreflight(false);
      };
      const resolvedWizardCurrency = computed(() => {
        const raw = (wizardModal.form.budgetCurrency || '').toUpperCase();
        if (raw === 'USD' || raw === 'CNY') return raw;
        const accs = config.value.Accounts || [];
        const accByKey = new Map(accs.map((a) => [a.groupKey, a]));
        for (const id of wizardModal.form.memberIds) {
          const inst = instances.value.find((i) => i.id === id);
          const g = inst && accByKey.get(inst.groupKey);
          if (g) return (g.siteType === 'china' || g.siteType === 'domestic') ? 'CNY' : 'USD';
        }
        if (accs.length > 0 && accs.every((a) => a.siteType === 'china' || a.siteType === 'domestic')) return 'CNY';
        return 'USD';
      });
      watch(resolvedWizardCurrency, (next, prev) => {
        if (!wizardModal.open || hydratingWizard || !prev || next === prev) return;
        if (next === 'CNY' && prev === 'USD') {
          if (Number(wizardModal.form.budgetLimit) === 0.42) wizardModal.form.budgetLimit = 5;
          if (Number(wizardModal.form.triggerBudgetLimit) === 0.42) wizardModal.form.triggerBudgetLimit = 5;
        } else if (next === 'USD' && prev === 'CNY') {
          if (Number(wizardModal.form.budgetLimit) === 5) wizardModal.form.budgetLimit = 0.42;
          if (Number(wizardModal.form.triggerBudgetLimit) === 5) wizardModal.form.triggerBudgetLimit = 0.42;
        }
      }, { flush: 'sync' });
      const wizardCoverageEstimate = computed(() => {
        const picked = instances.value.filter((i) => wizardModal.form.memberIds.includes(i.id));
        const accByKey = new Map((config.value.Accounts || []).map((a) => [a.groupKey, a]));
        const billingIds = new Set();
        const perAccBurns = [];
        let totalTrafficRemain = 0;
        let currentMonthSpent = 0;
        const poolSeen = new Set();
        const dayOfMonth = Math.max(1, new Date(Date.now() + 8 * 3600 * 1000).getUTCDate());
        const curr = resolvedWizardCurrency.value;
        const usdRate = effectiveUsdRate.value;
        for (const inst of picked) {
          const g = accByKey.get(inst.groupKey);
          const site = g?.siteType || inst.siteType || '';
          const bid = g?.ownerKey ? `owner:${g.ownerKey}|${site}` : `${g?.AccessKeyId || inst.groupKey}|${site}`;
          if (!billingIds.has(bid)) {
            billingIds.add(bid);
            const rawVal = g?.billing?.monthly_cost;
            if (isFiniteMoney(rawVal)) {
              const raw = Number(rawVal);
              const billCurr = String(g.billing.cost_currency || g.billing.currency || siteDefaultCurrency(site)).trim().toUpperCase();
              let conv = null;
              if (billCurr === curr) conv = raw;
              else if (billCurr === 'USD' && curr === 'CNY') conv = raw * usdRate;
              else if (billCurr === 'CNY' && curr === 'USD') conv = raw / usdRate;
              if (conv != null && Number.isFinite(conv)) {
                currentMonthSpent += conv;
                const d = conv / dayOfMonth;
                if (d > 0.001) perAccBurns.push(d);
              }
            }
          }
          const p = rowPool(inst);
          if (p && !poolSeen.has(p.groupKey)) {
            poolSeen.add(p.groupKey);
            if (p.available) totalTrafficRemain += Number(p.remaining) || 0;
          }
        }
        const uniqueAccs = billingIds.size;
        const limit = Number(wizardModal.form.budgetLimit) || 0;
        const totalCap = uniqueAccs * limit;
        let refDaily = curr === 'CNY' ? 0.50 : 0.045;
        if (perAccBurns.length) {
          perAccBurns.sort((a, b) => a - b);
          const mid = Math.floor(perAccBurns.length / 2);
          refDaily = perAccBurns.length % 2 ? perAccBurns[mid] : (perAccBurns[mid - 1] + perAccBurns[mid]) / 2;
        }
        const estDays = refDaily > 0 ? Math.floor(totalCap / refDaily) : 0;
        return {
          count: picked.length,
          uniqueAccs,
          totalCap,
          curr,
          estDays,
          coversFullMonth: estDays >= 30,
          totalTrafficRemain,
          currentMonthSpent
        };
      });
      const wizardNextStep = async () => {
        if (wizardModal.step === 1) {
          wizardModal.step = 2;
          if (wizardModal.form.memberIds.length) await runWizardPreflight(false);
          return;
        }
        if (wizardModal.step === 2) {
          if (!wizardModal.form.memberIds.length) { notifyToast('请至少勾选一台服务器', 'warning'); return; }
          if (wizardModal.preflighting) return;
          if (!wizardModal.preflight) await runWizardPreflight(false);
          if (wizardModal.preflight?.occupiedCount > 0) {
            notifyToast('所选实例中包含已在启用的旧编排组成员，请先取消勾选', 'warning');
            return;
          }
          wizardModal.step = 3;
          return;
        }
        if (wizardModal.step === 3) {
          const f = wizardModal.form;
          if (!f.name.trim()) { notifyToast('请填写新编排组名称', 'warning'); return; }
          if (f.mode === 'budget' && !(Number(f.budgetLimit) > 0)) {
            notifyToast('单号月费切换红线必须大于 0', 'warning');
            return;
          }
          if (f.mode === 'composite') {
            const tTraffic = f.triggerTrafficEnabled ? Math.max(0, Number(f.triggerTrafficGb) || 0) : 0;
            const tDurHrs = f.triggerDurationEnabled ? durationToHours(f.triggerDurationValue, f.triggerDurationUnit) : 0;
            const tBudget = f.triggerBudgetEnabled ? Math.max(0, Number(f.triggerBudgetLimit) || 0) : 0;
            if (f.triggerDurationEnabled && !(tDurHrs >= 1 / 60 && tDurHrs <= 744)) {
              notifyToast('连续值班时长需在 1 分钟至 31 天（744 小时）之间', 'warning');
              return;
            }
            if (tTraffic <= 0 && tDurHrs <= 0 && tBudget <= 0) {
              notifyToast('复合条件轮换需至少启用 1 项有效触发条件（流量 / 时长 / 月费）', 'warning');
              return;
            }
          }
          if (f.fallbackIp.trim() && !f.domainRecord.trim()) {
            notifyToast('设置备用 IPv4 时必须填写共享域名', 'warning');
            return;
          }
          if (f.enableHealthCheck) {
            const p = Number(f.hcPort);
            if (!Number.isInteger(p) || p < 1 || p > 65535) {
              notifyToast('业务探活端口需在 1–65535 之间', 'warning');
              return;
            }
          }
          wizardModal.step = 4;
        }
      };
      const copyBssRamPolicy = async () => {
        try {
          const res = await API.postJSON('generate_ram_policy', { modules: ['budget'] });
          if (!loggedIn.value || !wizardModal.open) return;
          if (!res.policyJson || res.modules?.length !== 1 || res.modules[0] !== 'budget') {
            throw new Error('未获取到月度概览策略，请刷新后重试');
          }
          await copyText(res.policyJson, '预算接力的月度概览只读策略已复制');
        } catch (err) {
          if (loggedIn.value) notifyToast(err.message, 'error');
        }
      };
      const submitRotationWizard = async (simulateOnly = false) => {
        const f = wizardModal.form;
        if (!f.name.trim()) { notifyToast('请填写编排组名称', 'warning'); return; }
        if (f.memberIds.length < 1) { notifyToast('请至少勾选一台服务器', 'warning'); return; }
        if (wizardModal.preflight?.occupiedCount > 0) {
          notifyToast('所选实例中包含已在启用的旧编排组成员，请先取消勾选，切勿影响既有编排组', 'warning');
          return;
        }
          const resolvedMode = (wizardModal.scenario === 'shift_ha' && f.shiftScheduleType === 'failover') ? 'failover' : f.mode;
          if (resolvedMode === 'budget' && !(Number(f.budgetLimit) > 0)) {
            notifyToast('单号月费切换红线必须大于 0', 'warning');
            return;
          }
          const wizCompTraffic = resolvedMode === 'composite' && f.triggerTrafficEnabled ? Math.max(0, Number(f.triggerTrafficGb) || 0) : 0;
          const wizCompDurHrs = resolvedMode === 'composite' && f.triggerDurationEnabled ? durationToHours(f.triggerDurationValue, f.triggerDurationUnit) : 0;
          const wizCompBudget = resolvedMode === 'composite' && f.triggerBudgetEnabled ? Math.max(0, Number(f.triggerBudgetLimit) || 0) : 0;
          if (resolvedMode === 'composite' && f.triggerDurationEnabled && !(wizCompDurHrs >= 1 / 60 && wizCompDurHrs <= 744)) {
            notifyToast('连续值班时长需在 1 分钟至 31 天（744 小时）之间', 'warning');
            return;
          }
          if (resolvedMode === 'composite' && wizCompTraffic <= 0 && wizCompDurHrs <= 0 && wizCompBudget <= 0) {
            notifyToast('复合条件轮换需至少启用 1 项有效触发条件（流量 / 时长 / 月费）', 'warning');
            return;
          }
          wizardModal.busy = true;
          try {
            const n = f.memberIds.length;
            const members = f.memberIds.map((accId, idx) => {
              const m = {
                accountId: accId,
                priority: idx + 1,
                slotName: `节点 ${idx + 1}`,
                offAction: (resolvedMode === 'budget' || resolvedMode === 'composite' || f.applyStopCharging) ? 'stop' : 'keep',
                disabled: false
              };
              if (resolvedMode === 'shift' && f.shiftScheduleType === 'timetable') {
                const startMin = Math.round((idx * 1440) / n);
                const endMin = Math.round(((idx + 1) * 1440) / n);
                const fmtM = (mm) => mm >= 1440 ? '24:00' : `${String(Math.floor(mm / 60)).padStart(2, '0')}:${String(mm % 60).padStart(2, '0')}`;
                m.startTime = fmtM(startMin);
                m.endTime = fmtM(endMin);
              } else if (resolvedMode === 'shift' && f.shiftScheduleType === 'month') {
                m.startDay = Math.floor((idx * 31) / n) + 1;
                m.endDay = idx === n - 1 ? 31 : Math.max(m.startDay, Math.floor(((idx + 1) * 31) / n));
              }
              return m;
            });
            const plan = {
              port: Number(f.port) || 0,
              grace: Number(f.grace) || 0,
              warm: 0,
              cooldown: 60,
              simulate: !!simulateOnly,
              note: (f.note || '').trim(),
              hours: [],
              cycle: (resolvedMode === 'shift' && f.shiftScheduleType === 'month') ? 'month' : 'day',
              evalIntervalHours: (resolvedMode === 'balance' || (resolvedMode === 'budget' && f.budgetStrategy === 'equalize')) ? (f.evalIntervalHours === 0 ? 0 : (Number(f.evalIntervalHours) || 1)) : 0,
              failoverEnabled: true
            };
            if (resolvedMode === 'budget') {
              plan.budgetLimit = Number(f.budgetLimit);
              plan.budgetCurrency = f.budgetCurrency || '';
              plan.budgetStrategy = f.budgetStrategy || 'relay';
              plan.budgetDiff = Number(f.budgetDiff) || 0.05;
              plan.budgetIncludeUnposted = !!f.budgetIncludeUnposted;
              plan.budgetBasis = f.budgetBasis || 'pretax';
              plan.budgetExhaustedAction = f.budgetExhaustedAction || 'stop_all';
              plan.budgetRefreshMinutes = Number(f.budgetRefreshMinutes) || 15;
            } else if (resolvedMode === 'composite') {
              plan.triggerLogic = f.triggerLogic === 'and' ? 'and' : 'or';
              plan.triggerTrafficGb = wizCompTraffic;
              plan.triggerDurationHours = wizCompDurHrs;
              plan.triggerBudgetLimit = wizCompBudget;
              plan.compositeExhaustedAction = f.compositeExhaustedAction || 'stop_all';
              if (wizCompBudget > 0) {
                plan.budgetCurrency = f.budgetCurrency || '';
                plan.budgetIncludeUnposted = !!f.budgetIncludeUnposted;
                plan.budgetBasis = f.budgetBasis || 'pretax';
                plan.budgetRefreshMinutes = Number(f.budgetRefreshMinutes) || 15;
              }
            }
            if (f.enableHealthCheck) {
              plan.healthCheck = {
                enabled: true,
                protocol: f.hcProtocol || 'tcp',
                port: Number(f.hcPort) || 443,
                path: f.hcPath || '/',
                intervalSec: Number(f.hcIntervalSec) || 60,
                timeoutSec: 5,
                failThreshold: Number(f.hcFailThreshold) || 3,
                action: f.hcAction || 'failover'
              };
            }
            const res = await API.postJSON('apply_rotation_wizard', {
              enableBilling: (resolvedMode === 'budget' || (resolvedMode === 'composite' && wizCompBudget > 0)) && !!f.enableBilling,
              applyStopCharging: !!f.applyStopCharging,
              group: {
                name: f.name.trim(),
                mode: resolvedMode,
                enabled: true,
                shiftHours: Number(f.shiftHours) || 12,
                balanceDiffGb: Number(f.balanceDiffGb) || 10,
                domainRecord: f.domainRecord.trim(),
                dnsMode: f.dnsMode || 'single_active',
                dnsProxied: !!f.dnsProxied,
                fallbackIp: f.fallbackIp.trim(),
                plan,
                members
              }
            });
            const extraNote = (res.notes || []).length ? (' · ' + res.notes.join('；')) : '';
            notifyToast((simulateOnly ? '已以模拟预演模式创建：' : '已创建并启用：') + f.name.trim() + extraNote, 'success', 4500);
            wizardModal.open = false;
            await Promise.all([fetchConfig(true), fetchRotationGroups(), fetchStatusData(), fetchKeepalives().catch(() => {}), fetchDNSRecords().catch(() => {})]);
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          wizardModal.busy = false;
        }
      };

      // --- F1: Cloud Orphan Resource Audit & Safe Cleanup ---
      const orphanAudit = reactive({ scanning: false, scannedAt: 0, items: [], wasteByCurrency: {}, warnings: [], error: '', cleaningKey: '' });
      const scanOrphanResources = async () => {
        if (!loggedIn.value) return;
        const seq = ++orphanSeq;
        orphanAudit.scanning = true;
        orphanAudit.error = '';
        try {
          const res = await API.postJSON('scan_orphan_resources', {});
          if (seq !== orphanSeq || !loggedIn.value) return;
          orphanAudit.items = res.items || [];
          orphanAudit.wasteByCurrency = res.wasteByCurrency || {};
          orphanAudit.warnings = res.warnings || [];
          orphanAudit.scannedAt = res.scannedAt || Math.floor(Date.now() / 1000);
          notifyToast(orphanAudit.items.length ? `扫描完成，检出 ${orphanAudit.items.length} 项潜在隐形扣费资源` : '体检通过，未发现闲置 EIP / 未挂载云盘或普通停机扣费项', orphanAudit.items.length ? 'warning' : 'success');
        } catch (err) {
          if (seq === orphanSeq && loggedIn.value) {
            orphanAudit.error = err.message;
            notifyToast(err.message, 'error');
          }
        } finally {
          if (seq === orphanSeq) orphanAudit.scanning = false;
        }
      };
      const cleanupOrphanItem = async (item) => {
        const res = await askConfirm({
          title: item.cleanupLabel || '确认清理资源',
          message: `目标：${item.name} (${item.resourceId})\n所属账号：${item.groupRemark} · ${item.regionId}\n说明：${item.detail}\n\n${item.kind === 'keep_charging_stopped' ? '将把该实例停机偏好设为 StopCharging 节省停机（不打断运行中的业务）。' : '释放/删除云端资源不可逆，请确认该资源不再被业务使用！'}`,
          confirmText: item.cleanupLabel || '确认清理',
          danger: item.kind !== 'keep_charging_stopped'
        });
        if (!res.ok) return;
        const key = `${item.kind}:${item.resourceId}`;
        orphanAudit.cleaningKey = key;
        try {
          const out = await API.postJSON('cleanup_orphan_resource', {
            kind: item.kind,
            resourceId: item.resourceId,
            groupKey: item.groupKey,
            regionId: item.regionId,
            accountId: item.accountId || 0
          });
          notifyToast(out.message || '清理完成', 'success');
          orphanAudit.items = orphanAudit.items.filter((x) => !(x.kind === item.kind && x.resourceId === item.resourceId));
          const nextWaste = {};
          for (const rem of orphanAudit.items) {
            if (rem.estMonthlyWaste > 0) {
              const acc = (config.value.Accounts || []).find((a) => a.groupKey === rem.groupKey);
              const c = rem.currency || siteDefaultCurrency(acc?.siteType);
              nextWaste[c] = (nextWaste[c] || 0) + Number(rem.estMonthlyWaste);
            }
          }
          orphanAudit.wasteByCurrency = nextWaste;
          await fetchStatusData().catch(() => {});
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          orphanAudit.cleaningKey = '';
        }
      };

      // --- F3: DNS Provider Connection Test ---
      const dnsTestState = reactive({ busy: false, ok: false, message: '' });
      const testDNSConnection = async () => {
        dnsTestState.busy = true;
        dnsTestState.message = '';
        try {
          const d = config.value.Ddns || {};
          const provider = d.provider || 'cloudflare';
          const payload = { provider, domain: d.domain || '' };
          if (provider === 'cloudflare') {
            payload.zone_id = d.cloudflare?.zone_id || '';
            payload.token = d.cloudflare?.token || '';
          } else {
            payload.id = d[provider]?.id || '';
            payload.secret = d[provider]?.secret || '';
          }
          const res = await API.postJSON('test_dns_connection', payload);
          dnsTestState.ok = true;
          dnsTestState.message = res.message || 'DNS 凭据与域名验证通过';
          notifyToast(dnsTestState.message, 'success');
        } catch (err) {
          dnsTestState.ok = false;
          dnsTestState.message = err.message;
          notifyToast(err.message, 'error');
        } finally {
          dnsTestState.busy = false;
        }
      };

      // --- F5: Multi-Select Batch Instance Actions & SSH Config Export ---
      const selectedInstanceIds = ref([]);
      const batchBusy = ref(false);
      const batchFailures = ref([]);
      const clearBatchFailures = () => { batchFailures.value = []; };
      const applyBatchActionOutcome = (out, fallbackMsg) => {
        const results = Array.isArray(out?.results) ? out.results : [];
        const failedItems = results.filter((r) => r && r.ok === false);
        if (out?.failed > 0 && failedItems.length) {
          const failedIds = failedItems.map((r) => Number(r.id)).filter((id) => id > 0);
          selectedInstanceIds.value = failedIds;
          batchFailures.value = failedItems.map((r) => {
            const inst = instances.value.find((i) => i.id === Number(r.id));
            return {
              id: Number(r.id) || 0,
              label: r.label || (inst ? instDisplayName(inst) : `实例 #${r.id}`),
              message: r.message || '执行失败'
            };
          });
          const preview = batchFailures.value.slice(0, 2).map((f) => `${f.label}: ${f.message}`).join('；');
          const tail = batchFailures.value.length > 2 ? `（另有 ${batchFailures.value.length - 2} 项）` : '';
          notifyToast(`${out.message || fallbackMsg} · ${preview}${tail}`, 'warning', 6000);
        } else {
          batchFailures.value = [];
          selectedInstanceIds.value = [];
          notifyToast(out?.message || fallbackMsg, out?.failed > 0 ? 'warning' : 'success', 4000);
        }
      };
      watch(visibleInstances, (list) => {
        if (!selectedInstanceIds.value.length) return;
        const allowed = new Set(list.map((i) => i.id));
        const filtered = selectedInstanceIds.value.filter((id) => allowed.has(id));
        if (filtered.length !== selectedInstanceIds.value.length) {
          selectedInstanceIds.value = filtered;
        }
      });
      const allVisibleSelected = computed(() => {
        const list = visibleInstances.value;
        return list.length > 0 && list.every((i) => selectedInstanceIds.value.includes(i.id));
      });
      const toggleSelectInstance = (id) => {
        const idx = selectedInstanceIds.value.indexOf(id);
        if (idx >= 0) selectedInstanceIds.value.splice(idx, 1);
        else selectedInstanceIds.value.push(id);
      };
      const toggleSelectAllVisible = () => {
        if (allVisibleSelected.value) selectedInstanceIds.value = [];
        else selectedInstanceIds.value = visibleInstances.value.map((i) => i.id);
      };
      const clearInstanceSelection = () => { selectedInstanceIds.value = []; batchFailures.value = []; };
      const runBatchAction = async (op, extra = {}) => {
        const ids = selectedInstanceIds.value.slice();
        if (!ids.length) { notifyToast('请先勾选至少一台实例', 'warning'); return; }
        const opLabels = { start: '批量开机', stop: '批量省钱停机', reboot: '批量重启', set_stop_mode: '批量设置停机偏好', set_maintenance: extra.minutes ? '批量开启维护接管' : '批量解除维护接管' };
        const res = await askConfirm({
          title: opLabels[op] || '批量操作',
          message: `确定对已勾选的 ${ids.length} 台实例执行「${opLabels[op] || op}」？`,
          confirmText: '确认执行',
          danger: op === 'stop' || op === 'reboot'
        });
        if (!res.ok) return;
        batchBusy.value = true;
        try {
          const out = await API.postJSON('batch_instance_action', { ids, op, ...extra });
          applyBatchActionOutcome(out, '批量操作已提交');
          await fetchStatusData();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          batchBusy.value = false;
        }
      };
      const exportSSHConfig = (onlySelected = false) => {
        if (privacy.value) {
          notifyToast('当前处于隐私打码模式，请先取消打码后再导出真实 IP 的 SSH Config', 'warning', true);
          return;
        }
        const source = onlySelected && selectedInstanceIds.value.length
          ? instances.value.filter((i) => selectedInstanceIds.value.includes(i.id))
          : visibleInstances.value;
        const lines = ['# Generated by ECS Controller', ''];
        const usedAliases = new Set();
        let count = 0;
        for (const inst of source) {
          if (!inst.publicIp) continue;
          const base = String(instDisplayName(inst) || inst.remark || inst.instanceId || ('ecs-' + inst.id))
            .replace(/[^a-zA-Z0-9._-]+/g, '-').replace(/^-+|-+$/g, '') || ('ecs-' + inst.id);
          let alias = base;
          if (usedAliases.has(alias.toLowerCase())) {
            let n = 2;
            while (usedAliases.has(`${base}-${n}`.toLowerCase())) n++;
            alias = `${base}-${n}`;
            if (usedAliases.has(alias.toLowerCase())) alias = `${base}-${inst.id}`;
          }
          usedAliases.add(alias.toLowerCase());
          lines.push(`Host ${alias}`);
          lines.push(`    HostName ${inst.publicIp}`);
          lines.push(`    User root`);
          lines.push(`    # Region: ${inst.regionId}  Instance: ${inst.instanceId}  Account: ${instAccountLabel(inst)}`);
          lines.push('');
          count++;
        }
        if (!count) { notifyToast('没有包含公网 IP 的实例可供导出', 'warning'); return; }
        const blob = new Blob([lines.join('\n')], { type: 'text/plain;charset=utf-8' });
        const a = document.createElement('a');
        a.href = URL.createObjectURL(blob);
        a.download = 'ecs-ssh-config';
        a.click();
        setTimeout(() => URL.revokeObjectURL(a.href), 15000);
        notifyToast(`已导出 ${count} 台节点的 SSH Config`, 'success');
      };
      const exportInstancesCSV = (onlySelected = false) => {
        const source = onlySelected && selectedInstanceIds.value.length
          ? instances.value.filter((i) => selectedInstanceIds.value.includes(i.id))
          : visibleInstances.value;
        const rows = [['面板名称', '云端原名', '所属账号', '实例ID', '地域', '状态', '公网IP', '带宽(Mbps)', '本月出站(GB)', '标签', '归属策略']];
        for (const inst of source) {
          rows.push([
            privacy.value ? '***' : instDisplayName(inst),
            privacy.value ? '***' : (inst.instanceName || inst.instanceId),
            privacy.value ? '***' : `${instAccountLabel(inst)} (${instAccountSite(inst)})`,
            privacy.value ? '***' : inst.instanceId,
            inst.regionId || '',
            statusText(inst.status),
            privacy.value ? '***' : (inst.publicIp || ''),
            inst.internetMaxBandwidthOut || 0,
            Number(inst.effectiveTrafficUsed ?? inst.trafficUsed ?? 0).toFixed(2),
            privacy.value ? '***' : (inst.customTags || []).join(' / '),
            ownerBadgeText(inst)
          ]);
        }
        const csvStr = window.ECSInsights?.csv ? window.ECSInsights.csv(rows) : rows.map((r) => r.join(',')).join('\n');
        const blob = new Blob([csvStr], { type: 'text/csv;charset=utf-8' });
        const a = document.createElement('a');
        a.href = URL.createObjectURL(blob);
        a.download = 'ecs-instances.csv';
        a.click();
        setTimeout(() => URL.revokeObjectURL(a.href), 15000);
        notifyToast(`已导出 ${source.length} 条实例清单`, 'success');
      };

      // --- 1-Click Instance Label / Rename, Batch Labeling & Account Group Quick Label ---
      const mergeTagList = (existing, incoming) => {
        const out = [];
        const seen = new Set();
        for (const raw of [...(existing || []), ...(incoming || [])]) {
          const t = String(raw || '').trim().slice(0, 20);
          if (!t) continue;
          const k = t.toLowerCase();
          if (seen.has(k)) continue;
          seen.add(k);
          out.push(t);
          if (out.length >= 8) break;
        }
        return out;
      };

      const labelModal = reactive({
        open: false, busy: false, inst: null,
        form: {
          accountId: 0,
          customName: '',
          customTags: [],
          tagInput: '',
          customNote: '',
          colorTag: '',
          syncCloudName: false
        }
      });
      const openLabelModal = (inst) => {
        if (!inst) return;
        labelModal.inst = inst;
        Object.assign(labelModal.form, {
          accountId: inst.id,
          customName: inst.customName || '',
          customTags: Array.isArray(inst.customTags) ? inst.customTags.slice(0, 8) : [],
          tagInput: '',
          customNote: inst.customNote || '',
          colorTag: inst.colorTag || '',
          syncCloudName: false
        });
        labelModal.open = true;
      };
      const addLabelTagsFromInput = () => {
        const tokens = parseTagTokens(labelModal.form.tagInput);
        if (!tokens.length) return;
        const merged = mergeTagList(labelModal.form.customTags, tokens);
        if (labelModal.form.customTags.length + tokens.length > 8 && merged.length === 8) {
          notifyToast('最多支持 8 个自定义标签', 'warning', 2200);
        }
        labelModal.form.customTags = merged;
        labelModal.form.tagInput = '';
      };
      const toggleLabelPresetTag = (tag) => {
        const idx = labelModal.form.customTags.findIndex((t) => t.toLowerCase() === tag.toLowerCase());
        if (idx >= 0) {
          labelModal.form.customTags.splice(idx, 1);
        } else {
          if (labelModal.form.customTags.length >= 8) {
            notifyToast('最多支持 8 个自定义标签', 'warning', 2200);
            return;
          }
          labelModal.form.customTags.push(tag);
        }
      };
      const removeLabelTag = (tag) => {
        labelModal.form.customTags = labelModal.form.customTags.filter((t) => t !== tag);
      };
      const saveInstanceLabel = async () => {
        if (labelModal.busy) return;
        addLabelTagsFromInput();
        const f = labelModal.form;
        labelModal.busy = true;
        try {
          const res = await API.postJSON('save_instance_label', {
            accountId: f.accountId,
            customName: f.customName.trim().slice(0, 60),
            customTags: f.customTags.slice(0, 8),
            customNote: f.customNote.trim().slice(0, 300),
            colorTag: f.colorTag || '',
            syncCloudName: !!f.syncCloudName
          });
          const target = instances.value.find((x) => x.id === f.accountId);
          if (target) {
            const nextCustomName = res.data?.customName ?? f.customName.trim().slice(0, 60);
            const nextTags = Array.isArray(res.data?.customTags) ? res.data.customTags : f.customTags.slice(0, 8);
            const nextNote = res.data?.customNote ?? f.customNote.trim().slice(0, 300);
            const nextColor = res.data?.colorTag ?? (f.colorTag || '');
            target.customName = nextCustomName;
            target.customTags = nextTags;
            target.customNote = nextNote;
            target.colorTag = nextColor;
            if (res.data?.instanceName) target.instanceName = res.data.instanceName;
            target.displayName = res.data?.displayName || nextCustomName || target.instanceName || target.instanceId;
          }
          labelModal.open = false;
          const cloudWarn = res.cloudSyncWarning || res.cloudWarning || res.warning;
          if (cloudWarn) {
            notifyToast(`本地别名与标注已保存，但同步云端名称提示：${cloudWarn}`, 'warning', 5200);
          } else {
            notifyToast(res.message || '实例别名与标注已保存', 'success', 2600);
          }
          fetchStatusData().catch(() => {});
          if (activeTab.value === 'rotation') fetchRotationGroups().catch(() => {});
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          labelModal.busy = false;
        }
      };

      const batchLabelModal = reactive({
        open: false, busy: false,
        mode: 'add_tags', // 'add_tags' | 'set_tags' | 'clear_tags' | 'set_color'
        tags: [], tagInput: '', colorTag: ''
      });
      const openBatchLabelModal = () => {
        if (!selectedInstanceIds.value.length) {
          notifyToast('请先勾选至少一台实例', 'warning');
          return;
        }
        batchLabelModal.mode = 'add_tags';
        batchLabelModal.tags = [];
        batchLabelModal.tagInput = '';
        batchLabelModal.colorTag = '';
        batchLabelModal.open = true;
      };
      const addBatchTagsFromInput = () => {
        const tokens = parseTagTokens(batchLabelModal.tagInput);
        if (!tokens.length) return;
        batchLabelModal.tags = mergeTagList(batchLabelModal.tags, tokens);
        batchLabelModal.tagInput = '';
      };
      const toggleBatchPresetTag = (tag) => {
        const idx = batchLabelModal.tags.findIndex((t) => t.toLowerCase() === tag.toLowerCase());
        if (idx >= 0) batchLabelModal.tags.splice(idx, 1);
        else if (batchLabelModal.tags.length < 8) batchLabelModal.tags.push(tag);
        else notifyToast('最多支持 8 个标签', 'warning', 2000);
      };
      const removeBatchTag = (tag) => {
        batchLabelModal.tags = batchLabelModal.tags.filter((t) => t !== tag);
      };
      const saveBatchLabel = async () => {
        if (batchLabelModal.busy) return;
        addBatchTagsFromInput();
        const ids = selectedInstanceIds.value.slice();
        if (!ids.length) { notifyToast('请先勾选实例', 'warning'); return; }
        if ((batchLabelModal.mode === 'add_tags' || batchLabelModal.mode === 'set_tags') && !batchLabelModal.tags.length) {
          notifyToast('请至少选择或输入一个标签', 'warning');
          return;
        }
        batchLabelModal.busy = true;
        try {
          const res = await API.postJSON('batch_label_instances', {
            accountIds: ids,
            mode: batchLabelModal.mode,
            tags: batchLabelModal.tags.slice(0, 8),
            colorTag: batchLabelModal.colorTag || ''
          });
          notifyToast(res.message || `已更新 ${ids.length} 台实例标注`, 'success');
          batchLabelModal.open = false;
          selectedInstanceIds.value = [];
          await fetchStatusData();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          batchLabelModal.busy = false;
        }
      };

      const accountLabelModal = reactive({
        open: false, busy: false,
        form: { groupKey: '', remark: '', colorTag: '', note: '' }
      });
      const openAccountLabelModal = (acc) => {
        if (!acc) return;
        Object.assign(accountLabelModal.form, {
          groupKey: acc.groupKey || '',
          remark: acc.remark || '',
          colorTag: acc.colorTag || '',
          note: acc.note || ''
        });
        accountLabelModal.open = true;
      };
      const saveAccountGroupLabel = async () => {
        if (accountLabelModal.busy) return;
        const f = accountLabelModal.form;
        if (!f.groupKey) return;
        const nextRemark = f.remark.trim().slice(0, 40);
        const nextColor = f.colorTag || '';
        const nextNote = f.note.trim().slice(0, 200);
        accountLabelModal.busy = true;
        try {
          const res = await API.postJSON('save_account_group_label', {
            groupKey: f.groupKey,
            remark: nextRemark,
            colorTag: nextColor,
            note: nextNote
          });
          const acc = (config.value.Accounts || []).find((a) => a.groupKey === f.groupKey);
          if (acc) {
            acc.remark = nextRemark;
            acc.colorTag = nextColor;
            acc.note = nextNote;
          }
          for (const inst of instances.value) {
            if (inst.groupKey === f.groupKey) {
              inst.accountRemark = nextRemark;
              inst.remark = nextRemark;
              inst.accountColor = nextColor;
            }
          }
          accountLabelModal.open = false;
          notifyToast(res.message || '账号备注与色标已更新', 'success', 2600);
          Promise.all([fetchConfig(true), fetchStatusData(), fetchOverviewCharts()]).catch(() => {});
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          accountLabelModal.busy = false;
        }
      };
      const deleteRotationGroup = async (rg) => {
        const res = await askConfirm({ title: '删除编排组', message: `确定删除编排组「${rg.name}」？不会影响实例本身。`, confirmText: '删除', danger: true });
        if (!res.ok) return;
        try {
          await API.postJSON('delete_rotation_group', { id: rg.id });
          notifyToast('编排组已删除', 'success');
          await Promise.all([fetchRotationGroups(), fetchDNSRecords().catch(() => {}), fetchKeepalives().catch(() => {}), fetchStatusData().catch(() => {})]);
        } catch (err) {
          notifyToast(err.message, 'error');
        }
      };

      // --- Account Group Modal & RAM Test & Billing Details ---
      const accountModal = reactive({
        goal: 'readonly', open: false, editIndex: -1, editGroupKey: '', busy: false, testing: false, testResult: null,
        form: {
          AccessKeyId: '', AccessKeySecret: '', regionId: 'cn-hongkong', maxTraffic: 200,
          remark: '', colorTag: '', note: '', siteType: 'china', groupKey: '',
          scheduleEnabled: false, scheduleMode: 'daily', scheduleStartEnabled: true, scheduleStopEnabled: true,
          startTime: '08:00', stopTime: '23:00', scheduleWeekdays: '', startCron: '0 8 * * 1-5', stopCron: '0 23 * * 1-5',
          balanceAlertThreshold: 0, monthlyBudgetLimit: 0, budgetAction: 'notify_only', budgetExtrapolate: false
        }
      });
      const clearAccountModalSensitive = () => {
        accountTestSeq++;
        accountModal.testing = false;
        accountModal.testResult = null;
        accountModal.editIndex = -1;
        accountModal.editGroupKey = '';
        Object.assign(accountModal.form, {
          AccessKeyId: '', AccessKeySecret: '', regionId: 'cn-hongkong', maxTraffic: 200,
          remark: '', colorTag: '', note: '', siteType: 'china', groupKey: '',
          poolAlias: '', windows: [],
          scheduleEnabled: false, scheduleMode: 'daily', scheduleStartEnabled: true, scheduleStopEnabled: true,
          startTime: '08:00', stopTime: '23:00', scheduleWeekdays: '', startCron: '0 8 * * 1-5', stopCron: '0 23 * * 1-5',
          balanceAlertThreshold: 0, monthlyBudgetLimit: 0, budgetAction: 'notify_only', budgetExtrapolate: false
        });
      };
      watch(() => accountModal.open, (v) => {
        if (!v) clearAccountModalSensitive();
      });

      const openAccountModal = (acc = null, idx = -1) => {
        accountTestSeq++;
        accountModal.testing = false;
        accountModal.regions=REGIONS;
        accountModal.customQuota=false;
        accountModal.form.windows=JSON.parse(JSON.stringify(acc?.windows||[]));
        accountModal.form.poolAlias=acc?.poolAlias||'';
        accountModal.editIndex = acc ? idx : -1;
        accountModal.editGroupKey = acc?.groupKey || '';
        accountModal.testResult = null;
        if (acc) {
          Object.assign(accountModal.form, {
            AccessKeyId: acc.AccessKeyId || '',
            AccessKeySecret: acc.AccessKeySecretSet ? '********' : '',
            regionId: acc.regionId || 'cn-hongkong',
            maxTraffic: Number(acc.maxTraffic) || 200,
            remark: acc.remark || '',
            colorTag: acc.colorTag || '',
            note: acc.note || '',
            siteType: acc.siteType || 'china',
            groupKey: acc.groupKey || '',
            scheduleEnabled: !!acc.scheduleEnabled,
            scheduleMode: acc.scheduleMode || 'daily',
            scheduleStartEnabled: acc.scheduleStartEnabled !== false,
            scheduleStopEnabled: acc.scheduleStopEnabled !== false,
            startTime: acc.startTime || '08:00',
            stopTime: acc.stopTime || '23:00',
            scheduleWeekdays: acc.scheduleWeekdays || '',
            startCron: acc.startCron || '0 8 * * 1-5',
            stopCron: acc.stopCron || '0 23 * * 1-5',
            balanceAlertThreshold: Number(acc.balanceAlertThreshold) || 0,
            monthlyBudgetLimit: Number(acc.monthlyBudgetLimit) || 0,
            budgetAction: acc.budgetAction || 'notify_only',
            budgetExtrapolate: !!acc.budgetExtrapolate
          });
        } else {
          Object.assign(accountModal.form, {
            AccessKeyId: '', AccessKeySecret: '', regionId: 'cn-hongkong', maxTraffic: 200,
            remark: '', colorTag: '', note: '', siteType: 'china', groupKey: '',
            scheduleEnabled: false, scheduleMode: 'daily', scheduleStartEnabled: true, scheduleStopEnabled: true,
            startTime: '08:00', stopTime: '23:00', scheduleWeekdays: '', startCron: '0 8 * * 1-5', stopCron: '0 23 * * 1-5',
            balanceAlertThreshold: 0, monthlyBudgetLimit: 0, budgetAction: 'notify_only', budgetExtrapolate: false
          });
        }
        accountModal.open = true;
      };

      const isWeekdaySelected = (dayVal) => {
        const list = (accountModal.form.scheduleWeekdays || '').split(',').map((s) => s.trim()).filter(Boolean);
        return list.includes(String(dayVal));
      };
      const toggleWeekday = (dayVal) => {
        const list = (accountModal.form.scheduleWeekdays || '').split(',').map((s) => s.trim()).filter(Boolean);
        const key = String(dayVal);
        const idx = list.indexOf(key);
        if (idx >= 0) list.splice(idx, 1);
        else list.push(key);
        accountModal.form.scheduleWeekdays = list.join(',');
      };

      watch(() => [accountModal.form.AccessKeyId, accountModal.form.AccessKeySecret,
        accountModal.form.regionId, accountModal.form.siteType, accountModal.goal], () => {
        accountTestSeq++;
        accountModal.testing = false;
        accountModal.testResult = null;
      }, { flush: 'sync' });
      const runAccountPermissionTest = async () => {
        if (!loggedIn.value || !accountModal.open) return;
        const seq = ++accountTestSeq;
        const targetAk = accountModal.form.AccessKeyId;
        const targetRegion = accountModal.form.regionId;
        accountModal.testing = true;
        accountModal.testResult = null;
        try {
          const res = await API.postJSON('test_account', { goal: accountModal.goal, account: { ...accountModal.form } });
          if (seq !== accountTestSeq || !loggedIn.value || !accountModal.open || accountModal.form.AccessKeyId !== targetAk || accountModal.form.regionId !== targetRegion) return;
          accountModal.testResult = res;
          notifyToast(res.message || '检查完成', res.status==='ok'?'success':res.status==='error'?'error':'warning');
        } catch (err) {
          if (seq === accountTestSeq && loggedIn.value && accountModal.open) notifyToast(err.message, 'error');
        } finally {
          if (seq === accountTestSeq) accountModal.testing = false;
        }
      };

      const validateAccounts = (list = config.value.Accounts) => {
        const seen = new Set();
        for (const acc of list || []) {
          if (!acc.AccessKeyId?.trim() || !acc.regionId?.trim()) {
            notifyToast('AccessKey ID 和区域不能为空', 'warning');
            return false;
          }
          const key = `${acc.AccessKeyId.trim()}|${acc.regionId.trim().toLowerCase()}`;
          if (seen.has(key)) {
            notifyToast('同一账号不能重复添加相同区域', 'warning');
            return false;
          }
          seen.add(key);
        }
        return true;
      };

      const persistConfig = (message = '系统设置已保存', scope = 'settings', accountsOverride = null) => API.persistConfig({
        config,
        configBaseline,
        validateAccounts,
        accountsOverride,
        fetchImpl: API.request,
        fetchConfig: () => fetchConfig(false),
        syncSettings: () => fetchConfig(false),
        fetchStatusData,
        fetchAllInstances: () => Promise.all([fetchOverviewCharts(), fetchRotationGroups()]),
        openAlert: (msg, type) => notifyToast(msg, type === 'info' ? 'warning' : (type || 'success')),
        message,
        scope
      });

      const saveAccountModal = async () => {
        if (!accountModal.form.AccessKeyId.trim() || !accountModal.form.regionId.trim()) {
          notifyToast('请填写 AccessKey ID 和区域', 'warning'); return;
        }
        if (accountModal.editIndex < 0 && !accountModal.editGroupKey && !accountModal.form.AccessKeySecret.trim()) {
          notifyToast('新账号必须填写 AccessKey Secret', 'warning'); return;
        }
        if(!(Number(accountModal.form.maxTraffic)>0)){notifyToast('请填写大于 0 的流量额度','warning');return}
        if(+accountModal.form.monthlyBudgetLimit>0&&['budget_unbind_eip','budget_block_sg'].includes(accountModal.form.budgetAction)){
          const action=accountModal.form.budgetAction==='budget_unbind_eip'?'解绑 EIP':'拦截独占安全组的出站流量';
          const accepted=await askConfirm({title:'确认启用预算网络保护',message:'本组达到预算'+(accountModal.form.budgetExtrapolate?'或预计月底超支':'')+'时会'+action+'，可能中断连接。无法核实时只提醒。',confirmText:'确认启用',danger:true});
          if(!accepted.ok)return;
        }
        accountModal.busy = true;
        try {
          const entry = {
            ...accountModal.form,
            AccessKeyId: accountModal.form.AccessKeyId.trim(),
            regionId: accountModal.form.regionId.trim(),
            maxTraffic: Number(accountModal.form.maxTraffic) || recommended.value,
            balanceAlertThreshold: Number(accountModal.form.balanceAlertThreshold) || 0,
            monthlyBudgetLimit: Number(accountModal.form.monthlyBudgetLimit) || 0
          };
          const nextAccounts = (config.value.Accounts || []).map((a) => ({ ...a }));
          const isEditing = !!(accountModal.editGroupKey || accountModal.editIndex >= 0);
          if (isEditing) {
            const targetIdx = accountModal.editGroupKey
              ? nextAccounts.findIndex((a) => a.groupKey === accountModal.editGroupKey)
              : accountModal.editIndex;
            if (targetIdx < 0 || targetIdx >= nextAccounts.length) {
              notifyToast('原账号组已不存在或已被移除，请刷新后重试', 'warning');
              return;
            }
            nextAccounts.splice(targetIdx, 1, entry);
          } else {
            nextAccounts.push(entry);
          }
          const ok = await persistConfig('账号配置已保存并同步实例', 'accounts', nextAccounts);
          if (ok) accountModal.open = false;
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          accountModal.busy = false;
        }
      };

      const deleteAccountGroup = async (idx) => {
        const acc = config.value.Accounts[idx];
        if (!acc) return;
        const targetKey = acc.groupKey || '';
        const res = await askConfirm({
          title: '删除账号组',
          message: `确定移除账号组「${acc.remark || acc.AccessKeyId} (${acc.regionId})」？该操作仅从本面板移除管理，不会销毁云端实例。`,
          confirmText: '确认移除',
          danger: true
        });
        if (!res.ok) return;
        try {
          const nextAccounts = (config.value.Accounts || []).map((a) => ({ ...a }));
          const targetIdx = targetKey ? nextAccounts.findIndex((a) => a.groupKey === targetKey) : idx;
          if (targetIdx < 0 || targetIdx >= nextAccounts.length) return;
          nextAccounts.splice(targetIdx, 1);
          await persistConfig('账号组已移除', 'accounts', nextAccounts);
        } catch (err) {
          notifyToast(err.message, 'error');
        }
      };

      const syncAccountGroup = async (acc) => {
        busyIds['grp-' + acc.groupKey] = true;
        try {
          const res = await API.postJSON('sync_account_group', { groupKey: acc.groupKey });
          notifyToast(`同步完成，共发现 ${res.count} 台实例`, 'success');
          await Promise.all([fetchConfig(true), fetchStatusData(), fetchOverviewCharts()]);
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          busyIds['grp-' + acc.groupKey] = false;
        }
      };

      const restoreScheduleBlock = async (acc) => {
        try {
          await API.postJSON('restore_schedule_block', { groupKey: acc.groupKey });
          notifyToast('已解除定时任务流量封锁', 'success');
          await Promise.all([fetchConfig(true), fetchStatusData()]);
        } catch (err) {
          notifyToast(err.message, 'error');
        }
      };

      // --- Billing Details Modal ---
      let billSequence=0;
      const billingModal = reactive({ open: false, groupKey: '', fallbackAcc: null, loading: false, error: '', data: null, days: 7 });
      const billingModalAcc = computed(() =>
        (config.value.Accounts || []).find((a) => a.groupKey === billingModal.groupKey) || billingModal.fallbackAcc
      );
      const openBillingDetails = async (acc, days = 7) => {
        if (!acc) return;
        const request=++billSequence;
        billingModal.groupKey = acc.groupKey || '';
        billingModal.fallbackAcc = acc;
        billingModal.days = days;
        billingModal.open = true;
        billingModal.loading = true;
        billingModal.error = '';
        billingModal.data = null;
        try {
          const res = await API.postJSON('get_bill_details', { group_key: acc.groupKey, days });
          if(request===billSequence)billingModal.data = res.data;
        } catch (err) {
          if(request===billSequence)billingModal.error = err.message;
        } finally {
          if(request===billSequence)billingModal.loading = false;
        }
      };
      const billingGroupedDays = computed(() => {
        const items = billingModal.data?.items || [];
        const groups = {};
        for (const item of items) {
          const day = item.date || '未知日期';
          if (!groups[day]) groups[day] = { date: day, total: 0, items: [] };
          groups[day].total += Number(item.amount || 0);
          groups[day].items.push(item);
        }
        return Object.values(groups).sort((a, b) => b.date.localeCompare(a.date));
      });
      const closeBillingDetails = () => {
        billSequence++;
        billingModal.open = false;
        billingModal.loading = false;
        billingModal.error = '';
        billingModal.data = null;
        billingModal.groupKey = '';
        billingModal.fallbackAcc = null;
      };
      const describeBillingItem = (item) => {
        if (!BillingDisplay) return { product: item.product_name, item: item.billing_item, summary: '' };
        const labels = BillingDisplay.itemLabels(item);
        const pres = BillingDisplay.usagePresentation ? BillingDisplay.usagePresentation(item) : null;
        const summary = pres ? [pres.primary, pres.current, pres.billing, pres.config].filter(Boolean).join(' · ') : '';
        return { ...labels, summary };
      };

      // --- Settings Actions ---
      const savingSettings = ref(false);
      const saveSystemSettings = async () => {
        if (!settingsDirty.value && !extra.optionsDirty.value) return;
        savingSettings.value = true;
        try {
          if (settingsDirty.value) {
            await persistConfig('系统设置已保存', 'settings');
            savedThreshold.value = config.value.traffic_threshold;
            savedAction.value = config.value.threshold_action;
            passwordLoginEnabled.value = config.value.password_login_enabled !== false;
            passkeyEnabled.value = (config.value.passkey_count || 0) > 0;
            sim.result = null;
            brand.name = config.value.AppBrand?.name || 'ECS 控制台';
            brand.logo_url = config.value.AppBrand?.logo_url || '';
            brand.logo_preset = config.value.AppBrand?.logo_preset || logoChoice.value || 'umaru';
            persistBrandCache(brand);
          }
          if (extra.optionsDirty.value) {
            await extra.saveInsights();
          }
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          savingSettings.value = false;
        }
      };

      const testingChannel = ref('');
      const testNotification = async (channel) => {
        testingChannel.value = channel;
        try {
          let action = 'send_test_email', payload = {};
          if (channel === 'email') {
            action = 'send_test_email';
            const n = config.value.Notification;
            payload = { host: n.host, port: n.port, username: n.username, password: n.password, secure: n.secure, email: n.email };
          } else if (channel === 'telegram') {
            action = 'send_test_telegram';
            payload = { telegram: config.value.Notification.telegram };
          } else if (channel === 'bark') {
            action = 'send_test_bark';
            payload = { bark: config.value.Notification.bark };
          } else {
            action = 'send_test_webhook';
            payload = { webhook: config.value.Notification.webhook };
          }
          const res = await API.postJSON(action, payload);
          if (!res.success) throw new Error(res.message || '发送失败');
          notifyToast(res.message || '测试消息已发送', 'success');
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          testingChannel.value = '';
        }
      };

      const insertWebhookVar = (token) => {
        const cur = config.value.Notification.webhook.body || '';
        config.value.Notification.webhook.body = cur + token;
      };
      const onWebhookPresetChange = () => {
        if (config.value.Notification?.webhook?.preset !== 'custom') {
          config.value.Notification.webhook.body = '';
        }
      };

      // --- API Keys ---
      let keyCreateSeq = 0;
      const newKeyForm = reactive({ name: '', scopes: 'read', busy: false, createdRawKey: '', createdId: null });
      watch(() => newKeyForm.scopes, () => { newKeyForm.createdRawKey = ''; }, { flush: 'sync' });
      const createAPIKey = async () => {
        if (!newKeyForm.name.trim()) { notifyToast('请输入密钥名称', 'warning'); return; }
        const seq = ++keyCreateSeq;
        newKeyForm.createdRawKey = '';
        newKeyForm.busy = true;
        try {
          const res = await API.postJSON('create_api_key', { name: newKeyForm.name.trim(), scopes: newKeyForm.scopes });
          if (seq !== keyCreateSeq || !loggedIn.value) return;
          newKeyForm.createdId = res.data?.id;
          newKeyForm.createdRawKey = res.key;
          newKeyForm.name = '';
          notifyToast('API 密钥已创建，请立即妥善保存', 'success');
          await fetchAPIKeys();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          if (seq === keyCreateSeq) newKeyForm.busy = false;
        }
      };
      const revokeAPIKey = async (k) => {
        const res = await askConfirm({ title: '吊销 API 密钥', message: `吊销后使用「${k.name} (${k.keyPrefix})」的外部小组件或脚本将立即失去访问权限。`, confirmText: '确认吊销', danger: true });
        if (!res.ok) return;
        try {
          await API.postJSON('revoke_api_key', { id: k.id });
          if (newKeyForm.createdId === k.id) newKeyForm.createdRawKey = '';
          notifyToast('密钥已吊销', 'success');
          await fetchAPIKeys();
        } catch (err) {
          notifyToast(err.message, 'error');
        }
      };

      // --- Multi-device Sessions ---
      const revokeSession = async (sess) => {
        try {
          await API.postJSON('revoke_session', { idPrefix: sess.idPrefix });
          notifyToast('已注销该设备会话', 'success');
          await fetchSessions();
        } catch (err) {
          notifyToast(err.message, 'error');
        }
      };
      const revokeOtherSessions = async () => {
        const res = await askConfirm({ title: '注销所有其他设备', message: '除当前浏览器外，其余所有登录会话将立即失效。', confirmText: '全部注销', danger: true });
        if (!res.ok) return;
        try {
          await API.postJSON('revoke_other_sessions', {});
          notifyToast('已注销所有其他设备', 'success');
          await fetchSessions();
        } catch (err) {
          notifyToast(err.message, 'error');
        }
      };

      // --- Logo Upload & Backup / Restore ---
      const uploadLogoFile = async (e) => {
        const file = e.target.files?.[0];
        if (!file) return;
        const fd = new FormData();
        fd.append('logo', file);
        try {
          const res = await API.postForm('upload_logo', fd);
          const url = `${res.url}&v=${Date.now()}`;
          config.value.AppBrand.logo_url = url;
          brand.logo_url = url;
          persistBrandCache(brand);
          try {
            const base = JSON.parse(configBaseline.value || '{}');
            if (base && typeof base === 'object') {
              base.AppBrand = { ...(base.AppBrand || {}), logo_url: url };
              configBaseline.value = JSON.stringify(base);
            }
          } catch (_) {}
          notifyToast('品牌 Logo 已上传', 'success');
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          e.target.value = '';
        }
      };

      const backupCurrentPassword = ref('');
      const backupState = reactive({ exportPassword: '', restorePassword: '', restoreFile: null, busy: false, previewing: false, preview: null });
      const previewBackupFile = async () => {
        if (!backupState.restoreFile) { notifyToast('请先选择 .ecsbkp 备份文件', 'warning'); return; }
        if ((backupState.restorePassword || '').length < 8) { notifyToast('请输入备份密码（至少 8 位）', 'warning'); return; }
        backupState.previewing = true;
        backupState.preview = null;
        try {
          const fd = new FormData();
          fd.append('backup', backupState.restoreFile);
          fd.append('password', backupState.restorePassword);
          const res = await API.postForm('preview_backup', fd);
          backupState.preview = res.data || null;
          notifyToast('备份预检通过，请核对快照内容后再确认恢复', 'success');
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          backupState.previewing = false;
        }
      };

      // --- v3 Operational & Cloud-Verified Modules (A1–A7, B1–B7) ---
      const drawerMetrics = reactive({ loading: false, data: null, error: '', calibrating: false });
      let metricsSeq = 0;
      const loadInstanceMetrics = async (inst, forceCms = false) => {
        if (!inst) return;
        const targetId = inst.id;
        const seq = ++metricsSeq;
        drawerMetrics.loading = true;
        drawerMetrics.error = '';
        try {
          const res = await API.postJSON('get_instance_metrics', { accountId: targetId, forceCms });
          if (seq === metricsSeq && drawerInstId.value === targetId) {
            drawerMetrics.data = res.data || null;
          }
        } catch (err) {
          if (seq === metricsSeq && drawerInstId.value === targetId) {
            drawerMetrics.error = err.message;
          }
        } finally {
          if (seq === metricsSeq) drawerMetrics.loading = false;
        }
      };
      const calibrateProbeNow = async (inst) => {
        if (!inst) return;
        drawerMetrics.calibrating = true;
        try {
          const res = await API.postJSON('calibrate_probe', { accountId: inst.id });
          notifyToast(res.message || '探针基准已对齐云端', 'success');
          await fetchStatusData();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          drawerMetrics.calibrating = false;
        }
      };

      const sgModal = reactive({
        open: false, inst: null, direction: 'ingress', loading: false, busy: false,
        sgId: '', clientIp: '', rules: [],
        form: { ipProtocol: 'tcp', portRange: '22', cidr: '', useClientIp: true, ttlMinutes: 60, ddnsDomain: '', description: '', policy: 'accept', priority: 1 }
      });
      let sgSeq = 0;
      watch(() => sgModal.open, (v) => {
        if (!v) {
          sgSeq++;
          sgModal.loading = false;
        }
      });
      const openSGModal = async (inst) => {
        if (!inst) return;
        sgSeq++;
        sgModal.inst = inst;
        sgModal.direction = 'ingress';
        sgModal.sgId = inst.securityGroupId || '';
        sgModal.clientIp = '';
        sgModal.rules = [];
        Object.assign(sgModal.form, { ipProtocol: 'tcp', portRange: '22', cidr: '', useClientIp: true, ttlMinutes: 60, ddnsDomain: '', description: '', policy: 'accept', priority: 1 });
        sgModal.open = true;
        await loadSGRules();
      };
      const loadSGRules = async () => {
        if (!sgModal.inst) return;
        const seq = ++sgSeq;
        const targetId = sgModal.inst.id;
        const dir = sgModal.direction;
        sgModal.loading = true;
        try {
          const res = await API.postJSON('get_security_group_rules', { accountId: targetId, direction: dir });
          if (seq !== sgSeq || !sgModal.open || sgModal.inst?.id !== targetId || sgModal.direction !== dir) return;
          sgModal.sgId = res.securityGroupId || sgModal.inst.securityGroupId || '';
          sgModal.clientIp = res.clientIp || '';
          sgModal.rules = res.rules || [];
        } catch (err) {
          if (seq === sgSeq && sgModal.open && sgModal.inst?.id === targetId && sgModal.direction === dir) {
            notifyToast(err.message, 'error');
          }
        } finally {
          if (seq === sgSeq) sgModal.loading = false;
        }
      };
      const addSGRule = async () => {
        if (!sgModal.inst) return;
        sgModal.busy = true;
        try {
          const ddns = (sgModal.form.ddnsDomain || '').trim();
          const res = await API.postJSON('add_security_group_rule', {
            accountId: sgModal.inst.id,
            direction: sgModal.direction,
            ipProtocol: sgModal.form.ipProtocol,
            portRange: sgModal.form.ipProtocol === 'icmp' ? '-1/-1' : sgModal.form.portRange,
            cidr: sgModal.form.useClientIp ? '' : sgModal.form.cidr,
            useClientIp: sgModal.form.useClientIp && !ddns,
            ttlMinutes: ddns ? 0 : (Number(sgModal.form.ttlMinutes) || 0),
            ddnsDomain: ddns,
            policy: sgModal.form.policy || 'accept',
            priority: Math.max(1, Math.min(100, Number(sgModal.form.priority) || 1)),
            description: (sgModal.form.description || '').trim()
          });
          notifyToast(res.message || '安全组规则已放行', 'success');
          sgModal.form.description = '';
          await loadSGRules();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          sgModal.busy = false;
        }
      };
      const revokeSGRule = async (rule) => {
        if (!sgModal.inst || !rule?.ruleId) return;
        const ok = await askConfirm({
          title: '撤销安全组规则',
          message: `确定撤销 ${rule.ipProtocol} ${rule.portRange} (${rule.cidr}) 规则？撤销后立即生效。`,
          confirmText: '确认撤销',
          danger: true
        });
        if (!ok.ok) return;
        sgModal.busy = true;
        try {
          await API.postJSON('revoke_security_group_rule', { accountId: sgModal.inst.id, direction: sgModal.direction, ruleId: rule.ruleId });
          notifyToast('安全组规则已撤销', 'success');
          await loadSGRules();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          sgModal.busy = false;
        }
      };

      const opsModal = reactive({
        open: false, inst: null, instId: 0, tab: 'attr', busy: false, loadingSnaps: false,
        disks: [], snapshots: [],
        attr: { instanceName: '', password: '', deletionProtection: false },
        release: { afterHours: 6, customTime: '' },
        snap: { diskId: '', snapshotName: '', retentionDays: 3 },
        reinstall: { osKey: 'debian_12', password: '', systemDiskSize: 0, confirmInstanceId: '' }
      });
      const opsModalInst = computed(() => instances.value.find((x) => x.id === opsModal.instId) || opsModal.inst);
      let opsSnapSeq = 0;
      watch(() => opsModal.open, (v) => {
        if (!v) {
          opsSnapSeq++;
          opsModal.loadingSnaps = false;
          opsModal.attr.password = '';
          opsModal.reinstall.password = '';
          opsModal.reinstall.confirmInstanceId = '';
        }
      });
      const openOpsModal = async (inst, tab = 'attr') => {
        if (!inst) return;
        opsSnapSeq++;
        opsModal.loadingSnaps = false;
        opsModal.inst = inst;
        opsModal.instId = inst.id;
        opsModal.tab = tab;
        opsModal.disks = [];
        opsModal.snapshots = [];
        opsModal.snap.diskId = '';
        opsModal.snap.snapshotName = '';
        opsModal.snap.retentionDays = 3;
        opsModal.attr.instanceName = inst.instanceName || '';
        opsModal.attr.password = '';
        opsModal.attr.deletionProtection = !!inst.deletionProtection;
        opsModal.release.afterHours = 6;
        opsModal.release.customTime = '';
        opsModal.reinstall.osKey = 'debian_12';
        opsModal.reinstall.systemDiskSize = 0;
        opsModal.reinstall.confirmInstanceId = '';
        opsModal.reinstall.password = '';
        v4?.syncOpsV4ForInstance(inst);
        opsModal.open = true;
        if (tab === 'snap') await loadOpsSnapshots();
        else if (tab === 'spec') await v4?.loadOpsDisks();
        else if (tab === 'keypair') await v4?.loadOpsKeyPairs();
        else if (tab === 'image') await v4?.loadOpsSelfImages();
      };
      const saveInstanceAttr = async () => {
        if (!opsModal.inst) return;
        opsModal.busy = true;
        try {
          const payload = { accountId: opsModal.inst.id, instanceName: opsModal.attr.instanceName, deletionProtection: opsModal.attr.deletionProtection };
          if (opsModal.attr.password) payload.password = opsModal.attr.password;
          const res = await API.postJSON('modify_instance_attr', payload);
          opsModal.attr.password = '';
          notifyToast(res.message || '实例属性已更新', 'success');
          await fetchStatusData();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          opsModal.busy = false;
        }
      };
      const saveAutoRelease = async (clear = false) => {
        if (!opsModal.inst) return;
        opsModal.busy = true;
        try {
          const payload = { accountId: opsModal.inst.id };
          const usingAfterHours = !clear && !opsModal.release.customTime;
          if (clear) payload.autoReleaseTime = '';
          else if (opsModal.release.customTime) payload.autoReleaseTime = opsModal.release.customTime;
          else payload.afterHours = Number(opsModal.release.afterHours) || 6;
          const res = await API.postJSON('set_auto_release_time', payload);
          opsModal.release.customTime = (clear || usingAfterHours) ? '' : (res.autoReleaseTime || '');
          notifyToast(res.message || '定时释放设置已更新', 'success');
          await fetchStatusData();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          opsModal.busy = false;
        }
      };
      const loadOpsSnapshots = async () => {
        if (!opsModal.inst) return;
        const seq = ++opsSnapSeq;
        const targetId = opsModal.inst.id;
        opsModal.loadingSnaps = true;
        try {
          const res = await API.postJSON('list_instance_snapshots', { accountId: targetId });
          if (seq !== opsSnapSeq || !opsModal.open || opsModal.instId !== targetId) return;
          opsModal.disks = res.disks || [];
          opsModal.snapshots = res.snapshots || [];
          if (!opsModal.disks.some((d) => d.diskId === opsModal.snap.diskId)) {
            opsModal.snap.diskId = opsModal.disks[0]?.diskId || '';
          }
        } catch (err) {
          if (seq === opsSnapSeq && opsModal.open && opsModal.instId === targetId) {
            notifyToast(err.message, 'error');
          }
        } finally {
          if (seq === opsSnapSeq) opsModal.loadingSnaps = false;
        }
      };
      const createTempSnapshotNow = async () => {
        if (!opsModal.inst) return;
        opsModal.busy = true;
        try {
          const res = await API.postJSON('create_temp_snapshot', {
            accountId: opsModal.inst.id,
            diskId: opsModal.snap.diskId,
            snapshotName: opsModal.snap.snapshotName,
            retentionDays: Number(opsModal.snap.retentionDays) || 3
          });
          notifyToast(res.message || '临时自动销毁快照已创建', 'success');
          opsModal.snap.snapshotName = '';
          await loadOpsSnapshots();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          opsModal.busy = false;
        }
      };
      const rollbackSnapshotNow = async (sn) => {
        if (!opsModal.inst || !sn) return;
        const ok = await askConfirm({
          title: '确认回滚云盘快照',
          message: `确定将云盘 ${sn.sourceDiskId} 回滚至快照 ${sn.snapshotId}？回滚期间云盘当前数据将被覆盖（要求实例已停机）。`,
          confirmText: '确认回滚',
          danger: true
        });
        if (!ok.ok) return;
        opsModal.busy = true;
        try {
          const res = await API.postJSON('reset_disk_snapshot', { accountId: opsModal.inst.id, diskId: sn.sourceDiskId, snapshotId: sn.snapshotId });
          notifyToast(res.message || '回滚任务已提交', 'success');
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          opsModal.busy = false;
        }
      };
      const submitReplaceOS = async () => {
        if (!opsModal.inst) return;
        opsModal.busy = true;
        try {
          const res = await API.postJSON('replace_system_disk', {
            accountId: opsModal.inst.id,
            osKey: opsModal.reinstall.osKey,
            password: opsModal.reinstall.password,
            systemDiskSize: Number(opsModal.reinstall.systemDiskSize) || 0,
            confirmInstanceId: opsModal.reinstall.confirmInstanceId
          });
          notifyToast(res.message || '重装系统已提交', 'success', 6000);
          opsModal.reinstall.confirmInstanceId = '';
          opsModal.reinstall.password = '';
          await fetchStatusData();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          opsModal.busy = false;
        }
      };

      v4 = window.ECSV4Features.setup({
        API,
        Vue: window.Vue,
        loggedIn,
        privacy,
        config,
        instances,
        opsModal,
        opsModalInst,
        notifyToast,
        askConfirm,
        fetchConfig,
        fetchStatusData,
        fetchOverviewCharts,
        regionName,
        siteDefaultCurrency,
        copyText
      });

      const caModal = reactive({ open: false, inst: null, loading: false, running: '', status: null, output: null, error: '' });
      let caSeq = 0;
      watch(() => caModal.open, (v) => {
        if (!v) {
          caSeq++;
          caExecSeq++;
          caModal.loading = false;
          caModal.running = '';
        }
      });
      const openCAModal = async (inst) => {
        if (!inst) return;
        const seq = ++caSeq;
        const targetId = inst.id;
        caModal.inst = inst;
        caModal.output = null;
        caModal.status = null;
        caModal.error = '';
        caModal.open = true;
        caModal.loading = true;
        try {
          const res = await API.postJSON('cloud_assistant_status', { accountId: targetId });
          if (seq !== caSeq || !caModal.open || caModal.inst?.id !== targetId) return;
          caModal.status = res;
        } catch (err) {
          if (seq === caSeq && caModal.open && caModal.inst?.id === targetId) {
            caModal.error = err.message || '无法查询云助手 Agent 状态';
            notifyToast(caModal.error, 'error');
          }
        } finally {
          if (seq === caSeq) caModal.loading = false;
        }
      };
      const runCATemplate = async (template) => {
        if (!caModal.inst || !loggedIn.value) return;
        const seq = ++caExecSeq;
        const targetId = caModal.inst.id;
        caModal.running = template;
        caModal.output = null;
        try {
          const res = await API.postJSON('cloud_assistant_exec', { accountId: targetId, template });
          if (seq !== caExecSeq || !loggedIn.value || !caModal.open || caModal.inst?.id !== targetId) return;
          caModal.output = res;
          notifyToast(`云助手「${res.label || template}」已执行完成`, 'success');
          if (template === 'install_probe' || template === 'uninstall_probe') {
            await fetchStatusData();
          }
        } catch (err) {
          if (seq === caExecSeq && loggedIn.value && caModal.open && caModal.inst?.id === targetId) notifyToast(err.message, 'error');
        } finally {
          if (seq === caExecSeq) caModal.running = '';
        }
      };

      const priceQuote = reactive({ loading: false, data: null, error: '' });
      const spotRadar = reactive({ loading: false, items: [], error: '' });
      const createQuoteIdentity = () => {
        const f = createModal.form;
        return `${f.accountGroupKey}|${f.regionId}|${f.zoneId}|${f.instanceType}|${f.systemDiskCategory}|${f.systemDiskSize}|${f.internetMaxBandwidthOut}|${f.publicIpMode}|${f.spotStrategy}|${f.spotDuration}`;
      };
      const fetchCreatePriceQuote = async () => {
        if (!loggedIn.value || !createModal.open) return;
        const seq = ++priceQuoteSeq;
        const snap = createQuoteIdentity();
        priceQuote.loading = true;
        priceQuote.error = '';
        try {
          const f = createModal.form;
          const res = await API.postJSON('estimate_ecs_price', {
            accountGroupKey: f.accountGroupKey,
            regionId: f.regionId || '',
            zoneId: f.zoneId || '',
            instanceType: f.instanceType,
            systemDiskCategory: f.systemDiskCategory,
            systemDiskSize: f.systemDiskSize,
            internetMaxBandwidthOut: f.internetMaxBandwidthOut,
            spotStrategy: f.spotStrategy,
            spotDuration: f.spotDuration
          });
          if (seq !== priceQuoteSeq || !loggedIn.value || !createModal.open || createQuoteIdentity() !== snap) return;
          priceQuote.data = res.data || null;
        } catch (err) {
          if (seq === priceQuoteSeq && loggedIn.value && createModal.open && createQuoteIdentity() === snap) {
            priceQuote.error = err.message;
          }
        } finally {
          if (seq === priceQuoteSeq) priceQuote.loading = false;
        }
      };
      const fetchSpotPriceRadar = async (fromSpotModal = false) => {
        if (!loggedIn.value) return;
        const modalOpen = () => (fromSpotModal ? spotModal.open : createModal.open);
        if (!modalOpen()) return;
        const seq = ++spotRadarSeq;
        const f = fromSpotModal ? spotModal.form : createModal.form;
        const groupKey = fromSpotModal ? (f.groupKey || config.value.Accounts[0]?.groupKey || '') : f.accountGroupKey;
        const snap = `${fromSpotModal ? 'spot' : 'create'}|${groupKey}|${f.regionId || ''}|${f.instanceType}|${f.osKey}|${f.spotDuration}`;
        spotRadar.loading = true;
        spotRadar.error = '';
        spotRadar.items = [];
        try {
          const res = await API.postJSON('get_spot_price_radar', {
            accountGroupKey: groupKey,
            regionId: f.regionId || '',
            instanceType: f.instanceType,
            osKey: f.osKey,
            spotDuration: f.spotDuration
          });
          const curF = fromSpotModal ? spotModal.form : createModal.form;
          const curGroup = fromSpotModal ? (curF.groupKey || config.value.Accounts[0]?.groupKey || '') : curF.accountGroupKey;
          const curSnap = `${fromSpotModal ? 'spot' : 'create'}|${curGroup}|${curF.regionId || ''}|${curF.instanceType}|${curF.osKey}|${curF.spotDuration}`;
          if (seq !== spotRadarSeq || !loggedIn.value || !modalOpen() || curSnap !== snap) return;
          spotRadar.items = res.data || [];
          if (!spotRadar.items.length) spotRadar.error = '当前规格在所选地域暂无抢占式历史成交报价';
        } catch (err) {
          if (seq === spotRadarSeq && loggedIn.value && modalOpen()) {
            spotRadar.error = err.message || '抢占价雷达查询失败';
            notifyToast(spotRadar.error, 'error');
          }
        } finally {
          if (seq === spotRadarSeq) spotRadar.loading = false;
        }
      };

      const accountAssets = reactive({ loading: false, loaded: false, groups: [], prepaidEcs: [], error: '' });
      const loadAccountAssets = async (refresh = false) => {
        if (!loggedIn.value) return;
        const seq = ++accountAssetsSeq;
        accountAssets.loading = true;
        accountAssets.error = '';
        try {
          const res = await API.postJSON('get_account_assets', { refresh });
          if (seq !== accountAssetsSeq || !loggedIn.value) return;
          accountAssets.groups = res.groups || [];
          accountAssets.prepaidEcs = res.prepaidEcs || [];
          accountAssets.loaded = true;
        } catch (err) {
          if (seq === accountAssetsSeq && loggedIn.value) accountAssets.error = err.message;
        } finally {
          if (seq === accountAssetsSeq) accountAssets.loading = false;
        }
      };

      const batchAudit = reactive({ goal:'readonly', open: false, running: false, passed: 0, total: 0, results: [] });
      watch(() => batchAudit.open, (v) => {
        if (!v) {
          batchAuditSeq++;
          batchAudit.running = false;
        }
      });
      const runBatchAccountTest = async () => {
        if (!loggedIn.value) return;
        const seq = ++batchAuditSeq;
        batchAudit.open = true;
        batchAudit.running = true;
        batchAudit.results = [];
        try {
          const res = await API.postJSON('batch_test_accounts', {goal:batchAudit.goal});
          if (seq !== batchAuditSeq || !loggedIn.value || !batchAudit.open) return;
          batchAudit.passed = res.passed || 0;
          batchAudit.total = res.total || 0;
          batchAudit.results = res.results || [];
        } catch (err) {
          if (seq === batchAuditSeq && loggedIn.value && batchAudit.open) notifyToast(err.message, 'error');
        } finally {
          if (seq === batchAuditSeq) batchAudit.running = false;
        }
      };

      const budgetSim = reactive({ open: false, loading: false, title: '', data: null, error: '' });
      watch(() => budgetSim.open, (v) => {
        if (!v) {
          budgetSimSeq++;
          budgetSim.loading = false;
        }
      });
      const runBudgetSimulation = async (rgOrDraft) => {
        if (!loggedIn.value) return;
        const seq = ++budgetSimSeq;
        budgetSim.open = true;
        budgetSim.loading = true;
        budgetSim.data = null;
        budgetSim.error = '';
        budgetSim.title = rgOrDraft?.name || '预算接力推演';
        try {
          const payload = rgOrDraft?.id
            ? { id: rgOrDraft.id }
            : {
                memberIds: wizardModal.form.memberIds,
                budgetLimit: wizardModal.form.mode === 'composite' ? wizardModal.form.triggerBudgetLimit : wizardModal.form.budgetLimit,
                budgetCurrency: wizardModal.form.budgetCurrency || resolvedWizardCurrency.value
              };
          const res = await API.postJSON('simulate_budget_rotation', payload);
          if (seq !== budgetSimSeq || !loggedIn.value || !budgetSim.open) return;
          budgetSim.data = res.data || null;
        } catch (err) {
          if (seq === budgetSimSeq && loggedIn.value && budgetSim.open) budgetSim.error = err.message;
        } finally {
          if (seq === budgetSimSeq) budgetSim.loading = false;
        }
      };

      const dnsVerifyMap = reactive({});
      const verifyOneDNSRecord = async (rec) => {
        if (!rec?.id) return;
        dnsVerifyMap[rec.id] = { busy: true };
        try {
          const res = await API.postJSON('verify_dns_record', { id: rec.id });
          dnsVerifyMap[rec.id] = { busy: false, ...res.data };
        } catch (err) {
          dnsVerifyMap[rec.id] = { busy: false, error: err.message };
        }
      };
      const createBackup = async () => {
        if ((backupState.exportPassword || '').length < 8) {
          notifyToast('备份加密密码至少需要 8 个字符', 'warning'); return;
        }
        backupState.busy = true;
        try {
          const payload = { password: backupState.exportPassword };
          if (config.value.password_login_enabled !== false && backupCurrentPassword.value) {
            payload.current_password = backupCurrentPassword.value;
          }
          const res = await API.request('index.php?action=create_backup', {
            method: 'POST',
            body: JSON.stringify(payload)
          });
          if (!res.ok) {
            const err = await res.json().catch(() => ({}));
            throw new Error(err.error || '备份导出失败');
          }
          const blob = await res.blob();
          const cd = res.headers.get('Content-Disposition') || '';
          const m = cd.match(/filename="?([^"]+)"?/);
          const filename = m ? m[1] : `ecs-controller-backup-${Date.now()}.ecsbkp`;
          const a = document.createElement('a');
          a.href = URL.createObjectURL(blob);
          a.download = filename;
          a.click();
          setTimeout(() => URL.revokeObjectURL(a.href), 15000);
          backupState.exportPassword = '';
          backupCurrentPassword.value = '';
          notifyToast('加密备份文件已导出', 'success');
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          backupState.busy = false;
        }
      };

      const restoreBackup = async () => {
        if (!backupState.restoreFile) { notifyToast('请先选择 .ecsbkp 备份文件', 'warning'); return; }
        if ((backupState.restorePassword || '').length < 8) { notifyToast('请输入备份密码（至少 8 位）', 'warning'); return; }
        const ok = await askConfirm({
          title: '确认覆盖恢复备份',
          message: '恢复将覆盖当前全部账号、编排组、探针、设置与历史流量数据（跨机器恢复会自动重新加密凭据），完成后需使用备份中的管理员凭据重新登录。',
          confirmText: '确认恢复',
          danger: true
        });
        if (!ok.ok) return;
        backupState.busy = true;
        try {
          const fd = new FormData();
          fd.append('backup', backupState.restoreFile);
          fd.append('password', backupState.restorePassword);
          if (config.value.password_login_enabled !== false && backupCurrentPassword.value) {
            fd.append('current_password', backupCurrentPassword.value);
          }
          if (backupState.preview?.archiveSha256) {
            fd.append('expectedSha256', backupState.preview.archiveSha256);
          }
          const res = await API.postForm('restore_backup', fd);
          backupState.restorePassword = '';
          backupCurrentPassword.value = '';
          backupState.restoreFile = null;
          backupState.preview = null;
          notifyToast(res.message || '恢复成功，请重新登录', 'success', 6000);
          handleLogoutLocal();
          await refreshAuthCapabilities();
        } catch (err) {
          notifyToast(err.message, 'error');
        } finally {
          backupState.busy = false;
        }
      };

      const closeAllModals = () => {
        bwModal.open = false;
        releaseModal.open = false;
        closeProbeModal();
        sgSeq++;
        sgModal.open = false;
        sgModal.loading = false;
        opsSnapSeq++;
        opsModal.open = false;
        opsModal.loadingSnaps = false;
        caSeq++;
        caExecSeq++;
        caModal.open = false;
        caModal.loading = false;
        caModal.running = '';
        batchAuditSeq++;
        batchAudit.open = false;
        batchAudit.running = false;
        budgetSimSeq++;
        budgetSim.open = false;
        budgetSim.loading = false;
        labelModal.open = false;
        batchLabelModal.open = false;
        accountLabelModal.open = false;
        closeEipModal();
        keepaliveModal.open = false;
        closeCreateModal();
        spotModal.open = false;
        rotationModal.open = false;
        wizardPreflightSeq++;
        wizardModal.open = false;
        wizardModal.preflighting = false;
        wizardModal.testingBss = false;
        selectedInstanceIds.value = [];
        accountModal.open = false;
        closeBillingDetails();
        if (confirmDialog.open || confirmDialog.resolver) resolveConfirm(false);
        else confirmDialog.open = false;
        closeInstanceDrawer();
        v4?.closeV4Modals();
        closePalette();
      };

      // --- Watchers & Lifecycle ---
      watch(activeTab, async (tab) => {
        menuAccount.value=-1;
        try { if (VALID_TABS.has(tab)) sessionStore.setItem('ecs_active_tab', tab); } catch (_) {}
        if (window.scrollY > 0) window.scrollTo(0,0);
        const stageEl = document.querySelector('.deck-stage');
        if (stageEl && stageEl.scrollTop > 0) stageEl.scrollTo(0,0);
        toasts.value=toasts.value.filter(t=>t.type==='error');
        mobileMenuOpen.value = false;
        if (tab === 'logs') {
          if(privacy.value)logController.state.search='';
          if(loggedIn.value)logController.start();
        } else {
          logController.stop();
        }
        if(!loggedIn.value)return;
        if(tab==='accounts'){
          await Promise.all([fetchConfig(true),fetchOverviewCharts()]).catch(e=>{readError.value=e.message});
          v4?.loadCDTDiagnostics(false).catch(() => {});
        }
        if (tab === 'dashboard' || tab==='instances') {
          await fetchOverviewCharts().catch(e=>{readError.value=e.message});
          if (tab === 'instances') v4?.loadSWASInstances().catch(() => {});
          nextTick(() => renderDashboardCharts());
        } else if (tab === 'rotation') {
          await Promise.allSettled([fetchRotationGroups(), fetchSpotTemplates(), fetchKeepalives(), fetchDNSRecords()]);
          v4?.loadStockWatches().catch(() => {});
        } else if (tab === 'settings') {
          if (settingsSubTab.value === 'ddns') await Promise.allSettled([fetchDNSRecords(), fetchRotationGroups()]);
          if (settingsSubTab.value === 'apikeys') await fetchAPIKeys().catch(() => {});
          if (settingsSubTab.value === 'security') await Promise.allSettled([fetchSessions(), fetchPasskeys()]);
        } else if (tab === 'about' && (!versionInfo.deployment || versionInfo.version === 'dev')) {
          await fetchVersionInfo({ remote: true, silent: true }).catch(() => {});
        }
      });

      watch(settingsSubTab, async (sub) => {
        try { if (VALID_SETTINGS_TABS.has(sub)) sessionStore.setItem('ecs_settings_sub_tab', sub); } catch (_) {}
        if (!loggedIn.value) return;
        if (sub === 'ddns') await Promise.allSettled([fetchDNSRecords(), fetchRotationGroups()]);
        if (sub === 'apikeys') await fetchAPIKeys().catch(() => {});
        if (sub === 'security') await Promise.allSettled([fetchSessions(), fetchPasskeys()]);
      });

      watch(monitor.eventPins,()=>nextTick(renderDashboardCharts));
      watch(poolKey,()=>{
        Object.assign(overviewCharts,{history_24h:[],history_30d:[],events:[]});
        if(loggedIn.value)fetchOverviewCharts().catch(e=>{readError.value=e.message}) });
      watch(dashboardChartRange, () => nextTick(() => renderDashboardCharts()));
      for(const el of [trendChartEl,drawerChartEl])watch(el,(next,prev)=>{if(prev&&prev!==next)Charts.dispose(prev)});
      watch([booting, loggedIn, initialDataLoaded, trendChartEl], () => {
        if (!booting.value && loggedIn.value && initialDataLoaded.value && activeTab.value === 'dashboard') {
          nextTick(() => renderDashboardCharts());
        }
      });
      watch(() => overviewCharts.account_bars.length, () => {
        if (!booting.value && loggedIn.value && activeTab.value === 'dashboard') {
          nextTick(() => renderDashboardCharts());
        }
      });
      watch(drawerChartRange, () => nextTick(() => renderDrawerChart()));
      watch([isDark, uiStyle, allowMotion], () => nextTick(() => {
        renderDashboardCharts();
        renderDrawerChart();
      }));

      const handleMediaTheme = (e) => {
        systemDark.value = e.matches;
        if (themeMode.value === 'system') applyTheme();
      };

      const handleVisibility = () => {
        if (!document.hidden) {
          nowTick.value = Math.floor(Date.now() / 1000);
          if (loggedIn.value) reloadView(false);
        }
      };

      const handleGlobalKeydown = (e) => {
        if (e.defaultPrevented || e.isComposing) return;
        const layer = activeLayer();
        if (e.key === 'Tab' && layer) return containTab(e, layer.panel);
        if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
          if (loggedIn.value) {
            e.preventDefault();
            if (layer && !layer.el.classList.contains('palette-scrim')) return;
            styleMenuOpen.value = false;
            if(privacy.value){
              if(!window.confirm('快捷搜索会显示账号和 IP，退出打码模式？'))return;
              togglePrivacy();
            }
            paletteOpen.value ? closePalette() : openPalette();
          }
          return;
        }
        if (e.key === 'Escape') {
          if (layer) {
            e.preventDefault();
            if (createModal.busy && layer.el.classList.contains('create-scrim')) return;
            // Use the same close path as an outside click, including cleanup.
            layer.el.click();
            return;
          }
          menuAccount.value=-1;
          openMenuId.value = null;
          if (styleMenuOpen.value) {
            styleMenuOpen.value = false;
            document.querySelector('.style-trigger')?.focus({ preventScroll:true });
          }
        }
      };

      const handleDocumentClick = (e) => {
        if(!e.target.closest?.('.book-actions'))menuAccount.value=-1;
        if (styleMenuOpen.value && !e.target.closest?.('.style-switcher-wrap')) {
          styleMenuOpen.value = false;
        }
        if (openMenuId.value != null && !e.target.closest?.('.menu-anchor')) {
          openMenuId.value = null;
        }
      };

      let clockTickTimer = null;
      let unauthVerifyPromise = null;
      const verifyUnauthorizedAndLogout = () => {
        if (!loggedIn.value || unauthVerifyPromise) return;
        unauthVerifyPromise = API.getJSON('check_login', {}, { skipAuthHook: true })
          .then((auth) => {
            if (auth && auth.csrf_token) API.setCsrfToken(auth.csrf_token);
            if (auth && auth.logged_in === false && loggedIn.value) {
              handleLogoutLocal();
              notifyToast('登录会话已过期，请重新登录', 'warning');
            }
          })
          .catch(() => {})
          .finally(() => { unauthVerifyPromise = null; });
      };
      const refreshAuthCapabilities = async () => {
        const init = await API.getJSON('check_init', {}, { skipAuthHook: true });
        initialized.value = !!init.initialized;
        passwordLoginEnabled.value = init.password_login_enabled !== false;
        passkeyEnabled.value = !!init.passkey_enabled;
        if (init.brand) {
          brand.name = init.brand.name || 'ECS 控制台';
          brand.logo_url = init.brand.logo_url || '';
          if (init.brand.logo_preset && logos.some(l => l.id === init.brand.logo_preset)) {
            brand.logo_preset = init.brand.logo_preset;
            logoChoice.value = init.brand.logo_preset;
          }
          persistBrandCache(brand);
        }
        return init;
      };

      const runBootCheck = async () => {
        bootError.value = '';
        booting.value = true;
        try {
          const [init, auth] = await Promise.all([
            refreshAuthCapabilities(),
            API.getJSON('check_login', {}, { skipAuthHook: true })
          ]);
          if (auth && auth.csrf_token) API.setCsrfToken(auth.csrf_token);
          if (init.initialized && auth && auth.logged_in) {
            setAuthHint(true);
            loggedIn.value = true;
            booting.value = false;
            await loadAllAuthenticatedData();
          } else {
            setAuthHint(false);
            loggedIn.value = false;
            initialDataLoaded.value = false;
            booting.value = false;
          }
        } catch (err) {
          bootError.value = err?.message || '网络连接异常，请检查服务是否正常运行';
          booting.value = false;
        } finally {
          nextTick(() => renderDashboardCharts());
        }
      };

      onMounted(async () => {
        clockTickTimer = setInterval(() => { if (!document.hidden) nowTick.value = Math.floor(Date.now() / 1000); }, 15000);
        reducedMedia.addEventListener?.("change",reducedChanged);
        applyTheme();
        colorSchemeMedia?.addEventListener?.('change', handleMediaTheme);
        document.addEventListener('visibilitychange', handleVisibility);
        document.addEventListener('keydown', handleGlobalKeydown);
        document.addEventListener('click', handleDocumentClick);
        API.setUnauthorizedHandler(verifyUnauthorizedAndLogout);

        await runBootCheck();
      });

      onBeforeUnmount(() => {
        clearInterval(clockTickTimer);

        stopEipPoll();
        reducedMedia.removeEventListener?.("change",reducedChanged);
        stopPolling();
        logController.dispose();
        Charts.dispose(trendChartEl.value);
        Charts.dispose(drawerChartEl.value);
        colorSchemeMedia?.removeEventListener?.('change', handleMediaTheme);
        document.removeEventListener('visibilitychange', handleVisibility);
        document.removeEventListener('keydown', handleGlobalKeydown);
        document.removeEventListener('click', handleDocumentClick);
      });

      const currentOrigin = window.location.origin;
      watch(() => v4.ramPolicyModal.policyJson, () => { copyTick++; copyPhase.value = ''; });
      const prometheusScrapeConfig = computed(() => v4.buildPrometheusScrapeConfig(currentOrigin, newKeyForm.createdRawKey || ''));
      const {
        RAM_POLICY_MODULES, SWAS_FIREWALL_PROTOCOLS, DNS_RECORD_TYPES,
        orphanKindMeta, canCleanupOrphanItem, swasUsagePercent, formatSwasSpec,
        cdtDiag, loadCDTDiagnostics, openCDTServiceForOwner,
        instancesSubView, setInstancesSubView, swasState, swasGuardDraft, swasAccountOptions,
        loadSWASInstances, syncSWASInstancesNow, controlSWASInstance, saveSWASGuard, resetSwasDraft,
        swasFwModal, openSWASFirewallModal, closeSWASFirewallModal, loadSWASFirewallRules, addSWASFirewallRule, deleteSWASFirewallRule,
        opsV4, clearCreatedPrivateKey, loadOpsDisks, onSelectResizeDisk, submitModifyInstanceSpec, selectedDisk, submitResizeInstanceDisk,
        loadOpsKeyPairs, createKeyPairNow, downloadCreatedPrivateKey, importKeyPairNow, attachKeyPairNow, detachKeyPairNow,
        loadOpsSelfImages, createCustomImageNow, toggleCopyCustomImage, submitCopyCustomImage, deleteCustomImageNow,
        saveAccountV4PolicyNow,
        stockWatches, stockWatchModal, stockWatchCurrency, loadStockWatches, openStockWatchModal, onStockWatchAccountChange, saveStockWatchNow, checkStockWatchNow, deleteStockWatchNow,
        ramPolicyModal, openRAMPolicyModal, toggleRAMPolicyModule, selectRAMPolicyPreset, generateRAMPolicyNow,
        ramAuditModal, openRAMAuditModal, runRAMAuditNow, jumpToRAMPolicyForAudit,
        batchImportModal, openBatchImportModal, fillBatchImportTemplate, submitBatchImport,
        diagnosticsExporting, exportDiagnosticsBundle
      } = v4;

      return {
        ...extra, ...monitor, selectPool:monitor.selectPool, copyPhase,copyPolicy,
        setHour:(hour,id)=>{const p=rotationModal.form.plan;if(p.hours.length!==24)p.hours=Array(24).fill(0);p.hours[hour]=Number(id)},
        // constants
        REGIONS, OS_OPTIONS, INSTANCE_TYPES, WEEKDAYS, WEBHOOK_PRESETS, COLOR_TAGS, QUICK_TAG_PRESETS, currentOrigin,
        themeMode, isDark, setTheme, cycleTheme, themeText, uiStyle, setUiStyle, styleMenuOpen, themeList, currentThemeMeta, motion, allowMotion, nav, privacy, togglePrivacy, showBrand, displayedLogo, logoChoice, logos, logo, bandwidth, poolIndex, rowPool, shortcutKey, pageTitle,
        readError,backupStatus,activity,pools,poolKey,summary,displayUsedGb,multiPool,protectionLabel,poolProtection,gb,issue,regionName,meterState,poolWarning,poolWarnings,poolWarningSummary,
        trafficSourceLabel,trafficSourceShort,protectionGradeMeta,formatBurnMinutes,formatHumanDurationMinutes,formatCooldownSeconds,formatBurstRate,formatRuntimeHours,isInternationalSite,bandwidthBurstPreview,overviewTrafficCertainty,fleetProtectionAudit,
        alertList,visibleInstances,groupedVisibleInstances,sparkline,lastSample,costLabel,trendPoints,
        privateText,protectedLabel,safeLog,accountTotal,protectedName,protectClick,localGif,gifSelected,useGif,selectPortrait,importLogoGif,removeLogoGif,savedThreshold,savedAction,savedBillingEnabled,openInstanceLogs,
        colorTagHex,colorTagLabel,accountGroupColor,accountIndexOf,instDisplayName,instAccountLabel,instAccountSite,instAccountColor,instOptionLabel,
        reloadView,tasks,showTasks,resumeTask,revealTask,sim,simulate,uploadBackup,toggleDay,recommended,recommendQuota,discover,
        // auth
        booting, bootError, hadAuthHint, initialDataLoaded, runBootCheck, initialized, loggedIn, passwordLoginEnabled, passkeyEnabled, passkeySupported,
        brand, loginPassword, loginBusy, loginError, setupForm,
        submitSetup, submitPasswordLogin, loginWithPasskey, registerPasskey, doLogout,
        // chrome
        activeTab, settingsSubTab, mobileMenuOpen, menuAccount, toasts, visibleToasts, notifyToast, dismissToast,
        confirmDialog, resolveConfirm,
        // core data
        config, settingsDirty, instances, filteredInstances, allInstanceTags, accountFilterOptions, systemLastRun, syncInterval, syncingAll, versionInfo,
        releaseModal, hasNewContainerRelease, showReleaseBanner, activeUpgradeOption, refreshReleaseNow, onReleaseRedDotClick, dismissReleaseBanner,
        scopeInstances,runningCount, stoppedCount, spotCount, onlineProbeCount, configuredProbeCount, softBreakerCount,
        billingSummary, instanceSearch, instanceFilter, instanceOwnerFilter, instanceAccountFilter, instanceAccountFilterIdx, instanceTagFilter, instanceGroupByAccount, toggleGroupByAccount, jumpToAccountInstances, clearInstanceFilters, hasActiveInstanceFilters, instanceViewMode, setInstanceViewMode, canDragInstances, draggingInstId, onInstanceDragStart, onInstanceDrop, busyIds, openMenuId, toggleActionMenu, closeActionMenu,
        drawerOpen, drawerInst, drawerChartRange, drawerChartEl, drawerHistoryLoading, openInstanceDrawer, closeInstanceDrawer,
        paletteOpen, paletteQuery, paletteInputEl, openPalette, closePalette, paletteMatchedInstances, paletteActions, runPaletteAction,
        // charts
        overviewCharts, dashboardChartRange, trendChartEl,
        // extra data
        rotationGroups, rotationSubView, keepaliveRules, dnsRecords, spotTemplates, apiKeys, sessions, nowTick,
        // logs
        logController, LogView,
        // formatting & helpers
        formatGB, formatPct, formatRate, formatTime, formatCountdown, formatDutyDuration, isFiniteMoney, formatCurrencyValue, formatCurrencyWithCode, formatCnyApprox, formatUsdApproxFromCny, effectiveUsdRate, refreshingFxRate, refreshFxRateNow, formatBillingAmount, billingCurrencySuffix, billingFooterCurrencyNote, formatMoneyPrecise,
        statusText, statusBadgeClass, softBreakerLabel, thresholdActionLabel, rotationModeLabel, ddnsConfigured, goConfigureDDNS, ownerBadgeText, ownerBadgeClass, healthStateLabel, healthStateClass, copyText,
        // instance actions & F5 batch & quick labeling
        syncAllInstances, runMonitorNow, updatePreferredStopMode, refreshInstance, controlInstance, rebootInstance, replaceInstanceIP, startFreshEipReplace,
        openVnc, recoverSoftBreaker, releaseInstance,
        selectedInstanceIds, allVisibleSelected, batchBusy, batchFailures, clearBatchFailures, toggleSelectInstance, toggleSelectAllVisible, clearInstanceSelection, runBatchAction, exportSSHConfig, exportInstancesCSV,
        labelModal, openLabelModal, addLabelTagsFromInput, toggleLabelPresetTag, removeLabelTag, saveInstanceLabel,
        batchLabelModal, openBatchLabelModal, addBatchTagsFromInput, toggleBatchPresetTag, removeBatchTag, saveBatchLabel,
        accountLabelModal, openAccountLabelModal, saveAccountGroupLabel,
        // modals & wizard & F1/F3/F4/F6
        bwModal, openBandwidthModal, openBatchBandwidthModal, saveBandwidth, restoreThrottledBandwidth, unlockTrafficBlock,
        probeModal, openProbeModal, closeProbeModal, generateProbeToken, saveProbeSettings, removeProbe,
        eipModal, eipModalInst, closeEipModal, refreshEipPreview, submitEipReplace, retryFailedEip, rollbackRetainedEip, releaseRetainedEip, isTerminalEipState, eipStateLabel,
        keepaliveModal, openKeepaliveModal, onKeepaliveAccountChange, saveKeepaliveModal, toggleKeepaliveEnabled, removeKeepaliveRule,
        dnsForm, dnsTestState, testDNSConnection, draggingDnsId, formatDnsTargetValue, editDNSRecord, cancelEditDNSRecord, saveDNSRecordForm, quickBindDNSRecord, syncOneDNSRecord, syncAllDNSRecordsNow, removeDNSRecord, onDnsDragStart, onDnsDrop,
        createModal, createModalCurrency, openCreateModal, onCreateAccountChange, selectSpotRadarZone, fetchCreateDiskOptions, previewCreateECS, submitCreateECS, closeCreateModal,
        spotModal, spotModalCurrency, openSpotModalForInstance, editSpotTemplate, onSpotOsChange, saveSpotTemplate, deleteSpotTemplate, triggerSpotRebuild,
        rotationModal, siteDefaultCurrency, rotationGroupCurrency, resolvedRotationCurrency, draggingRotMemberIdx, openRotationModal, toggleRotationMember, moveRotationMember, onRotMemberDrop, equalSplitShiftHours, equalSplitShiftDays, shiftSchedulePreview, rotationTimelineSegments, saveRotationGroup, switchRotationNow, probeRotationHealthNow, deleteRotationGroup,
        setCompositeDurationPreset, setWizardDurationPreset, onDurationUnitSwitch, compositeRuleSummary, wizardCompositeRuleSummary,
        WIZARD_SCENARIOS, wizardModal, wizardSelectableInstances, resolvedWizardCurrency, openRotationWizard, selectWizardScenario, toggleWizardMember, runWizardPreflight, wizardCoverageEstimate, wizardNextStep, copyBssRamPolicy, submitRotationWizard,
        refreshingBilling, refreshAllBilling, orphanAudit, scanOrphanResources, cleanupOrphanItem,
        accountModal, openAccountModal, isWeekdaySelected, toggleWeekday, runAccountPermissionTest, saveAccountModal, deleteAccountGroup, syncAccountGroup, restoreScheduleBlock,
        billingModal, billingModalAcc, openBillingDetails, closeBillingDetails, billingGroupedDays, describeBillingItem,
        // settings & keys & sessions & passkeys & backup
        savingSettings, saveSystemSettings, testingChannel, testNotification, insertWebhookVar, onWebhookPresetChange,
        newKeyForm, createAPIKey, revokeAPIKey, revokeSession, revokeOtherSessions,
        passkeys, passkeyBusy, newPasskeyName, editingPasskeyId, editingPasskeyName, fetchPasskeys, startRenamePasskey, saveRenamePasskey, deletePasskey,
        uploadLogoFile, backupCurrentPassword, backupState, previewBackupFile, createBackup, restoreBackup,
        // v3 features
        drawerMetrics, loadInstanceMetrics, calibrateProbeNow,
        sgModal, openSGModal, loadSGRules, addSGRule, revokeSGRule,
        opsModal, opsModalInst, openOpsModal, saveInstanceAttr, saveAutoRelease, loadOpsSnapshots, createTempSnapshotNow, rollbackSnapshotNow, submitReplaceOS,
        caModal, openCAModal, runCATemplate,
        priceQuote, spotRadar, fetchCreatePriceQuote, fetchSpotPriceRadar,
        accountAssets, loadAccountAssets, batchAudit, runBatchAccountTest,
        budgetSim, runBudgetSimulation, dnsVerifyMap, verifyOneDNSRecord,
        // v4 features
        RAM_POLICY_MODULES, SWAS_FIREWALL_PROTOCOLS, DNS_RECORD_TYPES, prometheusScrapeConfig,
        orphanKindMeta, canCleanupOrphanItem, swasUsagePercent, formatSwasSpec,
        cdtDiag, loadCDTDiagnostics, openCDTServiceForOwner,
        instancesSubView, setInstancesSubView, swasState, swasGuardDraft, swasAccountOptions,
        loadSWASInstances, syncSWASInstancesNow, controlSWASInstance, saveSWASGuard, resetSwasDraft,
        swasFwModal, openSWASFirewallModal, closeSWASFirewallModal, loadSWASFirewallRules, addSWASFirewallRule, deleteSWASFirewallRule,
        opsV4, clearCreatedPrivateKey, loadOpsDisks, onSelectResizeDisk, submitModifyInstanceSpec, selectedDisk, submitResizeInstanceDisk,
        loadOpsKeyPairs, createKeyPairNow, downloadCreatedPrivateKey, importKeyPairNow, attachKeyPairNow, detachKeyPairNow,
        loadOpsSelfImages, createCustomImageNow, toggleCopyCustomImage, submitCopyCustomImage, deleteCustomImageNow,
        saveAccountV4PolicyNow,
        stockWatches, stockWatchModal, stockWatchCurrency, loadStockWatches, openStockWatchModal, onStockWatchAccountChange, saveStockWatchNow, checkStockWatchNow, deleteStockWatchNow,
        ramPolicyModal, openRAMPolicyModal, toggleRAMPolicyModule, selectRAMPolicyPreset, generateRAMPolicyNow,
        ramAuditModal, openRAMAuditModal, runRAMAuditNow, jumpToRAMPolicyForAudit,
        batchImportModal, openBatchImportModal, fillBatchImportTemplate, submitBatchImport,
        diagnosticsExporting, exportDiagnosticsBundle
      };
    }
  });

  app.component('sticker',window.ECSSticker);
  app.directive('layer', dialogLayer);
  app.directive('swipe-handle', window.ECSOverview.swipe);
  if (window.ECSThemes?.NavIconComponent) {
    app.component('theme-scene', window.ECSThemes.Scene);
    app.component('theme-nav-icon', window.ECSThemes.NavIconComponent);
  }
  app.component('mosaic',{
    props:{seed:{type:Number,default:0},label:{type:String,default:'内容已打码'}},
    render(){
      const h=window.Vue.h;
      return h('span',{class:'mosaic',role:'img','aria-label':this.label,
        style:window.ECSDashboard.sandStyle(this.seed)});
    }
  });
  let lastErrMsg = '', lastErrAt = 0;
  app.config.errorHandler=(error,vm)=>{
    console.error(error);
    const msg = error?.message || '操作失败，请重试';
    const now = Date.now();
    if (msg === lastErrMsg && now - lastErrAt < 3000) return;
    lastErrMsg = msg;
    lastErrAt = now;
    setTimeout(() => (vm?.notifyToast || vm?.$root?.notifyToast)?.(msg, 'error'), 0);
  };
  if (LogMotion?.directive) {
    app.directive('log-motion', LogMotion.directive);
  } else {
    app.directive('log-motion', {});
  }
  app.mount('#app');
})();
