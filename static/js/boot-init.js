/* Pre-paint synchronous theme & auth-hint bootstrap (CSP-safe external script in <head>). */
(function () {
  'use strict';
  try {
    var root = document.documentElement;
    var validStyles = {
      classic: 1, minimal: 1, tech: 1, flat: 1, apple: 1, aurora: 1,
      cyber: 1, inkgold: 1, botanical: 1, oceanic: 1, sakura: 1, shadcn: 1
    };
    var style = localStorage.getItem('ecs_ui_style') || 'classic';
    if (!Object.prototype.hasOwnProperty.call(validStyles, style)) style = 'classic';
    root.dataset.style = style;

    var mode = localStorage.getItem('ecs_theme') || 'system';
    if (mode !== 'light' && mode !== 'dark') mode = 'system';
    var sysDark = !!(window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches);
    var isDark = mode === 'dark' || (mode === 'system' && sysDark);
    var theme = isDark ? 'dark' : 'light';
    root.dataset.theme = theme;
    root.style.colorScheme = theme;

    if (localStorage.getItem('ecs_auth_hint') === '1') {
      root.dataset.authHint = '1';
    }
  } catch (_) {}
})();
