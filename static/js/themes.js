(function (root, factory) {
  const api = factory(root);
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.ECSThemes = api;
})(typeof globalThis !== 'undefined' ? globalThis : this, function (root) {
  'use strict';

  const img = (id, f) => `static/img/themes/${id}/${f}.webp`;
  const THEMES = [
    { id: 'classic', name: '经典暖系', short: '经典', tag: 'Cozy Warm',     desc: '暖杏手账质感、插画导航与晶砂徽章', logo: 'static/img/umaru-avatar.webp', hero: 'static/img/umaru-day.webp', swatches: ['#FFF8F1', '#FFB36B', '#AC461E', '#157055'] },
    { id: 'minimal', name: '极简风',   short: '极简', tag: 'Swiss Minimal', desc: '瑞士建筑网格、1px 细线与朱砂刻度', logo: img('minimal', 'logo'), hero: img('minimal', 'hero'), swatches: ['#F6F6F2', '#FFFFFF', '#111110', '#D9381E'] },
    { id: 'tech',    name: '科技风',   short: '科技', tag: 'Orbital HUD',   desc: '深空全息网格、四角战术准星与脉冲格', logo: img('tech', 'logo'),    hero: img('tech', 'hero'),    swatches: ['#050A12', '#0A1628', '#00E5FF', '#00F59B'] },
    { id: 'flat',    name: '扁平风',   short: '扁平', tag: 'Pure Bauhaus',  desc: '零阴影零渐变、包豪斯高饱和几何色块', logo: img('flat', 'logo'),    hero: img('flat', 'hero'),    swatches: ['#EEF2F7', '#2563EB', '#F97316', '#10B981'] },
    { id: 'apple',   name: '苹果风',   short: '苹果', tag: 'Liquid Glass',  desc: 'macOS 液态毛玻璃、超椭圆与光学折射', logo: img('apple', 'logo'),   hero: img('apple', 'hero'),   swatches: ['#F5F5F7', '#007AFF', '#34C759', '#5856D6'] },
    { id: 'aurora',  name: '极光风',   short: '极光', tag: 'Aurora Prism',  desc: '北极流光幻彩边框、棱镜晕染与柔光星芒', logo: img('aurora', 'logo'),  hero: img('aurora', 'hero'),  swatches: ['#0B0D1A', '#8B5CF6', '#EC4899', '#06B6D4'] },
    { id: 'cyber',     name: '赛博风',   short: '赛博', tag: 'Cyber Neon',    desc: '夜之城斜切机能、霓虹双色故障与扫描线', logo: img('cyber', 'logo'),     hero: img('cyber', 'hero'),     swatches: ['#09080D', '#FCEE0A', '#FF0055', '#00F0FF'] },
    { id: 'inkgold',   name: '黑金风',   short: '黑金', tag: 'Atelier Gold',  desc: '曜石黑与 18K 拉丝香槟金、高定腕表纹饰', logo: img('inkgold', 'logo'),   hero: img('inkgold', 'hero'),   swatches: ['#0F0D0B', '#1C1814', '#D4AF37', '#F3E5AB'] },
    { id: 'botanical', name: '翠竹林风', short: '林境', tag: 'Nordic Sage',   desc: '京都翠竹宣纸、翡翠叶脉与雪松暖韵',     logo: img('botanical', 'logo'), hero: img('botanical', 'hero'), swatches: ['#F2F6F3', '#1B4332', '#2D6A4F', '#C97B4B'] },
    { id: 'oceanic',   name: '深海潮汐', short: '深海', tag: 'Abyssal Tide',  desc: '马里亚纳渊蓝、声呐波纹与珊瑚浮标',     logo: img('oceanic', 'logo'),   hero: img('oceanic', 'hero'),   swatches: ['#040F1C', '#0369A1', '#22D3EE', '#FB7185'] },
    { id: 'sakura',    name: '樱雾和纸', short: '和风',   tag: 'Washi Sakura',  desc: '京都越前和纸、月影樱瓣与金箔漆器',       logo: img('sakura', 'logo'),    hero: img('sakura', 'hero'),    swatches: ['#FDF8F9', '#2B1B24', '#D64571', '#E6B86A'] },
    { id: 'shadcn',    name: 'Shadcn UI', short: 'Shadcn', tag: 'Neutral Zinc',  desc: '经典 Shadcn 中性灰白、精细描边与 Lucide 图标', logo: img('shadcn', 'logo'),    hero: img('shadcn', 'hero'),    swatches: ['#FFFFFF', '#F4F4F5', '#18181B', '#09090B'] }
  ];

  const VALID_IDS = new Set(THEMES.map((t) => t.id));
  const normalizeStyle = (v) => (VALID_IDS.has(v) ? v : 'classic');
  const getThemeMeta = (v) => THEMES.find((t) => t.id === normalizeStyle(v)) || THEMES[0];

  /* 1. MINIMAL — 1.2px square architectural drafting + vermilion pip [path, dotX?, dotY?] */
  const MIN = {
    dashboard:['M3 3h8v8H3zM13 3h8v5h-8zM13 10h8v11h-8zM3 13h8v8H3z',7,7], instances:['M3 4h18v6H3zM3 14h18v6H3zM6 7h2M6 17h2',18,7],
    accounts:['M3 5h18v14H3zM3 9h18M7 14h5',17,14], rotation:['M4 7h14l-3-3M20 17H6l3 3M4 12h2M18 12h2',12,12],
    logs:['M4 4h16v16H4zM7 8h10M7 12h10M7 16h6',17,16], settings:['M3 6h18M3 12h18M3 18h18M8 4v4M16 10v4M10 16v4',16,12],
    list:['M3 6h18M3 12h18M3 18h18',5,6], pool:['M3 5h18v14H3zM3 12h18M12 5v14',16.5,8.5], about:['M4 4h16v16H4zM12 11v6',12,8],
    trend:['M3 19V5M3 19h18M6 15l4-4 4 2 5-6',19,7], today:['M4 5h16v15H4zM4 9h16M8 3v4M16 3v4',12,14],
    yesterday:['M4 5h16v15H4zM4 9h16M9 14l-2-2 2-2M7 12h8'], protect:['M5 4h14v9l-7 7-7-7zM9 11l2 2 4-4',12,6.5],
    cup:['M5 5h11v9H5zM16 7h3v4h-3M4 18h13'], cost:['M4 4h16v16H4zM9 8l3 4 3-4M8 13h8M8 16h8M12 12v6',17,7],
    balance:['M12 4v16M5 8h14M5 8l-2 5h4zM19 8l-2 5h4zM8 20h8'], automation:['M12 3v3M12 18v3M3 12h3M18 12h3M6 6h12v12H6z',12,12],
    ddns:['M3 12h18M12 3v18M5 5h14v14H5z',12,12], notify:['M5 17h14M7 17V9h10v8M10 20h4',12,5],
    apikeys:['M4 9h7v6H4zM11 12h9M17 12v3M20 12v2',7.5,12], security:['M5 10h14v10H5zM8 10V6h8v4M12 14v3'],
    brand:['M4 4h16v16H4zM4 15l5-5 4 4 3-3 4 4',15,8], privacy:['M3 12l4-5h10l4 5-4 5H7zM4 4l16 16'],
    reveal:['M3 12l4-5h10l4 5-4 5H7zM10 10h4v4h-4z',12,12], sun:['M12 2v3M12 19v3M2 12h3M19 12h3M5 5l2 2M17 17l2 2M19 5l-2 2M7 17l-2 2M8 8h8v8H8z'],
    moon:['M15 4h-5v16h5M10 4L5 9v6l5 5'], system:['M3 4h18v12H3zM8 20h8M12 16v4'], search:['M4 4h12v12H4zM16 16l4 4'],
    logout:['M10 4H4v16h6M9 12h11M16 8l4 4-4 4'], add:['M12 4v16M4 12h16'], create:['M12 4v16M4 12h16',12,12],
    edit:['M15 4l5 5L8 21H3v-5zM13 6l5 5'], save:['M4 12l5 5L20 6'], remove:['M4 6h16M9 6V4h6v2M6 6v14h12V6M10 10v6M14 10v6'],
    copy:['M8 4h12v12H8zM4 8v12h12'], close:['M5 5l14 14M19 5L5 19'], up:['M12 19V5M6 11l6-6 6 6'], down:['M12 5v14M6 13l6 6 6-6'],
    back:['M20 12H5M11 6l-6 6 6 6'], sync:['M4 10V5h15M19 5l-3-2M20 14v5H5M5 19l3 2'], swap:['M4 8h15l-3-3M20 16H5l3 3'],
    send:['M3 11l18-7-7 18-3-8z'], power:['M12 3v9M6 6v13h12V6',12,3], stop:['M6 6h12v12H6z'],
    download:['M12 4v12M7 11l5 5 5-5M4 20h16'], upload:['M12 16V4M7 9l5-5 5 5M4 20h16'], next:['M5 12h14M13 6l6 6-6 6'],
    help:['M4 4h16v16H4zM9 9h6v3h-3v2',12,17], label:['M4 4h9l7 7-9 9-7-7z',8,8], speed:['M4 18h16M5 18l3-9h8l3 9M12 18l4-7',16,11],
    star:['M12 3v18M3 12h18M6 6l12 12M18 6L6 18',12,12], theme:['M4 4h16v16H4zM4 20L20 4',9,9],
    palette:['M4 4h7v7H4zM13 4h7v7h-7zM4 13h7v7H4zM13 13h7v7h-7z',16.5,16.5]
  };

  /* 2. TECH — Hexagonal FUI + 4-corner reticle [strokePath, fillPath?, hasReticle?] */
  const RET = 'M2 6V2h4M18 2h4v4M22 18v4h-4M6 22H2v-4';
  const TECH = {
    dashboard:['M12 3l8 4.5v9L12 21l-8-4.5v-9zM12 12l8-4.5M12 12v9M12 12L4 7.5','M12 8l4 2.2v4.6L12 17l-4-2.2v-4.6z',1],
    instances:['M4 6l3-2h10l3 2v4l-3 2H7L4 10zM4 14l3-2h10l3 2v4l-3 2H7l-3-2zM8 8h2M8 16h2M15 8h2M15 16h2','',1],
    accounts:['M3 7l3-3h12l3 3v10l-3 3H6l-3-3zM3 10h18M12 13l2.5 2-2.5 2-2.5-2z','M12 13l2.5 2-2.5 2-2.5-2z',1],
    rotation:['M12 3l7 4v5M12 21l-7-4v-5M19 7l-3 1M5 17l3-1M9 12l3-3 3 3-3 3z','M9 12l3-3 3 3-3 3z',1],
    logs:['M4 5l2-2h12l2 2v14l-2 2H6l-2-2zM7 9l2 2-2 2M11 13h6M7 17h10','',1],
    settings:['M12 4l7 4v8l-7 4-7-4V8zM12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6zM12 2v2M12 20v2','M12 10.5a1.5 1.5 0 1 0 0 3 1.5 1.5 0 0 0 0-3z',1],
    list:['M4 7h3l2-2h11M4 12h3l2-2h11M4 17h3l2-2h11'], pool:['M12 3l8 4.5v9L12 21l-8-4.5v-9zM4 12h16','M4 12l8 4.5 8-4.5v4.5L12 21l-8-4.5z'],
    about:['M12 2l9 5v10l-9 5-9-5V7zM12 11v5M12 8h.02'], trend:['M3 19h18M4 16l4-5 3 3 5-7 4 2M16 7h4v4','M4 19l4-8 3 3 5-7 4 2v10z'],
    today:['M12 3v3M12 18v3M3 12h3M18 12h3M12 7l5 5-5 5-5-5z','M12 9l3 3-3 3-3-3z'],
    yesterday:['M12 4a8 8 0 1 1-6.9 4M4 4v4h4M12 8v4l3 2'],
    protect:['M12 2l8 3.5v6.5c0 5-3.5 8.2-8 10-4.5-1.8-8-5-8-10V5.5zM9 12l2 2 4-4','M12 4.5l5.5 2.4v4.8c0 3.6-2.4 6-5.5 7.4-3.1-1.4-5.5-3.8-5.5-7.4V6.9z'],
    cup:['M6 4h12l-1.5 11h-9zM9 15v4M15 15v4M7 19h10M10 8h4','M7 8h10l-.8 6H7.8z'],
    cost:['M12 2l8 4.5v11L12 22l-8-4.5v-11zM9 8l3 3.5L15 8M9 13h6M12 11.5V17'],
    balance:['M12 3v18M4 8l8-2 8 2M4 8l3 6H1zM20 8l3 6h-6z'],
    automation:['M9 3h6v3H9zM9 18h6v3H9zM3 9h3v6H3zM18 9h3v6h-3zM7 7h10v10H7z','M9.5 9.5h5v5h-5z'],
    ddns:['M12 2l9 10-9 10L3 12zM3 12h18M12 2v20'], notify:['M12 3l6 4v7l2 2H4l2-2V7zM10 19h4M19 4l2 2M5 4L3 6'],
    apikeys:['M7 8l4 4-4 4-4-4zM11 12h10M18 12v3M21 12v2','M7 9.5L9.5 12 7 14.5 4.5 12z'],
    security:['M5 10l2-2h10l2 2v8l-2 2H7l-2-2zM8 8V5l2-2h4l2 2v3M12 13v3','M7 11h10v7H7z'],
    brand:['M12 2l9 5v10l-9 5-9-5V7zM12 7l4.5 2.5v5L12 17l-4.5-2.5v-5z','M12 7l4.5 2.5v5L12 17l-4.5-2.5v-5z'],
    privacy:['M2 12l5-6h10l5 6-5 6H7zM3 3l18 18M10 12l2-2 2 2-2 2z'],
    reveal:['M2 12l5-6h10l5 6-5 6H7zM12 8l4 4-4 4-4-4z','M12 9.5l2.5 2.5-2.5 2.5-2.5-2.5z'],
    sun:['M12 2v3M12 19v3M2 12h3M19 12h3M5 5l2.2 2.2M16.8 16.8L19 19M19 5l-2.2 2.2M7.2 16.8L5 19M12 7l5 5-5 5-5-5z'],
    moon:['M15 3a9 9 0 1 0 6 13.5A7 7 0 0 1 15 3zM18 4v3M16.5 5.5h3'],
    system:['M3 5l2-2h14l2 2v10l-2 2H5l-2-2zM8 21h8M12 17v4M7 10h10'],
    search:['M10.5 3l6.5 3.8v7.4L10.5 18 4 14.2V6.8zM15.5 15.5L21 21'],
    logout:['M10 3H5L3 5v14l2 2h5M9 12h12M17 8l4 4-4 4'], add:['M12 4v16M4 12h16M8 4h8M8 20h8'],
    create:['M12 3l8 4.5v9L12 21l-8-4.5v-9zM12 8v8M8 12h8'], edit:['M16 3l5 5-12 12H4v-5zM13 6l5 5'],
    save:['M4 12l5 5L20 6M4 17l5 5'], remove:['M4 6h16M9 6V3h6v3M6 6l1 14h10l1-14M10 10v6M14 10v6'],
    copy:['M9 3h10l2 2v10l-2 2H9l-2-2V5zM5 7H3v12l2 2h10v-2'], close:['M5 5l14 14M19 5L5 19M12 2v2M12 20v2'],
    up:['M12 20V4M6 10l6-6 6 6M8 20h8'], down:['M12 4v16M6 14l6 6 6-6M8 4h8'], back:['M20 12H4M10 6l-6 6 6 6'],
    sync:['M4 11l3-6h11M18 5l-3-3M20 13l-3 6H6M6 19l3 3'], swap:['M3 8h17l-4-4M21 16H4l4 4'],
    send:['M2 11l19-8-6 19-4-7-9-4zM11 15l10-12'], power:['M12 2v9M7 5.5L4 9v7l4 4h8l4-4V9l-3-3.5'],
    stop:['M7 5h10l2 2v10l-2 2H7l-2-2V7z','M8 8h8v8H8z'], download:['M12 3v12M7 10l5 5 5-5M4 18l2 2h12l2-2'],
    upload:['M12 15V3M7 8l5-5 5 5M4 18l2 2h12l2-2'], next:['M4 12h15M13 6l6 6-6 6'],
    help:['M12 2l9 5v10l-9 5-9-5V7zM9.5 9.5L12 8l2.5 1.5v2L12 13v1M12 17h.02'],
    label:['M3 4h9l9 9-8 8-10-10zM8 8h.02'], speed:['M3 18l2-8 7-5 7 5 2 8zM12 18l4-7','M6 18l1.5-5 4.5-3 4.5 3 1.5 5z'],
    star:['M12 2l3 7 7 3-7 3-3 7-3-7-7-3 7-3z','M12 6l1.8 4.2L18 12l-4.2 1.8L12 18l-1.8-4.2L6 12l4.2-1.8z'],
    theme:['M12 2l9 5v10l-9 5-9-5V7zM12 2v20','M12 2l9 5v10l-9 5z'],
    palette:['M12 2l9 5v10l-9 5-9-5V7zM12 12l9-5M12 12v10M12 12L3 7','M12 2l9 5-9 5-9-5z']
  };

  /* 3. FLAT — Pure 2D zero-stroke solid Bauhaus paths [primaryFillPath, secondaryFillPath?, cutoutPath?] */
  const FLAT_NAV = { dashboard:'#2563EB', instances:'#10B981', accounts:'#F59E0B', rotation:'#7C3AED', logs:'#0EA5E9', settings:'#EF4444' };
  const FLAT = {
    dashboard:['M3 3h8v10H3zM13 11h8v10h-8z','M13 3h8v6h-8zM7 14a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7z'],
    instances:['M3 4h18v7H3z','M3 13h18v7H3z','M5.5 6h3v3h-3zM5.5 15h3v3h-3z'],
    accounts:['M2 5h20v14H2z','M16.5 12.2a2.6 2.6 0 1 0 0 5.2 2.6 2.6 0 0 0 0-5.2z','M2 8h20v3H2z'],
    rotation:['M12 3a9 9 0 0 1 9 9h-4a5 5 0 0 0-5-5zM12 9.2a2.8 2.8 0 1 0 0 5.6 2.8 2.8 0 0 0 0-5.6z','M12 21a9 9 0 0 1-9-9h4a5 5 0 0 0 5 5z'],
    logs:['M4 3h16v18H4z','M7 15.4h6v2.4H7z','M7 7h10v2.4H7zM7 11.2h10v2.4H7z'],
    settings:['M3 4h18v4H3zM3 16h18v4H3z','M3 10h18v4H3zM9 3.4a2.6 2.6 0 1 0 0 5.2 2.6 2.6 0 0 0 0-5.2zM10 15.4a2.6 2.6 0 1 0 0 5.2 2.6 2.6 0 0 0 0-5.2z','M15 9.4a2.6 2.6 0 1 0 0 5.2 2.6 2.6 0 0 0 0-5.2z'],
    list:['M3 5h18v3.5H3zM3 10.2h18v3.5H3z','M3 15.5h12V19H3z'],
    pool:['M3 11a5 5 0 0 1 5-5 6 6 0 0 1 11 2 4 4 0 0 1 1 7.9H6A4 4 0 0 1 3 11z','M7 18h10v2.5H7z'],
    about:['M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20z','M10.6 7h2.8v2.8h-2.8z','M10.6 11h2.8v6h-2.8z'],
    trend:['M10 9h4v12h-4zM17 4h4v17h-4z','M3 13h4v8H3z'],
    today:['M3 5h18v16H3z','M3 5h18v5H3z','M12 12.2a2.8 2.8 0 1 0 0 5.6 2.8 2.8 0 0 0 0-5.6z'],
    yesterday:['M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18z','','M11 7h2.4v5l4 2.3-1.2 2-5.2-3z'],
    protect:['M12 2l8 3.5v6c0 5.2-3.4 8.7-8 10.5-4.6-1.8-8-5.3-8-10.5v-6z','','M10.5 15.6L7.2 12.3l1.8-1.8 1.5 1.5 4.5-4.5 1.8 1.8z'],
    cup:['M16 6h3.5v6H16zM4 18h13v2.6H4z','M5 4h11v12H5z'],
    cost:['M12 2.5a9.5 9.5 0 1 0 0 19 9.5 9.5 0 0 0 0-19z','','M10.7 6.5h2.6v11h-2.6zM8 10.5h8v2.4H8z'],
    balance:['M12 4l8 15H4z','M7 20h10v2H7z','M12 11.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5z'],
    automation:['M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17z','M10.5 1h3v4h-3zM10.5 19h3v4h-3z','M12 8.5a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7z'],
    ddns:['M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18z','M10.6 3h2.8v18h-2.8z','M3 10.6h18v2.8H3z'],
    notify:['M12 3a6 6 0 0 1 6 6v5l2 2.5H4L6 14V9a6 6 0 0 1 6-6z','M12 17.5a2.3 2.3 0 1 0 0 4.6 2.3 2.3 0 0 0 0-4.6z'],
    apikeys:['M8 7a5 5 0 1 0 0 10 5 5 0 0 0 0-10z','M12 10.4h9v3.2h-9zM17 13.6h3v2.8h-3z','M8 10.2a1.8 1.8 0 1 0 0 3.6 1.8 1.8 0 0 0 0-3.6z'],
    security:['M5 10h14v10H5z','M8 5h8v5H8z','M10.8 13h2.4v4h-2.4z'],
    brand:['M9 4a5 5 0 1 0 0 10 5 5 0 0 0 0-10z','M11 11h9v9h-9z'],
    privacy:['M3 8h18v8H3z','M15.5 9.7a2.3 2.3 0 1 0 0 4.6 2.3 2.3 0 0 0 0-4.6z','M8.5 9.7a2.3 2.3 0 1 0 0 4.6 2.3 2.3 0 0 0 0-4.6z'],
    reveal:['M2.5 12C4.5 7.5 8 6 12 6s7.5 1.5 9.5 6c-2 4.5-5.5 6-9.5 6s-7.5-1.5-9.5-6z','M12 9.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5z'],
    sun:['M10.8 1.5h2.4V5h-2.4zM10.8 19h2.4v3.5h-2.4zM1.5 10.8H5v2.4H1.5zM19 10.8h3.5v2.4H19z','M12 6a6 6 0 1 0 0 12 6 6 0 0 0 0-12z'],
    moon:['M14.5 3a9 9 0 1 0 6.5 14A7.5 7.5 0 0 1 14.5 3z','M18 5a2 2 0 1 0 0 4 2 2 0 0 0 0-4z'],
    system:['M3 4h18v12H3z','M8 18h8v2.6H8z'],
    search:['M10.5 3.5a7 7 0 1 0 0 14 7 7 0 0 0 0-14z','M16 14l5 5-2.2 2.2-5-5z','M10.5 7.2a3.3 3.3 0 1 0 0 6.6 3.3 3.3 0 0 0 0-6.6z'],
    logout:['M15 7l6 5-6 5v-3.5H9v-3h6z','M3 4h8v16H3z'],
    add:['M10.2 4h3.6v16h-3.6zM4 10.2h16v3.6H4z'], create:['M3 3h18v18H3z','','M10.5 6.5h3v11h-3zM6.5 10.5h11v3h-11z'],
    edit:['M15 4l5 5L9 20H4v-5z','M13 20h7v2.4h-7z'], save:['M9.5 18.2L4 12.7l2.6-2.6 2.9 2.9 7.9-7.9L20 7.7z'],
    remove:['M5 7h14v13H5z','M3.5 4h17v2.8h-17z','M9 10h2v7H9zM13 10h2v7h-2z'],
    copy:['M4 8h12v13H4z','M8 3h12v13h-3V8H8z'], close:['M6.4 4.3L12 9.9l5.6-5.6 2.1 2.1L14.1 12l5.6 5.6-2.1 2.1L12 14.1l-5.6 5.6-2.1-2.1L9.9 12 4.3 6.4z'],
    up:['M12 5l7 9h-5.3v5h-3.4v-5H5z'], down:['M12 19l-7-9h5.3V5h3.4v5H19z'],
    back:['M11 5l-7 7 7 7v-5.3h9v-3.4h-9z'], next:['M13 5l7 7-7 7v-5.3H4v-3.4h9z'],
    sync:['M12 4a8 8 0 0 1 7.4 5H15l5 5 3-5h-1.4A10.2 10.2 0 0 0 12 2z','M12 20a8 8 0 0 1-7.4-5H9l-5-5-3 5h1.4A10.2 10.2 0 0 0 12 22z'],
    swap:['M16 4l6 4.5-6 4.5v-3H3V7h13z','M8 11l-6 4.5L8 20v-3h13v-3H8z'],
    send:['M3 11l18-7-7 17-3-8z'], power:['M7 4l13 8-13 8z'], stop:['M5 5h14v14H5z'],
    download:['M10.3 3h3.4v8H18l-6 6-6-6h4.3z','M4 18.5h16v2.8H4z'],
    upload:['M12 4l6 6h-4.3v7h-3.4v-7H6z','M4 18.5h16v2.8H4z'],
    help:['M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20z','','M10.5 7h3v6h-3zM10.5 15h3v3h-3z'],
    label:['M4 4h9l8 8-8 8-9-9z','','M8.5 7a1.5 1.5 0 1 0 0 3 1.5 1.5 0 0 0 0-3z'],
    speed:['M3 18a9 9 0 1 1 18 0z','M11 9h2.4v7H11z'],
    star:['M12 2l3 6.5 7 .8-5.2 4.8 1.4 6.9L12 17.5 5.8 21l1.4-6.9L2 9.3l7-.8z'],
    theme:['M3 3h9v18H3z','M12 3h9v18h-9z'],
    palette:['M3 3h8v8H3zM13 13h8v8h-8z','M17 3a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM7 13l4 8H3z']
  };

  /* 4. APPLE — Cupertino SF Symbols + squircle platters */
  const AP_PLAT = { dashboard:'#007AFF', instances:'#34C759', accounts:'#FF9500', rotation:'#5856D6', logs:'#00C7BE', settings:'#8E8E93' };
  const SF = {
    dashboard:'M12 15.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zM13.8 11.2l3.4-3.4M4.8 17.5a8.5 8.5 0 1 1 14.4 0',
    instances:'M6 5h12a2 2 0 0 1 2 2v2.5a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2zm0 8.5h12a2 2 0 0 1 2 2V18a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2v-2.5a2 2 0 0 1 2-2zM7.5 8.2h.01M7.5 16.8h.01',
    accounts:'M4 7.5A2.5 2.5 0 0 1 6.5 5h11A2.5 2.5 0 0 1 20 7.5v9a2.5 2.5 0 0 1-2.5 2.5h-11A2.5 2.5 0 0 1 4 16.5v-9zM4 10h16M8 15h3.5',
    rotation:'M17.5 8.5A6.5 6.5 0 0 0 6.2 9M6.5 15.5A6.5 6.5 0 0 0 17.8 15M18 5.5v3.3h-3.3M6 18.5v-3.3h3.3',
    logs:'M6.5 4.5h11A2 2 0 0 1 19.5 6.5v11a2 2 0 0 1-2 2h-11a2 2 0 0 1-2-2v-11a2 2 0 0 1 2-2zM8.5 9h7M8.5 12.5h7M8.5 16h4.5',
    settings:'M12 15.2a3.2 3.2 0 1 0 0-6.4 3.2 3.2 0 0 0 0 6.4zM19.2 12a7.2 7.2 0 0 0-.1-1.1l1.8-1.4-1.7-3-2.2.8a7.4 7.4 0 0 0-1.9-1.1L14.7 4h-3.4l-.4 2.2a7.4 7.4 0 0 0-1.9 1.1l-2.2-.8-1.7 3 1.8 1.4a7.2 7.2 0 0 0 0 2.2l-1.8 1.4 1.7 3 2.2-.8c.6.5 1.2.8 1.9 1.1l.4 2.2h3.4l.4-2.2c.7-.3 1.3-.6 1.9-1.1l2.2.8 1.7-3-1.8-1.4c.1-.4.1-.7.1-1.1z',
    list:'M8.5 7h11M8.5 12h11M8.5 17h11M4.8 7h.02M4.8 12h.02M4.8 17h.02',
    pool:'M6.5 17.5h11.2a3.8 3.8 0 0 0 .5-7.5A5.2 5.2 0 0 0 8.1 8.6a4.2 4.2 0 0 0-1.6 8.9z',
    about:'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM12 11.5v4.5M12 8.2h.01',
    trend:'M4.5 16.5l4.6-4.6 3.2 3.2 6.2-6.6M14.5 8.5h4v4',
    today:'M6.5 5.5h11A2 2 0 0 1 19.5 7.5v10.5a2 2 0 0 1-2 2h-11a2 2 0 0 1-2-2V7.5a2 2 0 0 1 2-2zM8.5 3.8v3M15.5 3.8v3M4.5 9.8h15',
    yesterday:'M12 20a8 8 0 1 0-7.2-4.5M4.5 19.5v-4h4M12 8v4.2l2.8 1.8',
    protect:'M12 3.5l7 2.8v5.4c0 4.6-2.9 7.9-7 9.8-4.1-1.9-7-5.2-7-9.8V6.3l7-2.8zM9.2 12.2l2 2 3.8-4',
    cup:'M6 6.5h10v6a5 5 0 0 1-10 0v-6zM16 8h1.8a2.2 2.2 0 0 1 0 4.4H16M6.5 19.5h9',
    cost:'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM9.5 8.5L12 11.8l2.5-3.3M9.2 12.5h5.6M9.2 15h5.6M12 11.8v4.8',
    balance:'M12 4.5v15M5.5 8.5h13M5.5 8.5L3.5 13.5a2.3 2.3 0 0 0 4 0L5.5 8.5zM18.5 8.5l-2 5a2.3 2.3 0 0 0 4 0l-2-5zM9 19.5h6',
    automation:'M12 4.5l1.6 3.8 3.9 1.6-3.9 1.6L12 15.3l-1.6-3.8-3.9-1.6 3.9-1.6zM18 15.5l.8 1.9 1.9.8-1.9.8-.8 1.9-.8-1.9-1.9-.8 1.9-.8z',
    ddns:'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM3.8 12h16.4M12 3.8c2.4 2.3 3.6 5 3.6 8.2s-1.2 5.9-3.6 8.2c-2.4-2.3-3.6-5-3.6-8.2s1.2-5.9 3.6-8.2z',
    notify:'M12 4.5a5 5 0 0 1 5 5v3.8l1.6 2.2H5.4L7 13.3V9.5a5 5 0 0 1 5-5zM10.2 18.2a2 2 0 0 0 3.6 0',
    apikeys:'M8.5 14.5a3.5 3.5 0 1 1 2.8-5.6L19.5 17M16.5 14l2-1.8M18.5 16l1.8-1.6',
    security:'M7 10.5h10a2 2 0 0 1 2 2v5a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2v-5a2 2 0 0 1 2-2zM8.5 10.5V7.8a3.5 3.5 0 0 1 7 0v2.7',
    brand:'M12 3.8a8.2 8.2 0 0 0-8.2 8.2c0 4.5 3.7 8.2 8.2 8.2 1.4 0 2.4-1 2.4-2.2 0-.6-.2-1.1-.6-1.5-.3-.4-.5-.8-.5-1.3 0-1.1.9-2 2-2h1.5a3.4 3.4 0 0 0 3.4-3.4C20.2 6.6 16.5 3.8 12 3.8z',
    privacy:'M3.5 12s3.1-5.5 8.5-5.5 8.5 5.5 8.5 5.5-3.1 5.5-8.5 5.5S3.5 12 3.5 12zM4.5 4.5l15 15',
    reveal:'M3.5 12s3.1-5.5 8.5-5.5 8.5 5.5 8.5 5.5-3.1 5.5-8.5 5.5S3.5 12 3.5 12zM12 14.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5z',
    sun:'M12 15.8a3.8 3.8 0 1 0 0-7.6 3.8 3.8 0 0 0 0 7.6zM12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6l1.4 1.4M17 17l1.4 1.4M18.4 5.6L17 7M7 17l-1.4 1.4',
    moon:'M15.2 4.2a7.8 7.8 0 1 0 4.6 13.8A6.8 6.8 0 0 1 15.2 4.2z',
    system:'M4.5 5.5h15a1.8 1.8 0 0 1 1.8 1.8v8a1.8 1.8 0 0 1-1.8 1.8h-15a1.8 1.8 0 0 1-1.8-1.8v-8a1.8 1.8 0 0 1 1.8-1.8zM9 20h6M12 17.1V20',
    search:'M11 17.5a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13zM15.8 15.8L20 20',
    logout:'M10 4.5H6.5A2 2 0 0 0 4.5 6.5v11a2 2 0 0 0 2 2H10M10 12h9.5M16 8.5L19.5 12 16 15.5',
    add:'M12 5v14M5 12h14', create:'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM12 8.5v7M8.5 12h7',
    edit:'M15.8 4.5a1.8 1.8 0 0 1 2.5 2.5L8.5 16.8 5 17.8l1-3.5 9.8-9.8z', save:'M5 12.5l4.5 4.5L19 7.5',
    remove:'M5 7h14M9.5 7V5.2a1.2 1.2 0 0 1 1.2-1.2h2.6a1.2 1.2 0 0 1 1.2 1.2V7M7 7l.8 11.2a1.8 1.8 0 0 0 1.8 1.7h4.8a1.8 1.8 0 0 0 1.8-1.7L17 7',
    copy:'M9.5 4.5h8A1.8 1.8 0 0 1 19.3 6.3v8a1.8 1.8 0 0 1-1.8 1.8h-8a1.8 1.8 0 0 1-1.8-1.8v-8a1.8 1.8 0 0 1 1.8-1.8zM6.5 8.5H6a1.8 1.8 0 0 0-1.8 1.8v7.4A1.8 1.8 0 0 0 6 19.5h7.4a1.8 1.8 0 0 0 1.8-1.8v-.5',
    close:'M6.5 6.5l11 11M17.5 6.5l-11 11', up:'M12 18.5v-13M6.8 10.5L12 5.3l5.2 5.2', down:'M12 5.5v13M6.8 13.5L12 18.7l5.2-5.2',
    back:'M18.5 12H5.5M10.8 6.8L5.5 12l5.3 5.2', sync:'M4.8 10.2A7.4 7.4 0 0 1 17.8 7.5M19.2 13.8A7.4 7.4 0 0 1 6.2 16.5M18 4.5v3.3h-3.3M6 19.5v-3.3h3.3',
    swap:'M5 8.5h13.5M15 5l3.5 3.5L15 12M19 15.5H5.5M9 12l-3.5 3.5L9 19', send:'M4.2 11.2L19.5 4.8l-5.6 15.2-3.1-5.8-6.6-3z',
    power:'M12 4.2v7.5M7.2 6.8a7 7 0 1 0 9.6 0', stop:'M7.5 6.5h9a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1h-9a1 1 0 0 1-1-1v-9a1 1 0 0 1 1-1z',
    download:'M12 4.5v10.8M7.8 11.2L12 15.4l4.2-4.2M5 19.2h14', upload:'M12 15.2V4.5M7.8 8.7L12 4.5l4.2 4.2M5 19.2h14',
    next:'M5.5 12h13M13.2 6.8L18.5 12l-5.3 5.2', help:'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM9.8 9.6a2.3 2.3 0 1 1 3.2 2.1c-.7.3-1 .8-1 1.6M12 16.5h.01',
    label:'M4.8 5.8A1.3 1.3 0 0 1 6.1 4.5h5.5l7.9 7.9-6.8 6.8-7.9-7.9V5.8zM8.5 8.5h.01',
    speed:'M5 17a8 8 0 1 1 14 0M12 14.5l3.6-4.2', star:'M12 4l2.3 4.8 5.2.8-3.8 3.7.9 5.2L12 16l-4.6 2.5.9-5.2-3.8-3.7 5.2-.8z',
    theme:'M12 3.8a8.2 8.2 0 1 0 0 16.4 8.2 8.2 0 0 0 0-16.4zM12 3.8v16.4',
    palette:'M12 3.8a8.2 8.2 0 0 0-8.2 8.2c0 4.5 3.7 8.2 8.2 8.2 1.4 0 2.4-1 2.4-2.2 0-.6-.2-1.1-.6-1.5-.3-.4-.5-.8-.5-1.3 0-1.1.9-2 2-2h1.5a3.4 3.4 0 0 0 3.4-3.4C20.2 6.6 16.5 3.8 12 3.8zM8.2 10.2h.01M10.8 7.6h.01M14.5 7.8h.01'
  };

  /* 5. AURORA — Polar Ribbon Curves + Soft Orb Halo + 4-Point Prism Star */
  const AU_STAR = 'M19 2.5l.8 2 2 .8-2 .8-.8 2-.8-2-2-.8 2-.8z';
  const AURORA = {
    dashboard:'M4 12a8 8 0 0 1 16 0c0 4.4-3.6 8-8 8s-8-3.6-8-8zM8 14c2-4 6-4 8 0M12 10v4',
    instances:'M4 7.5c0-1.4 1.1-2.5 2.5-2.5h11A2.5 2.5 0 0 1 20 7.5S16.5 10 12 10 4 7.5 4 7.5zm0 8c0-1.4 1.1-2.5 2.5-2.5h11a2.5 2.5 0 0 1 2.5 2.5S16.5 18 12 18 4 15.5 4 15.5z',
    accounts:'M3.5 9a3 3 0 0 1 3-3h11a3 3 0 0 1 3 3v6a3 3 0 0 1-3 3h-11a3 3 0 0 1-3-3zM4 11c4 2 12 2 16 0',
    rotation:'M5 12a7 7 0 0 1 12-4.9M19 12a7 7 0 0 1-12 4.9M17 4v3.5h-3.5M7 20v-3.5h3.5',
    logs:'M6 4.5h12A2.5 2.5 0 0 1 20.5 7v10a2.5 2.5 0 0 1-2.5 2.5H6A2.5 2.5 0 0 1 3.5 17V7A2.5 2.5 0 0 1 6 4.5zM8 10c2.5-1.5 5.5 1.5 8 0M8 14.5h5.5',
    settings:'M12 8.5a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7zM4 12c2-5 6-7.5 8-7.5S18 7 20 12c-2 5-6 7.5-8 7.5S6 17 4 12z',
    trend:'M4 17c3-1 4.5-6 8-5s4.5-5 8-6M16 6h4v4',
    protect:'M12 3c3 2 7 2.5 7 8 0 5-3.5 8.2-7 10-3.5-1.8-7-5-7-10 0-5.5 4-6 7-8z',
    palette:'M12 3c5 0 9 3.6 9 8 0 2.5-2 4-4 4h-1.5c-1 0-1.5.7-1.5 1.6 0 1.4-1 2.4-2.5 2.4C6.8 19 3 15.4 3 11c0-4.4 4-8 9-8z'
  };

  /* 6. CYBER — Neo-Tokyo Slash-Cut Shards + High-Voltage Lightning Angles */
  const CYBER = {
    dashboard:'M3 6l3-3h15v15l-3 3H3zM13 3l-3 9h5l-3 9',
    instances:'M3 5l2-2h16v6l-2 2H3zM3 13l2-2h16v6l-2 2H3zM7 7h3M7 15h3',
    accounts:'M2 7l3-3h17v13l-3 3H2zM2 10h20M14 14h5',
    rotation:'M4 9l4-5h11l-2 3M20 15l-4 5H5l2-3M13 8l-3 4h4l-3 4',
    logs:'M4 3h13l3 3v15H4zM7 9l2.5 2.5L7 14M11.5 14H17',
    settings:'M6 3h12l4 9-4 9H6L2 12zM12 9l3 3-3 3-3-3z',
    trend:'M3 19h18M4 16l5-6 3 3 7-8M15 5h4v4',
    protect:'M4 5l8-3 8 3v7l-8 10-8-10zM13 7l-3 5h4l-3 5',
    power:'M13 2L5 13h6l-1 9 9-11h-6z',
    palette:'M4 3h12l5 5v13H8l-4-4zM9 9h6v6H9z'
  };

  /* 7. INKGOLD — Haute-Horlogerie Art-Deco Filigree & Diamond Lozenges */
  const GOLD = {
    dashboard:'M12 2.5L21.5 12 12 21.5 2.5 12zM12 7v5l3.5 2',
    instances:'M4 5h16v5.5H4zM4 13.5h16V19H4zM12 7.8h.02M12 16.2h.02',
    accounts:'M3.5 6h17v12h-17zM3.5 9.5h17M12 12.2l2 1.8-2 1.8-2-1.8z',
    rotation:'M12 3a9 9 0 0 1 8.5 6M20.5 15A9 9 0 0 1 12 21M12 21a9 9 0 0 1-8.5-6M3.5 9A9 9 0 0 1 12 3M12 8.5l3.5 3.5-3.5 3.5-3.5-3.5z',
    logs:'M5 3.5h14v17H5zM8 8.5h8M8 12h8M8 15.5h5',
    settings:'M12 3l2.6 2.6h3.8v3.8L21 12l-2.6 2.6v3.8h-3.8L12 21l-2.6-2.6H5.6v-3.8L3 12l2.6-2.6V5.6h3.8zM12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6z',
    trend:'M4 18.5h16M5 15.5l4.5-4.5 3 2.5 6-6.5',
    protect:'M12 2.5l7.5 3v6.2c0 4.8-3.2 8-7.5 9.8-4.3-1.8-7.5-5-7.5-9.8V5.5zM12 8.5l3 3.5-3 3.5-3-3.5z',
    cost:'M12 2.5L21.5 12 12 21.5 2.5 12zM9.5 9l2.5 3 2.5-3M9.5 13h5M12 12v4.5',
    palette:'M12 2.5L21.5 12 12 21.5 2.5 12zM12 6.5L17.5 12 12 17.5 6.5 12z'
  };

  /* 8. BOTANICAL — Organic Bamboo-Arch Contours + Jade Leaf Pip */
  const BOT_LEAF = 'M17.5 3c2.4 0 3.7 1.3 3.7 3.7-2.4 0-3.7-1.3-3.7-3.7z';
  const BOTANICAL = {
    dashboard:'M4 12c0-4.4 3.6-8 8-8s8 3.6 8 8v5.5a2.5 2.5 0 0 1-2.5 2.5h-11A2.5 2.5 0 0 1 4 17.5zM8 14c1.6-3.2 6.4-3.2 8 0M12 9v3',
    instances:'M5 6.5C5 5.1 6.1 4 7.5 4h9C17.9 4 19 5.1 19 6.5v3c0 1.4-1.1 2.5-2.5 2.5h-9C6.1 12 5 10.9 5 9.5zm0 8C5 13.1 6.1 12 7.5 12h9c1.4 0 2.5 1.1 2.5 2.5v3c0 1.4-1.1 2.5-2.5 2.5h-9C6.1 20 5 18.9 5 17.5z',
    accounts:'M4 8.5A3.5 3.5 0 0 1 7.5 5h9A3.5 3.5 0 0 1 20 8.5v7a3.5 3.5 0 0 1-3.5 3.5h-9A3.5 3.5 0 0 1 4 15.5zM8 11c2.5 2.2 5.5 2.2 8 0',
    rotation:'M6 12a6 6 0 0 1 10.4-4M18 12a6 6 0 0 1-10.4 4M14 5.5l2.6 2.5-3 .6M10 18.5L7.4 16l3-.6',
    logs:'M6 4h9.5L19 7.5V18a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2zM8 10h8M8 14h6',
    settings:'M12 8.5a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7zM12 3.5v2.2M12 18.3v2.2M3.5 12h2.2M18.3 12h2.2M6 6l1.6 1.6M16.4 16.4L18 18M18 6l-1.6 1.6M7.6 16.4L6 18',
    trend:'M4 18c3-1.5 4-6.5 7.5-6s4.5-4.5 8.5-6.5M4 20h16',
    protect:'M12 3c3.5 2.2 7 2.8 7 8 0 4.8-3.1 8-7 10-3.9-2-7-5.2-7-10 0-5.2 3.5-5.8 7-8zM9 12c1.2 1.2 2.2 2 3 2.6 1.5-2 3-3.6 4.5-4.8',
    palette:'M12 3.5c4.7 0 8.5 3.4 8.5 7.8 0 2.6-1.8 4.2-4 4.2h-1.8c-.8 0-1.4.6-1.4 1.4 0 1.4-1 2.6-2.5 2.6-4.2 0-7.3-3.4-7.3-7.8 0-4.6 3.8-8.2 8.5-8.2z'
  };

  /* 9. OCEANIC — Nautical Sonar Contours + Twin Wave Baseline + Coral Buoy */
  const OC_WAVE = 'M3.5 21.2q4.25-1.5 8.5 0t8.5 0';
  const OCEANIC = {
    dashboard:'M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17zM12 12l4.2-4.2M12 7.5v1M16.5 12h-1M7.5 12h1',
    instances:'M4 6h16v4.5H4zM4 13h16v4.5H4zM7 8.2h2.5M7 15.2h2.5',
    accounts:'M3.5 7.5A2.5 2.5 0 0 1 6 5h12a2.5 2.5 0 0 1 2.5 2.5v8a2.5 2.5 0 0 1-2.5 2.5H6a2.5 2.5 0 0 1-2.5-2.5zM3.5 10h17',
    rotation:'M4.5 11.5a7.5 7.5 0 0 1 13.8-4M19.5 12.5a7.5 7.5 0 0 1-13.8 4M18.5 4.5v3.5H15M5.5 19.5V16H9',
    logs:'M5 4h14v14H5zM8 8.5h8M8 12h8M8 15.2h4.5',
    settings:'M12 4a8 8 0 1 0 0 16 8 8 0 0 0 0-16zM12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6zM12 4v2.5M12 17.5V20',
    trend:'M3.5 16c2.5-4.5 5-4.5 7.5 0s5-5.5 9.5-8.5M16.5 7.5h4v4',
    protect:'M12 3l7.5 3v5.5c0 4.5-3 7.5-7.5 9.2-4.5-1.7-7.5-4.7-7.5-9.2V6zM12 8v5',
    palette:'M12 3.5L20 12l-8 8.5L4 12zM12 7.5v9M8 12h8'
  };

  /* 10. SAKURA — Kyoto Monoline Kamon Crest + Washi Octagon Seal + Blossom Floret */
  const SAK_FLORET = 'M19.2 3.2l.6 1.5 1.5.4-1.2 1 .2 1.6-1.3-.9-1.4.8.3-1.5-1.1-1.1 1.5-.3z';
  const SAKURA = {
    dashboard:'M12 3.5L19 7.8v8.4L12 20.5 5 16.2V7.8zM12 8v4l3 2',
    instances:'M4.5 5.5h15v5h-15zM4.5 13.5h15v5h-15zM12 8h.02M12 16h.02',
    accounts:'M4 6.5h16v11H4zM4 10h16M9 14h6',
    rotation:'M12 4a8 8 0 0 1 7.6 5.5M19.6 14.5A8 8 0 0 1 12 20M12 20a8 8 0 0 1-7.6-5.5M4.4 9.5A8 8 0 0 1 12 4',
    logs:'M5.5 4h13v16h-13zM8.5 8.5h7M8.5 12h7M8.5 15.5h4',
    settings:'M12 4.2l2.4 2 3.2-.4.8 3.1 2.4 2.1-2.4 2.1-.8 3.1-3.2-.4-2.4 2-2.4-2-3.2.4-.8-3.1-2.4-2.1 2.4-2.1.8-3.1 3.2.4zM12 9.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5z',
    trend:'M4 17.5h16M5.5 14.5c2.5-1 4-5.5 6.5-5s4-3.5 6.5-5',
    protect:'M12 3l7.2 2.8v6c0 4.5-3 7.7-7.2 9.4-4.2-1.7-7.2-4.9-7.2-9.4v-6zM9.2 12l2 2 3.6-3.8',
    palette:'M12 4c2 0 3.2 1.8 2.4 3.5 1.8-.8 3.8.5 3.6 2.5-.2 2-2.2 2.8-3.6 2 1.2 1.5.5 3.8-1.4 4.2-1.6.4-2.8-.8-3-2.2-.2 1.4-1.4 2.6-3 2.2-1.9-.4-2.6-2.7-1.4-4.2-1.4.8-3.4 0-3.6-2-.2-2 1.8-3.3 3.6-2.5C8.8 5.8 10 4 12 4z'
  };

  /* 11. SHADCN — Crisp Lucide-style 24x24 Geometric Monoline Set (1.75px round caps/joins) */
  const SHADCN = {
    dashboard:'M3 5a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v5a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2zm10 0a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2a2 2 0 0 1-2 2h-4a2 2 0 0 1-2-2zm0 8a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v6a2 2 0 0 1-2 2h-4a2 2 0 0 1-2-2zM3 16a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z',
    instances:'M4 4h16a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2zm0 9h16a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2v-3a2 2 0 0 1 2-2zm2-5.5h.01M6 16.5h.01M10 7.5h6M10 16.5h6',
    accounts:'M3 7a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2zm0 3.5h18M7 15h3M14 15h3',
    rotation:'M21 12a9 9 0 0 0-9-9 9.75 9.75 0 0 0-6.74 2.74L3 8M3 3v5h5M3 12a9 9 0 0 0 9 9 9.75 9.75 0 0 0 6.74-2.74L21 16M16 16h5v5',
    logs:'M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7zM14 2v5h5M8 13h8M8 17h5M8 9h2',
    settings:'M21 5h-7M10 5H3M21 12h-9M8 12H3M21 19h-5M12 19H3M14 2.5v5M8 9.5v5M16 16.5v5',
    list:'M9 6h11M9 12h11M9 18h11M4 6h.01M4 12h.01M4 18h.01',
    pool:'M12 2.5L2.5 7.5 12 12.5l9.5-5zM2.5 12.5L12 17.5l9.5-5M2.5 17L12 22l9.5-5',
    about:'M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20zm0-6v-4m0-4h.01',
    trend:'M22 7l-8.5 8.5-5-5L2 17M16 7h6v6',
    today:'M8 2v4M16 2v4M5 4h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2zM3 10h18M8 14h.01M12 14h.01M16 14h.01',
    yesterday:'M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8M3 3v5h5M12 7v5l3.5 2',
    protect:'M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1zM9 12l2 2 4-4',
    cup:'M10 2v2M14 2v2M16 8a1 1 0 0 1 1 1v8a4 4 0 0 1-4 4H7a4 4 0 0 1-4-4V9a1 1 0 0 1 1-1h14a4 4 0 1 1 0 8h-1M6 2v2',
    cost:'M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20zM9 8l3 4 3-4M9 13h6M9 16h6M12 12v6',
    balance:'M12 3v18M5 7h14M16 16l3-8 3 8c-.87.65-1.92 1-3 1s-2.13-.35-3-1zM2 16l3-8 3 8c-.87.65-1.92 1-3 1s-2.13-.35-3-1zM7 21h10',
    automation:'M3 5a2 2 0 0 1 2-2h3a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2zm11 11a2 2 0 0 1 2-2h3a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2h-3a2 2 0 0 1-2-2zM6.5 10v5a2 2 0 0 0 2 2H14',
    ddns:'M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20zM2 12h20M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20z',
    notify:'M10.268 21a2 2 0 0 0 3.464 0M3.262 15.326A1 1 0 0 0 4 17h16a1 1 0 0 0 .74-1.673C19.41 13.956 18 12.499 18 8A6 6 0 0 0 6 8c0 4.499-1.411 5.956-2.738 7.326z',
    apikeys:'M2.586 17.414A2 2 0 0 0 2 18.828V21a1 1 0 0 0 1 1h3a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h1a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h.172a2 2 0 0 0 1.414-.586l.814-.814a6.5 6.5 0 1 0-4-4zM16.5 7.5a.5.5 0 1 0 0 .01',
    security:'M5 11h14a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-7a2 2 0 0 1 2-2zM7 11V7a5 5 0 0 1 10 0v4',
    brand:'M5.5 8.5L9 12l-3.5 3.5L2 12zM12 2l3.5 3.5L12 9 8.5 5.5zM18.5 8.5L22 12l-3.5 3.5L15 12zM12 15l3.5 3.5L12 22l-3.5-3.5z',
    privacy:'M10.733 5.076a10.744 10.744 0 0 1 11.205 6.575 1 1 0 0 1 0 .696 10.747 10.747 0 0 1-1.444 2.49M14.084 14.158a3 3 0 0 1-4.242-4.242M17.479 17.499a10.75 10.75 0 0 1-15.417-5.151 1 1 0 0 1 0-.696 10.75 10.75 0 0 1 4.446-5.143M2 2l20 20',
    reveal:'M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0zM12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z',
    sun:'M12 16a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41',
    moon:'M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9z',
    system:'M4 3h16a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2zM8 21h8M12 17v4',
    search:'M11 19a8 8 0 1 0 0-16 8 8 0 0 0 0 16zM21 21l-4.3-4.3',
    logout:'M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9',
    add:'M5 12h14M12 5v14',
    create:'M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20zM8 12h8M12 8v8',
    edit:'M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497zM15 5l4 4',
    save:'M20 6L9 17l-5-5',
    remove:'M3 6h18M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2M10 11v6M14 11v6',
    copy:'M10 8h10a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H10a2 2 0 0 1-2-2V10a2 2 0 0 1 2-2zM4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2',
    close:'M18 6L6 18M6 6l12 12',
    up:'M5 12l7-7 7 7M12 19V5',
    down:'M12 5v14M19 12l-7 7-7-7',
    back:'M12 19l-7-7 7-7M19 12H5',
    sync:'M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8M21 3v5h-5',
    swap:'M8 3L4 7l4 4M4 7h16M16 21l4-4-4-4M20 17H4',
    send:'M14.536 21.686a.5.5 0 0 0 .937-.024l6.5-19a.496.496 0 0 0-.635-.635l-19 6.5a.5.5 0 0 0-.024.937l7.93 3.18a2 2 0 0 1 1.112 1.11zM21.854 2.147l-10.94 10.939',
    power:'M12 2v10M18.4 6.6a9 9 0 1 1-12.77.04',
    stop:'M5 3h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z',
    download:'M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M7 10l5 5 5-5M12 15V3',
    upload:'M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M17 8l-5-5-5 5M12 3v12',
    next:'M5 12h14M12 5l7 7-7 7',
    help:'M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20zM9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3M12 17h.01',
    label:'M12.586 2.586A2 2 0 0 0 11.172 2H4a2 2 0 0 0-2 2v7.172a2 2 0 0 0 .586 1.414l8.704 8.704a2.426 2.426 0 0 0 3.42 0l6.58-6.58a2.426 2.426 0 0 0 0-3.42zM7.5 7.5a.5.5 0 1 0 0 .01',
    speed:'M12 14l4-4M3.34 19a10 10 0 1 1 17.32 0',
    star:'M9.937 15.5A2 2 0 0 0 8.5 14.063l-6.135-1.582a.5.5 0 0 1 0-.962L8.5 9.936A2 2 0 0 0 9.937 8.5l1.582-6.135a.5.5 0 0 1 .963 0L14.063 8.5A2 2 0 0 0 15.5 9.937l6.135 1.581a.5.5 0 0 1 0 .964L15.5 14.063a2 2 0 0 0-1.437 1.437l-1.582 6.135a.5.5 0 0 1-.963 0zM20 3v4M22 5h-4',
    theme:'M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20zM12 18a6 6 0 0 0 0-12v12z',
    palette:'M11 17a4 4 0 0 1-8 0V5a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2zM16.7 13H19a2 2 0 0 1 2 2v4a2 2 0 0 1-2 2H7M7 17h.01M11 8l2.3-2.3a2.4 2.4 0 0 1 3.404.004L18.6 7.6a2.4 2.4 0 0 1 .026 3.434L9.9 19.8'
  };

  function renderIconByTheme(h, rawStyle, rawName, isNav) {
    const style = normalizeStyle(rawStyle);
    const name = rawName || 'star';
    if (style === 'minimal') {
      const s = MIN[name] || MIN.star;
      const kids = [h('path', { d: s[0], fill: 'none', stroke: 'currentColor', 'stroke-width': isNav ? '1.35' : '1.22', 'stroke-linecap': 'square', 'stroke-linejoin': 'miter' })];
      if (s[1] != null) kids.push(h('rect', { x: s[1] - 1.3, y: s[2] - 1.3, width: 2.6, height: 2.6, fill: 'var(--min-signal, #d9381e)', stroke: 'none' }));
      return h('svg', { viewBox: '0 0 24 24', class: 'theme-svg theme-svg-minimal', focusable: 'false', 'aria-hidden': 'true' }, kids);
    }
    if (style === 'tech') {
      const s = TECH[name] || TECH.star;
      const kids = [];
      if (isNav || s[2]) kids.push(h('path', { d: RET, fill: 'none', stroke: 'var(--tech-bracket, currentColor)', 'stroke-width': '1.15', opacity: '0.58' }));
      if (s[1]) kids.push(h('path', { d: s[1], fill: 'currentColor', stroke: 'none', opacity: '0.2' }));
      kids.push(h('path', { d: s[0], fill: 'none', stroke: 'currentColor', 'stroke-width': isNav ? '1.5' : '1.42', 'stroke-linecap': 'butt', 'stroke-linejoin': 'miter' }));
      return h('svg', { viewBox: '0 0 24 24', class: 'theme-svg theme-svg-tech', focusable: 'false', 'aria-hidden': 'true' }, kids);
    }
    if (style === 'flat') {
      const s = FLAT[name] || FLAT.star;
      const bg = isNav ? FLAT_NAV[name] : null;
      const kids = [];
      if (bg) kids.push(h('rect', { x: 1, y: 1, width: 22, height: 22, rx: 5.5, fill: bg, stroke: 'none' }));
      const pFill = bg ? '#FFFFFF' : 'currentColor';
      const sFill = bg ? '#FDE047' : 'var(--flat-sec, #f97316)';
      const cFill = bg || 'var(--flat-cut, var(--panel, #ffffff))';
      const sc = bg ? 'translate(3.4,3.4) scale(0.716)' : undefined;
      const body = [h('path', { d: s[0], fill: pFill, stroke: 'none' })];
      if (s[1]) body.push(h('path', { d: s[1], fill: sFill, stroke: 'none' }));
      if (s[2]) body.push(h('path', { d: s[2], fill: cFill, stroke: 'none' }));
      kids.push(sc ? h('g', { transform: sc }, body) : h('g', null, body));
      return h('svg', { viewBox: '0 0 24 24', class: 'theme-svg theme-svg-flat', focusable: 'false', 'aria-hidden': 'true' }, kids);
    }
    if (style === 'apple') {
      const d = SF[name] || SF.star;
      const plat = isNav ? AP_PLAT[name] : null;
      if (plat) {
        return h('svg', { viewBox: '0 0 24 24', class: 'theme-svg theme-svg-apple is-platter', focusable: 'false', 'aria-hidden': 'true' }, [
          h('rect', { x: 1.5, y: 1.5, width: 21, height: 21, rx: 6, fill: plat, stroke: 'none' }),
          h('rect', { x: 2, y: 2, width: 20, height: 10, rx: 5.5, fill: '#ffffff', opacity: '0.18', stroke: 'none' }),
          h('g', { transform: 'translate(3.1,3.1) scale(0.742)' }, [
            h('path', { d, fill: 'none', stroke: '#ffffff', 'stroke-width': '2.05', 'stroke-linecap': 'round', 'stroke-linejoin': 'round' })
          ])
        ]);
      }
      return h('svg', { viewBox: '0 0 24 24', class: 'theme-svg theme-svg-apple', focusable: 'false', 'aria-hidden': 'true' }, [
        h('path', { d, fill: 'none', stroke: 'currentColor', 'stroke-width': '1.78', 'stroke-linecap': 'round', 'stroke-linejoin': 'round' })
      ]);
    }
    if (style === 'aurora') {
      const d = AURORA[name] || SF[name] || SF.star;
      return h('svg', { viewBox: '0 0 24 24', class: 'theme-svg theme-svg-aurora', focusable: 'false', 'aria-hidden': 'true' }, [
        h('circle', { cx: 11.5, cy: 12.5, r: isNav ? 8.8 : 7.2, fill: 'var(--au-orb, #8b5cf6)', opacity: isNav ? '0.20' : '0.13', stroke: 'none' }),
        h('path', { d, fill: 'none', stroke: 'currentColor', 'stroke-width': '1.65', 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }),
        h('path', { d: AU_STAR, fill: 'var(--au-spark, #ec4899)', stroke: 'none' })
      ]);
    }
    if (style === 'cyber') {
      const d = CYBER[name] || (TECH[name] && TECH[name][0]) || MIN.star[0];
      return h('svg', { viewBox: '0 0 24 24', class: 'theme-svg theme-svg-cyber', focusable: 'false', 'aria-hidden': 'true' }, [
        h('path', { d: 'M1.5 6L6 1.5h4M22.5 18L18 22.5h-4', fill: 'none', stroke: 'var(--cy-sec, #ff0055)', 'stroke-width': '1.5', 'stroke-linecap': 'square' }),
        h('path', { d, fill: 'none', stroke: 'currentColor', 'stroke-width': '1.85', 'stroke-linecap': 'square', 'stroke-linejoin': 'miter' }),
        h('polygon', { points: '18.5,22 22.5,22 22.5,18', fill: 'var(--cy-acc, #fcee0a)', stroke: 'none' })
      ]);
    }
    if (style === 'inkgold') {
      const d = GOLD[name] || (MIN[name] && MIN[name][0]) || SF.star;
      const kids = [];
      if (isNav) {
        kids.push(h('polygon', { points: '12,1.2 22.8,12 12,22.8 1.2,12', fill: 'var(--gold-tint, rgba(212,175,55,0.12))', stroke: 'var(--gold-line, #d4af37)', 'stroke-width': '1.05' }));
      }
      kids.push(h('g', isNav ? { transform: 'translate(3.2,3.2) scale(0.733)' } : null, [
        h('path', { d, fill: 'none', stroke: 'currentColor', 'stroke-width': '1.42', 'stroke-linecap': 'round', 'stroke-linejoin': 'miter' })
      ]));
      kids.push(h('polygon', { points: '19.5,2.2 21.3,4 19.5,5.8 17.7,4', fill: 'var(--gold-line, #d4af37)', stroke: 'none' }));
      return h('svg', { viewBox: '0 0 24 24', class: 'theme-svg theme-svg-inkgold', focusable: 'false', 'aria-hidden': 'true' }, kids);
    }
    if (style === 'botanical') {
      const d = BOTANICAL[name] || SF[name] || SF.star;
      const kids = [];
      if (isNav) {
        kids.push(h('circle', { cx: 12, cy: 12, r: 10.2, fill: 'var(--bot-tint, rgba(45,106,79,0.12))', stroke: 'var(--bot-line, #2d6a4f)', 'stroke-width': '1.05', 'stroke-dasharray': '4 2.2' }));
      }
      kids.push(h('g', isNav ? { transform: 'translate(3.4,3.4) scale(0.716)' } : null, [
        h('path', { d, fill: 'none', stroke: 'currentColor', 'stroke-width': '1.62', 'stroke-linecap': 'round', 'stroke-linejoin': 'round' })
      ]));
      kids.push(h('path', { d: BOT_LEAF, fill: 'var(--bot-leaf, #52b788)', stroke: 'none' }));
      return h('svg', { viewBox: '0 0 24 24', class: 'theme-svg theme-svg-botanical', focusable: 'false', 'aria-hidden': 'true' }, kids);
    }
    if (style === 'oceanic') {
      const d = OCEANIC[name] || (TECH[name] && TECH[name][0]) || SF.star;
      const kids = [];
      if (isNav) {
        kids.push(h('circle', { cx: 12, cy: 12, r: 10.3, fill: 'var(--oc-tint, rgba(14,165,233,0.12))', stroke: 'var(--oc-ring, #0ea5e9)', 'stroke-width': '1.15' }));
      }
      kids.push(h('g', isNav ? { transform: 'translate(3.5,3.2) scale(0.708)' } : { transform: 'translate(0,-0.8) scale(0.95)' }, [
        h('path', { d, fill: 'none', stroke: 'currentColor', 'stroke-width': '1.65', 'stroke-linecap': 'round', 'stroke-linejoin': 'round' })
      ]));
      if (!isNav) kids.push(h('path', { d: OC_WAVE, fill: 'none', stroke: 'var(--oc-ring, #0ea5e9)', 'stroke-width': '1.25', 'stroke-linecap': 'round', opacity: '0.78' }));
      kids.push(h('circle', { cx: 19.6, cy: 4.4, r: 1.55, fill: 'var(--oc-coral, #fb7185)', stroke: 'none' }));
      return h('svg', { viewBox: '0 0 24 24', class: 'theme-svg theme-svg-oceanic', focusable: 'false', 'aria-hidden': 'true' }, kids);
    }
    if (style === 'sakura') {
      const d = SAKURA[name] || (MIN[name] && MIN[name][0]) || SF.star;
      const kids = [];
      if (isNav) {
        kids.push(h('polygon', { points: '7.6,1.6 16.4,1.6 22.4,7.6 22.4,16.4 16.4,22.4 7.6,22.4 1.6,16.4 1.6,7.6', fill: 'var(--sak-tint, rgba(214,69,113,0.11))', stroke: 'var(--sak-blossom, #d64571)', 'stroke-width': '1.05' }));
      }
      kids.push(h('g', isNav ? { transform: 'translate(3.3,3.3) scale(0.725)' } : null, [
        h('path', { d, fill: 'none', stroke: 'currentColor', 'stroke-width': '1.52', 'stroke-linecap': 'round', 'stroke-linejoin': 'round' })
      ]));
      kids.push(h('path', { d: SAK_FLORET, fill: 'var(--sak-blossom, #d64571)', stroke: 'none' }));
      return h('svg', { viewBox: '0 0 24 24', class: 'theme-svg theme-svg-sakura', focusable: 'false', 'aria-hidden': 'true' }, kids);
    }
    if (style === 'shadcn') {
      const d = SHADCN[name] || SHADCN.star;
      return h('svg', { viewBox: '0 0 24 24', class: 'theme-svg theme-svg-shadcn', focusable: 'false', 'aria-hidden': 'true' }, [
        h('path', { d, fill: 'none', stroke: 'currentColor', 'stroke-width': '1.75', 'stroke-linecap': 'round', 'stroke-linejoin': 'round' })
      ]);
    }
    return null;
  }

  function renderSticker(h, style, name) {
    return h('span', {
      class: ['sticker', 'theme-sticker', 'theme-sticker-' + normalizeStyle(style), 'sticker-' + (name || 'star')],
      'aria-hidden': 'true'
    }, [renderIconByTheme(h, style, name, false)]);
  }

  const NavIconComponent = {
    props: { name: String, theme: String },
    render() { return renderIconByTheme(root.Vue.h, this.theme, this.name, true); }
  };

  /* Circular Iris View-Transition & Transition-Suppression Helper */
  let activeVT = null;
  function motionAllowed() {
    if (!root.document) return false;
    if (root.document.querySelector('#app.no-motion')) return false;
    if (root.matchMedia && root.matchMedia('(prefers-reduced-motion: reduce)').matches) return false;
    return true;
  }

  function suppressTransitionsOnce(doc) {
    const html = doc.documentElement;
    html.setAttribute('data-vt-switching', '');
    root.requestAnimationFrame(() => {
      root.requestAnimationFrame(() => html.removeAttribute('data-vt-switching'));
    });
  }

  function runThemeTransition(applyFn, ev) {
    const doc = root.document;
    if (!doc) { applyFn(); return; }
    const hasEvent = ev && (typeof ev.clientX === 'number' || ev.currentTarget);
    if (!hasEvent || !doc.startViewTransition || !motionAllowed() || doc.visibilityState === 'hidden') {
      suppressTransitionsOnce(doc);
      applyFn();
      return;
    }
    let x = ev.clientX, y = ev.clientY;
    if ((!x && !y) && ev.currentTarget && ev.currentTarget.getBoundingClientRect) {
      const rect = ev.currentTarget.getBoundingClientRect();
      x = rect.left + rect.width / 2;
      y = rect.top + rect.height / 2;
    }
    const w = root.innerWidth || 1280, h = root.innerHeight || 800;
    if (!Number.isFinite(x) || !Number.isFinite(y)) { x = w - 56; y = 32; }
    const maxR = Math.ceil(Math.hypot(Math.max(x, w - x), Math.max(y, h - y)));
    const html = doc.documentElement;
    html.style.setProperty('--vt-x', Math.round(x) + 'px');
    html.style.setProperty('--vt-y', Math.round(y) + 'px');
    html.style.setProperty('--vt-r', maxR + 'px');
    if (activeVT) { try { activeVT.skipTransition(); } catch (_) {} }
    html.setAttribute('data-vt-switching', '');
    try {
      const vt = doc.startViewTransition(() => { applyFn(); });
      activeVT = vt;
      vt.finished.finally(() => {
        if (activeVT === vt) activeVT = null;
        html.removeAttribute('data-vt-switching');
      });
    } catch (_) {
      html.removeAttribute('data-vt-switching');
      applyFn();
    }
  }

  /* 12-Theme GPU Ambient Canvas + Spring Micro-Tilt + Interactive Burst Engine */
  const SPOTLIGHT_STYLES = new Set(['classic', 'tech', 'apple', 'aurora', 'inkgold', 'botanical', 'oceanic', 'sakura']);
  let fxBound = false;

  function bindInteractiveFX() {
    if (fxBound || !root.document || !root.addEventListener) return;
    fxBound = true;
    const doc = root.document;
    const html = doc.documentElement;

    /* 1. Pointer Spotlight & Apple Spring-Damped 3D Micro-Tilt */
    let spotRaf = 0, lastEv = null, tiltEl = null;
    let curRx = 0, curRy = 0, tgtRx = 0, tgtRy = 0, tiltRaf = 0;
    const stepTilt = () => {
      curRx += (tgtRx - curRx) * 0.18;
      curRy += (tgtRy - curRy) * 0.18;
      if (tiltEl) {
        tiltEl.style.setProperty('--rx', curRx.toFixed(2) + 'deg');
        tiltEl.style.setProperty('--ry', curRy.toFixed(2) + 'deg');
      }
      if (Math.abs(tgtRx - curRx) > 0.02 || Math.abs(tgtRy - curRy) > 0.02) {
        tiltRaf = root.requestAnimationFrame(stepTilt);
      } else {
        tiltRaf = 0;
        if (!tgtRx && !tgtRy && tiltEl) {
          tiltEl.style.removeProperty('--rx');
          tiltEl.style.removeProperty('--ry');
        }
      }
    };
    const clearTilt = () => {
      tgtRx = 0; tgtRy = 0;
      if (tiltEl && !tiltRaf) tiltRaf = root.requestAnimationFrame(stepTilt);
    };

    /* 2. Shared Lightweight GPU Ambient & Burst Canvas */
    const canvas = doc.createElement('canvas');
    canvas.className = 'theme-fx-canvas';
    canvas.setAttribute('aria-hidden', 'true');
    if (doc.body) doc.body.prepend(canvas);
    const ctx = canvas.getContext && canvas.getContext('2d');
    let cw = 0, ch = 0, dpr = 1, loopId = 0, px = -999, py = -999;
    let lastDraw = 0, lastPtrAt = 0;
    const lowPowerViewport = () => (root.innerWidth || 1280) < 720 || !!root.matchMedia?.('(pointer: coarse)')?.matches;
    const N = 28;
    const pts = Array.from({ length: N }, (_, i) => ({
      x: ((i * 97) % 100) / 100,
      y: ((i * 53) % 100) / 100,
      vx: (((i * 31) % 20) - 10) * 0.00018 || 0.00014,
      vy: (((i * 17) % 20) - 10) * 0.00018 || -0.00015,
      s: 1.2 + (i % 4) * 0.75,
      p: i * 0.65
    }));
    const bursts = [];

    const resize = () => {
      if (!ctx) return;
      cw = root.innerWidth || 1280;
      ch = root.innerHeight || 800;
      dpr = Math.min(root.devicePixelRatio || 1, 1.5);
      canvas.width = Math.round(cw * dpr);
      canvas.height = Math.round(ch * dpr);
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      lastDraw = 0;
    };
    resize();
    root.addEventListener('resize', resize, { passive: true });

    root.addEventListener('pointermove', (ev) => {
      px = ev.clientX; py = ev.clientY;
      lastPtrAt = ev.timeStamp || Date.now();
      if (!motionAllowed() || lowPowerViewport()) return;
      const st = html.getAttribute('data-style') || 'classic';
      if (st === 'minimal' || st === 'shadcn') ensureLoop();
      if (!SPOTLIGHT_STYLES.has(st)) { if (tiltEl) clearTilt(); return; }
      lastEv = ev;
      if (spotRaf) return;
      spotRaf = root.requestAnimationFrame(() => {
        spotRaf = 0;
        const card = lastEv?.target?.closest?.('.bento-card, .inst-card, .auth-showcase, .theme-studio-card');
        if (!card) { clearTilt(); return; }
        const r = card.getBoundingClientRect();
        if (!r.width) return;
        const lx = lastEv.clientX - r.left, ly = lastEv.clientY - r.top;
        card.style.setProperty('--mx', Math.round(lx) + 'px');
        card.style.setProperty('--my', Math.round(ly) + 'px');
        if (st === 'apple' && lastEv.pointerType !== 'touch' && card.matches('.inst-card, .theme-studio-card, .auth-showcase')) {
          if (tiltEl && tiltEl !== card) {
            tiltEl.style.removeProperty('--rx');
            tiltEl.style.removeProperty('--ry');
          }
          tiltEl = card;
          tgtRy = ((lx / r.width) - 0.5) * 3.8;
          tgtRx = (0.5 - (ly / r.height)) * 3.8;
          if (!tiltRaf) tiltRaf = root.requestAnimationFrame(stepTilt);
        } else if (tiltEl) {
          clearTilt();
        }
      });
    }, { passive: true });

    /* Pointer movement can stop without a final move event when the cursor
       leaves the viewport. Clear the last card state so tilt and coordinate
       highlights never remain stuck after a fast drag or tab switch. */
    root.addEventListener('pointerout', (ev) => {
      if (ev.relatedTarget) return;
      px = -999; py = -999; lastEv = null;
      clearTilt();
      if (tiltEl) {
        tiltEl.style.removeProperty('--rx');
        tiltEl.style.removeProperty('--ry');
        tiltEl = null;
      }
    }, { passive: true });

    root.addEventListener('pointerdown', (ev) => {
      if (!ctx || !motionAllowed()) return;
      const btn = ev.target?.closest?.('button, .inst-card, .style-option, .theme-studio-card');
      if (!btn || btn.disabled) return;
      const st = html.getAttribute('data-style') || 'classic';
      if (st === 'minimal' || st === 'shadcn') return;
      const palette = st === 'flat' ? ['#2563eb', '#f97316', '#10b981', '#eab308', '#7c3aed']
        : st === 'classic' ? ['#ffb36b', '#f2c3a0', '#d96f41', '#72b7a5']
        : st === 'cyber' ? ['#fcee0a', '#ff0055', '#00f0ff']
        : st === 'aurora' ? ['#a855f7', '#ec4899', '#06b6d4']
        : st === 'inkgold' ? ['#d4af37', '#f3e5ab', '#b88924']
        : st === 'tech' ? ['#00e5ff', '#00f59b', '#38bdf8']
        : st === 'botanical' ? ['#2d6a4f', '#52b788', '#c97b4b']
        : st === 'oceanic' ? ['#0ea5e9', '#22d3ee', '#fb7185']
        : st === 'sakura' ? ['#d64571', '#f472b6', '#e6b86a']
        : ['#007aff', '#5856d6', '#34c759'];
      const count = st === 'flat' ? 7 : 5;
      for (let i = 0; i < count; i++) {
        const ang = (Math.PI * 2 * i) / count + (st === 'flat' ? 0.25 : Math.random() * 0.4);
        const spd = (st === 'flat' ? 2.1 : 1.5) + (i % 3) * 0.65;
        bursts.push({
          x: ev.clientX, y: ev.clientY,
          vx: Math.cos(ang) * spd, vy: Math.sin(ang) * spd,
          life: 1, dec: st === 'flat' ? 0.042 : 0.05,
          c: palette[i % palette.length], shape: i % 3, st
        });
      }
      lastDraw = 0;
      ensureLoop();
    }, { passive: true });

    const drawFrame = (now) => {
      loopId = 0;
      if (!ctx || doc.hidden || !motionAllowed()) {
        if (ctx) ctx.clearRect(0, 0, cw, ch);
        return;
      }
      if (lowPowerViewport()) {
        ctx.clearRect(0, 0, cw, ch);
        return;
      }
      const st = html.getAttribute('data-style') || 'classic';
      const ambient = st === 'classic' || st === 'tech' || st === 'aurora' || st === 'cyber' || st === 'inkgold' || st === 'apple' || st === 'botanical' || st === 'oceanic' || st === 'sakura' || st === 'shadcn';
      const activeInteractive = bursts.length > 0 || (now - lastPtrAt < 320 && (st === 'tech' || st === 'minimal' || st === 'shadcn'));
      /* Adaptive frame pacing: 60fps during bursts/pointer tracking, ~26fps (38ms) during passive ambient drift */
      const minGap = activeInteractive ? 14 : 38;
      if (lastDraw && now - lastDraw < minGap && (ambient || bursts.length > 0)) {
        loopId = root.requestAnimationFrame(drawFrame);
        return;
      }
      const dt = lastDraw ? Math.min(2.6, Math.max(0.5, (now - lastDraw) / 16.67)) : 1;
      lastDraw = now;

      const dark = html.getAttribute('data-theme') === 'dark';
      ctx.clearRect(0, 0, cw, ch);
      const t = now * 0.001;

      if (st === 'classic') {
        ctx.save();
        for (let i = 0; i < 18; i++) {
          const p = pts[i];
          p.y = (p.y - (0.00017 + (i % 3) * 0.00008) * dt + 1) % 1;
          p.x = (p.x + Math.sin(t * 0.34 + p.p) * 0.00018 * dt + 1) % 1;
          const x = (p.x + Math.sin(t * 0.42 + p.p) * 0.014) * cw;
          const y = p.y * ch;
          const al = (0.12 + 0.14 * (0.5 + 0.5 * Math.sin(t * 1.15 + p.p))) * (dark ? 1.05 : 0.7);
          ctx.fillStyle = i % 4 === 0 ? `rgba(217,111,65,${al})` : i % 3 === 0 ? `rgba(114,183,165,${al})` : `rgba(255,179,107,${al})`;
          ctx.save();
          ctx.translate(x, y);
          ctx.rotate(Math.sin(t * 0.45 + p.p) * 0.45);
          ctx.beginPath();
          ctx.arc(0, 0, Math.max(1.4, p.s * 0.72), 0, Math.PI * 2);
          ctx.fill();
          if (i % 5 === 0) {
            ctx.strokeStyle = `rgba(255,245,224,${al * 0.9})`;
            ctx.lineWidth = 0.8;
            ctx.beginPath();
            ctx.moveTo(-p.s * 2.2, 0); ctx.lineTo(p.s * 2.2, 0);
            ctx.moveTo(0, -p.s * 2.2); ctx.lineTo(0, p.s * 2.2);
            ctx.stroke();
          }
          ctx.restore();
        }
        ctx.restore();
      } else if (st === 'tech') {
        const col = dark ? '0,229,255' : '0,102,214';
        const sec = dark ? '0,245,155' : '0,135,90';
        const rx = cw * 0.86, ry = 132, rr = Math.min(118, cw * 0.12);
        ctx.save();
        ctx.strokeStyle = `rgba(${col},${dark ? 0.11 : 0.08})`;
        ctx.lineWidth = 1;
        [0.45, 0.75, 1].forEach((k) => { ctx.beginPath(); ctx.arc(rx, ry, rr * k, 0, Math.PI * 2); ctx.stroke(); });
        const sw = (t * 0.85) % (Math.PI * 2);
        const rg = ctx.createConicGradient ? ctx.createConicGradient(sw, rx, ry) : null;
        if (rg) {
          rg.addColorStop(0, `rgba(${col},${dark ? 0.16 : 0.1})`);
          rg.addColorStop(0.14, 'rgba(0,0,0,0)');
          rg.addColorStop(1, 'rgba(0,0,0,0)');
          ctx.fillStyle = rg;
          ctx.beginPath(); ctx.arc(rx, ry, rr, 0, Math.PI * 2); ctx.fill();
        }
        for (let i = 0; i < 22; i++) {
          const p = pts[i];
          p.x = (p.x + p.vx * dt + 1) % 1; p.y = (p.y + p.vy * dt + 1) % 1;
          const x1 = p.x * cw, y1 = p.y * ch;
          for (let j = i + 1; j < 22; j++) {
            const q = pts[j], dx = x1 - q.x * cw, dy = y1 - q.y * ch, d2 = dx * dx + dy * dy;
            if (d2 < 15600) {
              ctx.strokeStyle = `rgba(${col},${(1 - d2 / 15600) * (dark ? 0.14 : 0.09)})`;
              ctx.beginPath(); ctx.moveTo(x1, y1); ctx.lineTo(q.x * cw, q.y * ch); ctx.stroke();
            }
          }
          const mdx = x1 - px, mdy = y1 - py, md2 = mdx * mdx + mdy * mdy;
          if (md2 < 24000) {
            ctx.strokeStyle = `rgba(${sec},${(1 - md2 / 24000) * 0.24})`;
            ctx.beginPath(); ctx.moveTo(x1, y1); ctx.lineTo(px, py); ctx.stroke();
          }
          ctx.fillStyle = `rgba(${i % 4 === 0 ? sec : col},${dark ? 0.38 : 0.26})`;
          ctx.fillRect(x1 - 1.3, y1 - 1.3, 2.6, 2.6);
        }
        ctx.restore();
      } else if (st === 'aurora') {
        ctx.save();
        const bands = [
          { c: dark ? 'rgba(139,92,246,0.12)' : 'rgba(124,58,237,0.08)', y: 0.16, a: 34, f: 0.7 },
          { c: dark ? 'rgba(236,72,153,0.10)' : 'rgba(236,72,153,0.06)', y: 0.26, a: 28, f: 0.95 },
          { c: dark ? 'rgba(6,182,212,0.10)' : 'rgba(6,182,212,0.06)', y: 0.34, a: 24, f: 0.55 }
        ];
        bands.forEach((b, bi) => {
          ctx.beginPath();
          ctx.moveTo(0, 0);
          for (let x = 0; x <= cw; x += 52) {
            const yy = ch * b.y + Math.sin(x * 0.0032 + t * b.f + bi) * b.a + Math.cos(x * 0.0017 - t * 0.4) * 16;
            ctx.lineTo(x, yy);
          }
          ctx.lineTo(cw, 0); ctx.closePath();
          ctx.fillStyle = b.c; ctx.fill();
        });
        for (let i = 0; i < 20; i++) {
          const p = pts[i];
          p.y = (p.y - 0.00028 * dt + 1) % 1;
          const x = (p.x + Math.sin(t * 0.6 + p.p) * 0.012) * cw, y = p.y * ch;
          const al = (0.2 + 0.25 * Math.sin(t * 1.8 + p.p)) * (dark ? 1 : 0.65);
          ctx.fillStyle = i % 2 ? `rgba(236,72,153,${al})` : `rgba(167,139,250,${al})`;
          ctx.beginPath(); ctx.arc(x, y, p.s, 0, Math.PI * 2); ctx.fill();
        }
        ctx.restore();
      } else if (st === 'cyber') {
        /* Zero-allocation two-tier neon rain (avoids 26 CanvasGradient allocs per frame) */
        ctx.save();
        ctx.lineWidth = 1.35;
        const tailAlpha = dark ? 0.14 : 0.09;
        const headAlpha = dark ? 0.38 : 0.24;
        for (let i = 0; i < 24; i++) {
          const p = pts[i];
          p.y = (p.y + (0.0022 + (i % 4) * 0.0007) * dt) % 1;
          const x = p.x * cw, y = p.y * ch, len = 14 + (i % 4) * 9;
          const rgb = i % 3 === 0 ? '0,240,255' : i % 3 === 1 ? '255,0,85' : '252,238,10';
          ctx.strokeStyle = `rgba(${rgb},${tailAlpha})`;
          ctx.beginPath(); ctx.moveTo(x, y - len); ctx.lineTo(x, y - len * 0.35); ctx.stroke();
          ctx.strokeStyle = `rgba(${rgb},${headAlpha})`;
          ctx.beginPath(); ctx.moveTo(x, y - len * 0.35); ctx.lineTo(x, y); ctx.stroke();
        }
        ctx.restore();
      } else if (st === 'inkgold') {
        ctx.save();
        for (let i = 0; i < 22; i++) {
          const p = pts[i];
          p.y = (p.y - 0.00024 * dt + 1) % 1;
          const x = (p.x + Math.sin(t * 0.5 + p.p) * 0.008) * cw, y = p.y * ch;
          const tw = (0.14 + 0.22 * (0.5 + 0.5 * Math.sin(t * 1.5 + p.p))) * (dark ? 1.15 : 0.75);
          ctx.fillStyle = `rgba(212,175,55,${tw})`;
          ctx.save(); ctx.translate(x, y); ctx.rotate(Math.PI / 4);
          ctx.fillRect(-p.s * 0.8, -p.s * 0.8, p.s * 1.6, p.s * 1.6);
          ctx.restore();
        }
        ctx.restore();
      } else if (st === 'apple') {
        ctx.save();
        const orbs = [
          { x: cw * (0.18 + 0.05 * Math.sin(t * 0.28)), y: ch * (0.16 + 0.04 * Math.cos(t * 0.22)), r: 220, c: dark ? 'rgba(10,132,255,0.09)' : 'rgba(0,122,255,0.06)' },
          { x: cw * (0.82 + 0.04 * Math.cos(t * 0.24)), y: ch * (0.24 + 0.05 * Math.sin(t * 0.3)), r: 200, c: dark ? 'rgba(191,90,242,0.08)' : 'rgba(88,86,214,0.05)' }
        ];
        orbs.forEach((o) => {
          const g = ctx.createRadialGradient(o.x, o.y, 0, o.x, o.y, o.r);
          g.addColorStop(0, o.c); g.addColorStop(1, 'rgba(0,0,0,0)');
          ctx.fillStyle = g; ctx.beginPath(); ctx.arc(o.x, o.y, o.r, 0, Math.PI * 2); ctx.fill();
        });
        ctx.restore();
      } else if (st === 'botanical') {
        ctx.save();
        for (let i = 0; i < 18; i++) {
          const p = pts[i];
          p.y = (p.y - 0.00019 * dt + 1) % 1;
          const x = (p.x + Math.sin(t * 0.45 + p.p) * 0.015) * cw, y = p.y * ch;
          const al = (0.14 + 0.16 * (0.5 + 0.5 * Math.sin(t * 1.1 + p.p))) * (dark ? 1.1 : 0.72);
          ctx.fillStyle = i % 3 === 0 ? `rgba(201,123,75,${al})` : `rgba(82,183,136,${al})`;
          ctx.save(); ctx.translate(x, y); ctx.rotate(Math.sin(t * 0.6 + p.p) * 0.7 + 0.4);
          ctx.beginPath(); ctx.ellipse(0, 0, p.s * 1.9, p.s * 0.85, 0, 0, Math.PI * 2); ctx.fill();
          ctx.restore();
        }
        ctx.restore();
      } else if (st === 'oceanic') {
        ctx.save();
        const col = dark ? '34,211,238' : '3,105,161';
        const sx = cw * 0.88, sy = 148;
        ctx.strokeStyle = `rgba(${col},${dark ? 0.11 : 0.07})`;
        ctx.lineWidth = 1;
        const pulse = (t * 0.35) % 1;
        [0.35, 0.7, pulse].forEach((k) => {
          ctx.beginPath(); ctx.arc(sx, sy, Math.max(8, k * 124), 0, Math.PI * 2); ctx.stroke();
        });
        for (let i = 0; i < 20; i++) {
          const p = pts[i];
          p.y = (p.y - (0.00028 + (i % 3) * 0.00012) * dt + 1) % 1;
          const x = (p.x + Math.sin(t * 0.7 + p.p) * 0.009) * cw, y = p.y * ch;
          const al = (0.14 + 0.16 * Math.sin(t * 1.4 + p.p)) * (dark ? 1 : 0.62);
          ctx.strokeStyle = i % 5 === 0 ? `rgba(251,113,133,${al})` : `rgba(${col},${al})`;
          ctx.beginPath(); ctx.arc(x, y, p.s * 1.15, 0, Math.PI * 2); ctx.stroke();
        }
        ctx.restore();
      } else if (st === 'sakura') {
        ctx.save();
        for (let i = 0; i < 18; i++) {
          const p = pts[i];
          p.y = (p.y + (0.00032 + (i % 3) * 0.0001) * dt) % 1;
          p.x = (p.x + 0.00012 * dt) % 1;
          const x = (p.x + Math.sin(t * 0.65 + p.p) * 0.018) * cw, y = p.y * ch;
          const al = (0.16 + 0.16 * (0.5 + 0.5 * Math.sin(t * 1.2 + p.p))) * (dark ? 1.0 : 0.75);
          ctx.fillStyle = i % 5 === 0 ? `rgba(230,184,106,${al})` : `rgba(244,114,182,${al})`;
          ctx.save(); ctx.translate(x, y); ctx.rotate(t * 0.5 + p.p);
          ctx.beginPath(); ctx.ellipse(0, 0, p.s * 1.7, p.s * 0.95, 0, 0, Math.PI * 2); ctx.fill();
          ctx.restore();
        }
        ctx.restore();
      } else if (st === 'shadcn') {
        /* Ultra-subtle architectural zinc dot-grid with gentle breathing coordinate nodes & pointer focus */
        ctx.save();
        const step = 36;
        const rgb = dark ? '250,250,250' : '24,24,27';
        const baseAl = dark ? 0.05 : 0.045;
        ctx.fillStyle = `rgba(${rgb},${baseAl})`;
        for (let gx = step * 0.5; gx < cw; gx += step) {
          for (let gy = step * 0.5; gy < ch; gy += step) {
            ctx.fillRect(gx - 0.65, gy - 0.65, 1.3, 1.3);
          }
        }
        /* Three gentle breathing coordinate nodes snapped to the architectural grid */
        const anchors = [
          [0.18, 0.24, 0],
          [0.82, 0.20, 2.1],
          [0.74, 0.72, 4.2]
        ];
        ctx.lineWidth = 1;
        for (let i = 0; i < anchors.length; i++) {
          const a = anchors[i];
          const nx = Math.round((cw * a[0]) / step) * step + step * 0.5;
          const ny = Math.round((ch * a[1]) / step) * step + step * 0.5;
          const breath = 0.5 + 0.5 * Math.sin(t * 0.75 + a[2]);
          const al = (dark ? 0.07 : 0.06) + breath * (dark ? 0.14 : 0.11);
          ctx.strokeStyle = `rgba(${rgb},${al})`;
          ctx.beginPath();
          ctx.moveTo(nx - 5, ny); ctx.lineTo(nx + 5, ny);
          ctx.moveTo(nx, ny - 5); ctx.lineTo(nx, ny + 5);
          ctx.stroke();
          ctx.fillStyle = `rgba(${rgb},${al * 1.3})`;
          ctx.fillRect(nx - 1.25, ny - 1.25, 2.5, 2.5);
        }
        /* Restrained pointer coordinate highlight when cursor is inside viewport */
        if (px > 0 && py > 0 && px < cw && py < ch) {
          const r = 132, r2 = r * r;
          const sx = Math.max(step * 0.5, Math.floor((px - r) / step) * step + step * 0.5);
          const sy = Math.max(step * 0.5, Math.floor((py - r) / step) * step + step * 0.5);
          for (let gx = sx; gx <= px + r && gx < cw; gx += step) {
            for (let gy = sy; gy <= py + r && gy < ch; gy += step) {
              const d2 = (gx - px) * (gx - px) + (gy - py) * (gy - py);
              if (d2 < r2) {
                const k = 1 - Math.sqrt(d2) / r;
                const al = k * k * (dark ? 0.24 : 0.18);
                ctx.fillStyle = `rgba(${rgb},${al})`;
                ctx.fillRect(gx - 1.15, gy - 1.15, 2.3, 2.3);
              }
            }
          }
          const nearX = Math.round((px - step * 0.5) / step) * step + step * 0.5;
          const nearY = Math.round((py - step * 0.5) / step) * step + step * 0.5;
          ctx.strokeStyle = `rgba(${rgb},${dark ? 0.22 : 0.16})`;
          ctx.beginPath();
          ctx.moveTo(nearX - 4.5, nearY); ctx.lineTo(nearX + 4.5, nearY);
          ctx.moveTo(nearX, nearY - 4.5); ctx.lineTo(nearX, nearY + 4.5);
          ctx.stroke();
        }
        ctx.restore();
      } else if (st === 'minimal' && px > 0 && py > 0) {
        ctx.save();
        ctx.fillStyle = dark ? '#ff5630' : '#d9381e';
        ctx.fillRect(px - 4, 0, 8, 2);
        ctx.fillRect(0, py - 4, 2, 8);
        ctx.restore();
      }

      /* Interactive click bursts (Bauhaus pop, Cyber shards, Aurora/Tech/Gold sparks) */
      for (let i = bursts.length - 1; i >= 0; i--) {
        const b = bursts[i];
        b.x += b.vx * dt; b.y += b.vy * dt; b.vx *= Math.pow(0.94, dt); b.vy *= Math.pow(0.94, dt); b.life -= b.dec * dt;
        if (b.life <= 0) { bursts.splice(i, 1); continue; }
        ctx.save();
        ctx.globalAlpha = Math.max(0, b.life);
        ctx.fillStyle = b.c;
        ctx.translate(b.x, b.y);
        const sz = (b.st === 'flat' ? 4.2 : 2.8) * (0.5 + b.life * 0.6);
        if (b.shape === 0) { ctx.beginPath(); ctx.arc(0, 0, sz, 0, Math.PI * 2); ctx.fill(); }
        else if (b.shape === 1) { ctx.fillRect(-sz, -sz, sz * 2, sz * 2); }
        else { ctx.beginPath(); ctx.moveTo(0, -sz * 1.2); ctx.lineTo(sz, sz); ctx.lineTo(-sz, sz); ctx.closePath(); ctx.fill(); }
        ctx.restore();
      }

      if (ambient || bursts.length > 0) loopId = root.requestAnimationFrame(drawFrame);
    };

    const ensureLoop = () => {
      if (!loopId && ctx && !doc.hidden && motionAllowed() && !lowPowerViewport()) {
        lastDraw = 0;
        loopId = root.requestAnimationFrame(drawFrame);
      }
    };
    doc.addEventListener('visibilitychange', () => {
      if (doc.hidden && loopId) { root.cancelAnimationFrame(loopId); loopId = 0; }
      else ensureLoop();
    });
    if (typeof MutationObserver !== 'undefined') {
      const mo = new MutationObserver(() => { lastDraw = 0; ensureLoop(); });
      mo.observe(html, { attributes: true, attributeFilter: ['data-style', 'data-theme'] });
      const appEl = doc.getElementById('app');
      if (appEl) mo.observe(appEl, { attributes: true, attributeFilter: ['class'] });
    }
    ensureLoop();
  }

  return { THEMES, normalizeStyle, getThemeMeta, renderSticker, renderIconByTheme, NavIconComponent, bindInteractiveFX, runThemeTransition };
});
