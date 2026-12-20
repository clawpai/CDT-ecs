(function (root, factory) {
  const api = factory(root);
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.ECSApi = api;
})(typeof globalThis !== 'undefined' ? globalThis : this, function (root) {
  'use strict';

  let csrfToken = '';
  let onUnauthorized = null;

  const setCsrfToken = (token) => {
    if (typeof token === 'string' && token.trim()) {
      csrfToken = token.trim();
    }
  };
  const clearCsrfToken = () => { csrfToken = ''; };
  const getCsrfToken = () => csrfToken;
  const setUnauthorizedHandler = (fn) => { onUnauthorized = typeof fn === 'function' ? fn : null; };

  const captureHeaderToken = (res) => {
    const hdr = res?.headers?.get?.('X-CSRF-Token');
    if (hdr) setCsrfToken(hdr);
  };

  const request = async (url, options = {}) => {
    const headers = new Headers(options.headers || {});
    if (csrfToken && !headers.has('X-CSRF-Token')) {
      headers.set('X-CSRF-Token', csrfToken);
    }
    const isFormData = typeof FormData !== 'undefined' && options.body instanceof FormData;
    if (options.body && !isFormData && !headers.has('Content-Type')) {
      headers.set('Content-Type', 'application/json');
    }
    const res = await root.fetch(url, {
      credentials: 'same-origin',
      ...options,
      headers
    });
    captureHeaderToken(res);
    if (res.status === 403 && !options.skipAuthHook) {
      const clone = res.clone();
      let msg = '';
      try {
        const j = await clone.json();
        msg = j?.error || j?.message || '';
      } catch (_) {}
      if (msg.includes('登录')) {
        clearCsrfToken();
        onUnauthorized?.();
      }
    }
    return res;
  };

  const getJSON = async (action, params = {}, options = {}) => {
    const qs = new URLSearchParams({ action, ...params });
    const res = await request(`index.php?${qs.toString()}`, { method: 'GET', ...options });
    const data = await res.json().catch(() => {throw new Error('响应异常，请刷新后核对操作结果')});
    if (!res.ok) {
      throw new Error(data.error || data.message || `请求失败 (${res.status})`);
    }
    return data;
  };

  const postJSON = async (action, payload = {}, options = {}) => {
    const { params, ...fetchOpts } = options || {};
    const qs = new URLSearchParams({ action, ...(params || {}) });
    const res = await request(`index.php?${qs.toString()}`, {
      method: 'POST',
      body: JSON.stringify(payload),
      ...fetchOpts
    });
    const data = await res.json().catch(() => {throw new Error('响应异常，请刷新后核对操作结果')});
    if (!res.ok) {
      throw new Error(data.error || data.message || `请求失败 (${res.status})`);
    }
    return data;
  };

  const postForm = async (action, formData, options = {}) => {
    const res = await request(`index.php?action=${encodeURIComponent(action)}`, {
      method: 'POST',
      body: formData,
      ...options
    });
    const data = await res.json().catch(() => {throw new Error('响应异常，请刷新后核对操作结果')});
    if (!res.ok) {
      throw new Error(data.error || data.message || `上传失败 (${res.status})`);
    }
    return data;
  };

  const buildSettingsSnapshot = (cfg) => {
    if (!cfg || typeof cfg !== 'object') return '{}';
    const { Accounts, passkey_count, ...rest } = cfg;
    return JSON.stringify(rest);
  };

  const maskSavedSecrets = (cfg) => {
    if (!cfg) return;
    for(const target of [cfg.RemoteBackup,cfg.Ddns?.alidns,cfg.Ddns?.dnspod,cfg.Ddns?.huawei]){
      if(target?.secret)target.secret='********';
    }
    if(cfg.RemoteBackup?.password)cfg.RemoteBackup.password='********';
    if (cfg.admin_password && cfg.admin_password !== '********') cfg.admin_password = '********';
    if (cfg.Notification) {
      if (cfg.Notification.password && cfg.Notification.password !== '********') cfg.Notification.password = '********';
      if (cfg.Notification.telegram) {
        if (cfg.Notification.telegram.token && cfg.Notification.telegram.token !== '********') cfg.Notification.telegram.token = '********';
        if (cfg.Notification.telegram.proxy_pass && cfg.Notification.telegram.proxy_pass !== '********') cfg.Notification.telegram.proxy_pass = '********';
      }
      if (cfg.Notification.webhook) {
        if (cfg.Notification.webhook.headers && cfg.Notification.webhook.headers !== '********') cfg.Notification.webhook.headers = '********';
      }
      if (cfg.Notification.bark) {
        if (cfg.Notification.bark.device_key && cfg.Notification.bark.device_key !== '********') cfg.Notification.bark.device_key = '********';
        if (cfg.Notification.bark.basic_pass && cfg.Notification.bark.basic_pass !== '********') cfg.Notification.bark.basic_pass = '********';
      }
    }
    if (cfg.Ddns?.cloudflare?.token && cfg.Ddns.cloudflare.token !== '********') {
      cfg.Ddns.cloudflare.token = '********';
    }
  };

  // Shared persistence helper keeping system settings and account list cleanly isolated.
  const persistConfig = async ({
    config,
    configBaseline,
    validateAccounts,
    accountsOverride,
    fetchImpl,
    fetchConfig,
    syncSettings,
    fetchStatusData,
    fetchAllInstances,
    openAlert,
    message = '系统设置已保存',
    scope = 'settings'
  }) => {
    const doFetch = fetchImpl || request;
    if (scope === 'accounts') {
      const accountsPayload = Array.isArray(accountsOverride) ? accountsOverride : (config.value.Accounts || []);
      if (validateAccounts && !validateAccounts(accountsPayload)) return false;
      const res = await doFetch('index.php?action=save_config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ save_scope: 'accounts', Accounts: accountsPayload })
      });
      const data = await res.json().catch(() => {throw new Error('响应异常，请刷新后核对操作结果')});
      if (!res.ok || data.success === false) {
        throw new Error(data.error || data.message || '账号保存失败');
      }
      // Preserve any unsaved system settings edits while refreshing canonical Accounts.
      const prevSettings = buildSettingsSnapshot(config.value);
      const prevBaseline = configBaseline.value;
      const savedSettings = JSON.parse(prevSettings);
      await fetchConfig?.();
      if (config.value) {
        const canonicalAccounts = config.value.Accounts;
        const canonicalPasskeyCount = config.value.passkey_count;
        config.value = { ...savedSettings, Accounts: canonicalAccounts, passkey_count: canonicalPasskeyCount };
        configBaseline.value = prevBaseline;
      }
      await fetchStatusData?.();
      await fetchAllInstances?.();
      const warnings = Array.isArray(data.warnings) ? data.warnings.filter(Boolean) : [];
      if (warnings.length) {
        openAlert?.(warnings.join('；'), 'info');
      } else {
        openAlert?.(message, 'success');
      }
      return true;
    }

    const { Accounts, ...settingsOnly } = config.value || {};
    const payload = { ...settingsOnly, save_scope: 'settings' };
    const res = await doFetch('index.php?action=save_config', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    const data = await res.json().catch(() => {throw new Error('响应异常，请刷新后核对操作结果')});
    if (!res.ok || data.success === false) {
      throw new Error(data.error || data.message || '系统设置保存失败');
    }
    maskSavedSecrets(config.value);
    configBaseline.value = buildSettingsSnapshot(config.value);
    if (typeof syncSettings === 'function') {
      try {
        await syncSettings();
      } catch (_) {}
    } else if (!fetchImpl) {
      try {
        const canonical = await getJSON('get_config');
        if (canonical && typeof canonical === 'object') {
          delete canonical.backup_status;
          const prevAccounts = config.value?.Accounts;
          config.value = { ...config.value, ...canonical, Accounts: prevAccounts ?? canonical.Accounts ?? [] };
          maskSavedSecrets(config.value);
          configBaseline.value = buildSettingsSnapshot(config.value);
        }
      } catch (_) {}
    }
    openAlert?.(message, 'success');
    return true;
  };

  const formatCurrencyValue = (value, currency = 'CNY') => {
    if (value == null || typeof value === 'boolean' || (typeof value === 'string' && !value.trim())) return '--';
    const num = Number(value);
    if (!Number.isFinite(num)) return '--';
    const cur = String(currency || 'CNY').trim().toUpperCase() || 'CNY';
    if (root.ECSBillingDisplay?.amount) {
      return root.ECSBillingDisplay.amount(num, cur);
    }
    const sym = cur === 'USD' ? '$' : cur === 'CNY' ? '¥' : `${cur} `;
    let formatted = Math.abs(num).toFixed(6).replace(/(\.\d*?[1-9])0+$|\.0+$/, '$1');
    const isZero = Number(formatted) === 0;
    if (isZero) formatted = '0';
    const sign = num < 0 && !isZero ? '-' : '';
    return `${sign}${sym}${formatted}`;
  };

  return {
    setCsrfToken,
    clearCsrfToken,
    getCsrfToken,
    setUnauthorizedHandler,
    request,
    getJSON,
    postJSON,
    postForm,
    buildSettingsSnapshot,
    maskSavedSecrets,
    persistConfig,
    formatCurrencyValue
  };
});
