let state = null;
let selectedKeys = new Set();
let activeTab = 'trigger';
let lightSide = false;
let customSlot = 0;
let travelES = null;
let liveClearTimer = null;
let suppressNextKeyClick = false;
let activePreset = null;

const SWATCHES = [
  '#ff2a2a', '#ff6a00', '#ffb800', '#ffe600', '#66e000',
  '#00d67a', '#00d9ff', '#1e88ff', '#3b5bff', '#7b3eff',
  '#cc33ff', '#ff2e93', '#ffffff', '#000000'
];

const PRESETS = {
  fps:      { travelMM: 0.2, rt: true,  separate: false, rt1MM: 0.15, rt2MM: 0.15, nameKey: 'presetFps' },
  balanced: { travelMM: 1.0, rt: true,  separate: false, rt1MM: 0.30, rt2MM: 0.30, nameKey: 'presetBalanced' },
  typing:   { travelMM: 2.0, rt: false, separate: false, rt1MM: 0.30, rt2MM: 0.30, nameKey: 'presetTyping' },
};

function $(id) { return document.getElementById(id); }

function showToast(msg) {
  const el = $('toast');
  el.textContent = msg;
  el.classList.remove('hidden');
  clearTimeout(showToast._t);
  showToast._t = setTimeout(() => el.classList.add('hidden'), 2600);
}

function rgbToHex(c) {
  if (!c) return '#f97316';
  const h = (n) => Math.max(0, Math.min(255, n | 0)).toString(16).padStart(2, '0');
  return '#' + h(c.r) + h(c.g) + h(c.b);
}

function hexToRgb(hex) {
  const m = /^#?([0-9a-f]{6})$/i.exec(hex || '');
  if (!m) return { r: 249, g: 115, b: 22 };
  const n = parseInt(m[1], 16);
  return { r: (n >> 16) & 255, g: (n >> 8) & 255, b: n & 255 };
}

function unitMM() {
  return (state && state.triggerSpec && state.triggerSpec.unitMM) ? state.triggerSpec.unitMM : 0.01;
}

function maxTravelRaw() {
  return (state && state.triggerSpec && state.triggerSpec.maxTravel) ? state.triggerSpec.maxTravel : 340;
}

function decimals() {
  return unitMM() >= 0.1 ? 1 : 2;
}

function fmtMM(raw) {
  return (raw * unitMM()).toFixed(decimals()) + ' mm';
}

function mmToRaw(mm, minVal, maxVal) {
  const r = Math.round(mm / unitMM());
  return Math.max(minVal, Math.min(maxVal, r));
}

async function api(path, method = 'GET', body = null) {
  const opts = { method, headers: {} };
  if (body !== null) {
    opts.headers['Content-Type'] = 'application/json';
    opts.body = JSON.stringify(body);
  }
  const res = await fetch(path, opts);
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || ('HTTP ' + res.status));
  return data;
}

async function loadState() {
  try {
    state = await api('/api/state');
    renderAll();
  } catch (e) {
    showToast(t('errorPrefix') + e.message);
  }
}

function renderAll() {
  applyStaticTranslations();
  renderLanguagePanel();
  if (!state) return;
  renderHeader();
  renderKeyboard();
  renderTriggerPanel();
  renderRGBPanel();
  renderDevicePanel();
  updateTesterLabels();
}

function renderHeader() {
  const dot = $('statusDot');
  const sub = $('deviceSubtitle');
  const errBanner = $('errorBanner');

  if (state.connected && state.identity) {
    dot.className = 'status-dot online';
    const name = (state.layout && state.layout.name) ? state.layout.name : state.identity.product;
    sub.textContent = state.identity.version ? `${name} · v${state.identity.version}` : name;
    errBanner.classList.add('hidden');
  } else {
    dot.className = 'status-dot offline';
    sub.textContent = t('disconnected');
    errBanner.textContent = state.error || t('disconnectedBanner');
    errBanner.classList.remove('hidden');
  }

  if (state.info) {
    $('modeBadge').textContent = state.info.triModeName || 'USB';
    const bat = $('batteryBadge');
    if (state.info.battery > 0 || state.info.charging) {
      bat.textContent = state.info.charging ? t('charging') : (state.info.battery + '%');
      bat.classList.remove('hidden');
    } else {
      bat.classList.add('hidden');
    }
  }

  const pg = $('profileGroup');
  if (state.profileIndex < 0) {
    pg.classList.add('hidden');
  } else {
    pg.classList.remove('hidden');
    pg.querySelectorAll('.profile-btn').forEach(btn => {
      const idx = parseInt(btn.dataset.profile, 10);
      btn.classList.toggle('active', state.profileIndex === idx);
    });
  }
}

function updateBoardVisibility() {
  const showTab = activeTab === 'trigger' || activeTab === 'rgb';
  const hasLayout = !!(state && state.layout && state.layout.keys && state.layout.keys.length > 0);
  $('keyboardStage').classList.toggle('hidden', !(showTab && hasLayout));
}

function renderKeyboard() {
  updateBoardVisibility();
  const canvas = $('kbCanvas');
  const wrap = $('kbWrap');
  canvas.innerHTML = '';
  if (!state || !state.layout || !state.layout.keys) return;

  const baseW = state.layout.width || 625.5;
  const baseH = state.layout.height || 217;
  const availW = Math.max(480, wrap.clientWidth - 36);
  const scale = Math.min(1.62, availW / baseW);

  canvas.style.width = (baseW * scale) + 'px';
  canvas.style.height = (baseH * scale) + 'px';

  const customMap = customSlot === 0 ? (state.customLight0 || {}) : (state.customLight1 || {});
  const showCustom = activeTab === 'rgb' && !lightSide && state.light && state.light.mode === 10;

  for (const k of state.layout.keys) {
    if (['RotaryKnob', 'SideKnob', 'IdlerWheel', 'IdlerWheelV'].includes(k.code)) continue;
    const el = document.createElement('div');
    el.className = 'keycap' + (selectedKeys.has(k.index) ? ' selected' : '');
    el.dataset.index = k.index;
    el.style.left = (k.x * scale) + 'px';
    el.style.top = (k.y * scale) + 'px';
    el.style.width = (k.width * scale) + 'px';
    el.style.height = (k.height * scale) + 'px';

    const trig = state.triggers ? state.triggers[k.index] : null;
    const mmTxt = trig ? (trig.travel * unitMM()).toFixed(decimals()) : '';
    const rtTxt = (trig && trig.mode > 0) ? 'RT' : '';

    el.innerHTML = `<span class="keycap-name">${k.name}</span><span class="keycap-sub"><span>${mmTxt}</span><span class="keycap-rt">${rtTxt}</span></span>`;

    if (showCustom && customMap[k.index]) {
      const c = customMap[k.index];
      const led = document.createElement('span');
      led.className = 'keycap-led';
      led.style.background = rgbToHex(c);
      el.appendChild(led);
    }

    el.addEventListener('click', (ev) => {
      ev.stopPropagation();
      if (suppressNextKeyClick) {
        suppressNextKeyClick = false;
        return;
      }
      if (selectedKeys.has(k.index)) {
        selectedKeys.delete(k.index);
      } else {
        selectedKeys.add(k.index);
        syncSlidersFromSelectedKey(k.index);
      }
      updateSelectionUI();
    });

    canvas.appendChild(el);
  }
  updateSelectionUI();
}

function updateSelectionUI() {
  const n = selectedKeys.size;
  if (n === 0) {
    $('selectionCount').textContent = t('selectPrompt');
    $('btnApplyTrigger').textContent = t('applySelectFirst');
  } else if (n === 1) {
    $('selectionCount').textContent = t('selectedCount', { n });
    $('btnApplyTrigger').textContent = t('applyToKey');
  } else {
    $('selectionCount').textContent = t('selectedCountPlural', { n });
    $('btnApplyTrigger').textContent = t('applyToKeys', { n });
  }
  document.querySelectorAll('.keycap').forEach(el => {
    const idx = parseInt(el.dataset.index, 10);
    el.classList.toggle('selected', selectedKeys.has(idx));
  });
}

function updateSwitchDiagram() {
  const maxRaw = maxTravelRaw();
  const travel = parseInt($('sliderTravel').value, 10) || 0;
  const dbTop = parseInt($('sliderDbTop').value, 10) || 0;
  const dbBot = parseInt($('sliderDbBottom').value, 10) || 0;

  const pct = Math.max(0, Math.min(100, (travel / maxRaw) * 100));
  const topPct = Math.max(0, Math.min(35, (dbTop / maxRaw) * 100));
  const botPct = Math.max(0, Math.min(35, (dbBot / maxRaw) * 100));

  $('vizMarker').style.top = pct.toFixed(1) + '%';
  $('vizMarkerVal').textContent = (travel * unitMM()).toFixed(decimals());
  $('vizDzTop').style.height = topPct.toFixed(1) + '%';
  $('vizDzBot').style.height = botPct.toFixed(1) + '%';
}

function clearActivePreset() {
  activePreset = null;
  document.querySelectorAll('.preset-btn').forEach(b => b.classList.remove('active'));
}

function applyPresetToControls(key) {
  const p = PRESETS[key];
  if (!p) return;
  const sT = $('sliderTravel');
  const s1 = $('sliderRT1');
  const s2 = $('sliderRT2');

  const travelRaw = mmToRaw(p.travelMM, parseInt(sT.min, 10), parseInt(sT.max, 10));
  const rt1Raw = mmToRaw(p.rt1MM, parseInt(s1.min, 10), parseInt(s1.max, 10));
  const rt2Raw = mmToRaw(p.rt2MM, parseInt(s2.min, 10), parseInt(s2.max, 10));

  sT.value = travelRaw;
  $('valTravel').textContent = fmtMM(travelRaw);
  $('chkRT').checked = p.rt;
  $('chkSeparateRT').checked = p.separate;
  s1.value = rt1Raw;
  $('valRT1').textContent = fmtMM(rt1Raw);
  s2.value = rt2Raw;
  $('valRT2').textContent = fmtMM(rt2Raw);

  activePreset = key;
  document.querySelectorAll('.preset-btn').forEach(b => b.classList.toggle('active', b.dataset.preset === key));
  updateRTVisibility();
  updateSwitchDiagram();
  showToast(t('presetLoaded', { name: t(p.nameKey) }));
}

function syncSlidersFromSelectedKey(idx) {
  clearActivePreset();
  if (state.triggers && state.triggers[idx]) {
    const tr = state.triggers[idx];
    $('sliderTravel').value = tr.travel;
    $('valTravel').textContent = fmtMM(tr.travel);
    $('chkRT').checked = tr.mode > 0;
    $('chkSeparateRT').checked = tr.mode === 0x0D;
    if (tr.interval1 > 0) {
      $('sliderRT1').value = tr.interval1;
      $('valRT1').textContent = fmtMM(tr.interval1);
    }
    if (tr.interval2 > 0) {
      $('sliderRT2').value = tr.interval2;
      $('valRT2').textContent = fmtMM(tr.interval2);
    }
    updateRTVisibility();
  }
  if (state.deadband && state.deadband[idx]) {
    const db = state.deadband[idx];
    $('sliderDbTop').value = db.top;
    $('valDbTop').textContent = fmtMM(db.top);
    $('sliderDbBottom').value = db.bottom;
    $('valDbBottom').textContent = fmtMM(db.bottom);
  }
  updateSwitchDiagram();
}

function renderTriggerPanel() {
  const spec = state.triggerSpec || { minTravel: 1, maxTravel: 340, unitMM: 0.01 };
  const sT = $('sliderTravel');
  sT.min = Math.max(1, spec.minTravel);
  sT.max = Math.max(10, spec.maxTravel);

  $('tickMin').textContent = fmtMM(parseInt(sT.min, 10));
  $('tickMax').textContent = fmtMM(parseInt(sT.max, 10));

  const halfMax = Math.max(1, Math.ceil(spec.maxTravel / 2));
  $('sliderRT1').min = 1;
  $('sliderRT1').max = halfMax;
  $('sliderRT2').min = 1;
  $('sliderRT2').max = halfMax;

  const maxDb = Math.max(1, Math.ceil(1.0 / spec.unitMM));
  $('sliderDbTop').min = 0;
  $('sliderDbTop').max = maxDb;
  $('sliderDbBottom').min = 0;
  $('sliderDbBottom').max = maxDb;

  $('valTravel').textContent = fmtMM(parseInt(sT.value, 10));
  $('valRT1').textContent = fmtMM(parseInt($('sliderRT1').value, 10));
  $('valRT2').textContent = fmtMM(parseInt($('sliderRT2').value, 10));
  $('valDbTop').textContent = fmtMM(parseInt($('sliderDbTop').value, 10));
  $('valDbBottom').textContent = fmtMM(parseInt($('sliderDbBottom').value, 10));

  const hasDeadband = !state.info || state.info.capabilities.deadband;
  $('cardDeadband').style.opacity = hasDeadband ? '1' : '0.45';
  updateRTVisibility();
  updateSwitchDiagram();
  updateSelectionUI();
}

function updateRTVisibility() {
  const rtOn = $('chkRT').checked;
  const sep = $('chkSeparateRT').checked;
  $('rowSeparateRT').classList.toggle('hidden', !rtOn);
  $('fieldRT1').classList.toggle('hidden', !rtOn);
  $('fieldRT2').classList.toggle('hidden', !(rtOn && sep));
  $('lblRT1').textContent = sep ? t('rtPressLabel') : t('rtUnifiedLabel');
}

function getTranslatedModeName(mode, isSide) {
  const dict = I18N[currentLang] || I18N['pt-BR'];
  const map = isSide ? dict.sideModes : dict.lightModes;
  if (map && map[mode]) return map[mode];
  const fallback = isSide ? (state.sideModeNames || {}) : (state.lightModeNames || {});
  return fallback[mode] || ('#' + mode);
}

function getTranslatedDirection(dir) {
  const dict = I18N[currentLang] || I18N['pt-BR'];
  if (dict.directions && dict.directions[dir]) return dict.directions[dir];
  return (state.directionNames && state.directionNames[dir]) || ('#' + dir);
}

function renderRGBPanel() {
  const hasSide = !!(state.sideLightCaps && state.sideLightCaps.modes && state.sideLightCaps.modes.length > 0);
  $('btnSideLightTab').classList.toggle('hidden', !hasSide);
  if (!hasSide) lightSide = false;

  const caps = lightSide ? state.sideLightCaps : state.lightCaps;
  const cfg = lightSide ? state.sideLight : state.light;

  const selMode = $('selLightMode');
  selMode.innerHTML = '';
  const modes = (caps && caps.modes) ? [...caps.modes] : [0, 1, 2, 3, 6, 8, 9];
  if (!lightSide && state.info && state.info.capabilities.customLight && !modes.includes(10)) {
    modes.push(10);
  }
  for (const m of modes) {
    const opt = document.createElement('option');
    opt.value = m;
    opt.textContent = getTranslatedModeName(m, lightSide);
    selMode.appendChild(opt);
  }

  const selDir = $('selDirection');
  selDir.innerHTML = '';
  for (let d = 0; d < 6; d++) {
    const opt = document.createElement('option');
    opt.value = d;
    opt.textContent = getTranslatedDirection(d);
    selDir.appendChild(opt);
  }

  if (caps) {
    $('sliderBright').max = caps.maxBrightness || 4;
    $('sliderSpeed').max = caps.maxSpeed || 4;
  }

  if (cfg) {
    $('chkLightPower').checked = !!cfg.powerOn;
    selMode.value = String(cfg.mode);
    $('sliderBright').value = cfg.brightness;
    $('valBright').textContent = cfg.brightness;
    $('sliderSpeed').value = cfg.speed;
    $('valSpeed').textContent = cfg.speed;
    selDir.value = String(cfg.direction);
    $('chkFullColor').checked = !!cfg.fullColor;
    $('colorFg').value = rgbToHex(cfg.foreground);
    $('colorBg').value = rgbToHex(cfg.background);
  }

  const showCustomBox = !lightSide && (!state.info || state.info.capabilities.customLight);
  $('customRgbSection').classList.toggle('hidden', !showCustomBox);
}

function renderDevicePanel() {
  const dl = $('hwInfoList');
  dl.innerHTML = '';
  const travelText = state.triggerSpec
    ? `${state.triggerSpec.minMM} – ${state.triggerSpec.maxMM} mm (${t('travelStep')} ${state.triggerSpec.unitMM} mm)`
    : '—';

  const rows = [
    [t('infoModel'), (state.layout && state.layout.name) || '—'],
    [t('infoFirmware'), (state.identity && state.identity.version) ? ('v' + state.identity.version) : '—'],
    [t('infoConnection'), (state.info && state.info.triModeName) || '—'],
    [t('infoTravel'), travelText],
    [t('infoProfile'), state.profileIndex >= 0 ? `${t('profile')} ${state.profileIndex + 1}` : '—'],
    [t('infoAppVersion'), state.appVersion || 'dev'],
  ];
  for (const [k, v] of rows) {
    dl.innerHTML += `<dt>${k}</dt><dd>${v}</dd>`;
  }

  const tech = $('techInfoList');
  tech.innerHTML = '';
  const techRows = [
    [t('infoProductId'), (state.identity && state.identity.product) || '—'],
    [t('infoUsbId'), state.hidInfo ? `0x${state.hidInfo.vendorId.toString(16).toUpperCase()} / 0x${state.hidInfo.productId.toString(16).toUpperCase()}` : '—'],
    [t('infoHidUsage'), state.hidInfo ? `0x${state.hidInfo.usagePage.toString(16).toUpperCase()} / 0x${state.hidInfo.usage.toString(16).toUpperCase()}` : '—'],
  ];
  for (const [k, v] of techRows) {
    tech.innerHTML += `<dt>${k}</dt><dd>${v}</dd>`;
  }

  const capGrid = $('capGrid');
  capGrid.innerHTML = '';
  if (state.info && state.info.capabilities) {
    const c = state.info.capabilities;
    const items = [
      [t('capHighPrecision'), c.highPrecision],
      [t('capSocd'), c.socd],
      [t('capCustomLight'), c.customLight],
      [t('capDeadband'), c.deadband],
      [t('capPollRate'), c.pollRate],
      [t('capCalibration'), c.anyKeyCalibration],
      [t('capMoreSwitch'), c.moreSwitch],
      [t('capNkro'), c.nkroSwitch],
      [t('capRapidStop'), c.rapidStop],
      [t('capReleaseRT'), c.releaseKeyRT],
      [t('capGamepad'), c.gamePad],
      [t('capMusic'), c.musicRhythm],
    ];
    for (const [label, on] of items) {
      const span = document.createElement('span');
      span.className = 'cap-item' + (on ? ' on' : '');
      span.textContent = (on ? '✓ ' : '· ') + label;
      capGrid.appendChild(span);
    }
  }

  document.querySelectorAll('#pollRateSeg .seg-item').forEach(btn => {
    btn.classList.toggle('active', parseInt(btn.dataset.rate, 10) === state.pollRate);
  });

  if (state.info) {
    $('wlWin').checked = !!state.info.winLock.disableWin;
    $('wlShiftTab').checked = !!state.info.winLock.disableShiftTab;
    $('wlAltTab').checked = !!state.info.winLock.disableAltTab;
    $('wlAltF4').checked = !!state.info.winLock.disableAltF4;
    $('chk6Key').checked = !!state.info.is6KeyMode;
  }

  const swBox = $('switchChips');
  swBox.innerHTML = '';
  if (state.switches && state.switches.length > 0) {
    for (const sw of state.switches) {
      swBox.innerHTML += `<span class="sw-item"><span class="sw-dot" style="background:${sw.colorHex}"></span>${sw.code} · ${sw.name} (${sw.travelMM} mm)</span>`;
    }
  } else {
    swBox.innerHTML = `<span class="muted-note">${t('switchesUnavailable')}</span>`;
  }
}

function renderLanguagePanel() {
  const grid = $('langGrid');
  if (!grid) return;
  grid.innerHTML = '';
  for (const lang of LANGUAGES) {
    const active = lang.code === currentLang;
    const btn = document.createElement('button');
    btn.className = 'lang-card' + (active ? ' active' : '');
    btn.type = 'button';
    btn.innerHTML = `
      <div>
        <div class="lang-native">${lang.native}</div>
        <div class="lang-sub">${active ? t('langActive') : lang.english}</div>
      </div>
      <span class="lang-code">${lang.short}</span>
    `;
    btn.addEventListener('click', () => {
      setLanguage(lang.code);
      renderAll();
    });
    grid.appendChild(btn);
  }
}

function updateTesterLabels() {
  const btn = $('btnToggleMonitor');
  if (travelES) {
    btn.textContent = t('testerStop');
    btn.classList.add('btn-active-test');
  } else {
    btn.textContent = t('testerStart');
    btn.classList.remove('btn-active-test');
    $('monitorKey').textContent = t('testerIdle');
  }
}

async function sendLightUpdate() {
  if (!state || !state.connected) return;
  const cfg = {
    mode: parseInt($('selLightMode').value, 10) || 0,
    brightness: parseInt($('sliderBright').value, 10) || 0,
    speed: parseInt($('sliderSpeed').value, 10) || 0,
    foreground: hexToRgb($('colorFg').value),
    background: hexToRgb($('colorBg').value),
    direction: parseInt($('selDirection').value, 10) || 0,
    fullColor: $('chkFullColor').checked,
    powerOn: $('chkLightPower').checked,
  };
  try {
    await api('/api/light', 'POST', { side: lightSide, config: cfg });
    if (lightSide) state.sideLight = cfg;
    else state.light = cfg;
    renderKeyboard();
  } catch (e) {
    showToast(t('errorPrefix') + e.message);
  }
}

function toggleMonitor() {
  if (travelES) {
    travelES.close();
    travelES = null;
    $('monitorMM').textContent = '0.00 mm';
    $('gaugeFill').style.width = '0%';
    $('vizLive').style.height = '0%';
    document.querySelectorAll('.keycap.live-active').forEach(e => e.classList.remove('live-active'));
    updateTesterLabels();
    $('monitorKey').textContent = t('testerStopped');
    return;
  }
  if (!state || !state.connected) {
    showToast(t('connectFirst'));
    return;
  }
  travelES = new EventSource('/api/travel/stream');
  updateTesterLabels();
  $('monitorKey').textContent = t('testerWaiting');

  travelES.onmessage = (ev) => {
    try {
      const s = JSON.parse(ev.data);
      const maxMM = (state.triggerSpec && state.triggerSpec.maxMM) ? state.triggerSpec.maxMM : 3.4;
      const pct = Math.max(0, Math.min(100, (s.depthMM / maxMM) * 100));
      $('gaugeFill').style.width = pct.toFixed(1) + '%';
      $('vizLive').style.height = pct.toFixed(1) + '%';
      $('monitorMM').textContent = s.depthMM.toFixed(decimals()) + ' mm';

      const keyObj = state.layout && state.layout.keys.find(k => k.index === s.keyIndex);
      $('monitorKey').textContent = keyObj ? `${t('testerKeyPrefix')}: ${keyObj.name}` : `${t('testerKeyPrefix')} #${s.keyIndex}`;

      document.querySelectorAll('.keycap.live-active').forEach(e => e.classList.remove('live-active'));
      if (s.rawDepth > 0) {
        const cap = document.querySelector(`.keycap[data-index="${s.keyIndex}"]`);
        if (cap) cap.classList.add('live-active');
      }
      clearTimeout(liveClearTimer);
      liveClearTimer = setTimeout(() => {
        document.querySelectorAll('.keycap.live-active').forEach(e => e.classList.remove('live-active'));
      }, 280);
    } catch {}
  };

  travelES.onerror = () => {
    showToast(t('testerDisconnected'));
    toggleMonitor();
  };
}

function setupDragSelect() {
  const wrap = $('kbWrap');
  const rectEl = $('dragRect');
  let pointerDown = false, dragging = false, sx = 0, sy = 0, addMode = false;

  wrap.addEventListener('mousedown', (e) => {
    if (e.button !== 0) return;
    const r = wrap.getBoundingClientRect();
    sx = e.clientX - r.left;
    sy = e.clientY - r.top;
    pointerDown = true;
    dragging = false;
    addMode = e.ctrlKey || e.metaKey || e.shiftKey;
  });

  window.addEventListener('mousemove', (e) => {
    if (!pointerDown) return;
    const r = wrap.getBoundingClientRect();
    const cx = e.clientX - r.left;
    const cy = e.clientY - r.top;
    const w = Math.abs(cx - sx);
    const h = Math.abs(cy - sy);
    if (!dragging && (w >= 6 || h >= 6)) {
      dragging = true;
      rectEl.classList.remove('hidden');
    }
    if (!dragging) return;
    rectEl.style.left = Math.min(sx, cx) + 'px';
    rectEl.style.top = Math.min(sy, cy) + 'px';
    rectEl.style.width = w + 'px';
    rectEl.style.height = h + 'px';
  });

  window.addEventListener('mouseup', () => {
    if (!pointerDown) return;
    pointerDown = false;
    if (!dragging) return;
    dragging = false;
    suppressNextKeyClick = true;
    setTimeout(() => { suppressNextKeyClick = false; }, 0);
    const box = rectEl.getBoundingClientRect();
    rectEl.classList.add('hidden');
    if (!addMode) selectedKeys.clear();
    let lastAdded = null;
    document.querySelectorAll('.keycap').forEach(cap => {
      const cr = cap.getBoundingClientRect();
      const cx = cr.left + cr.width / 2;
      const cy = cr.top + cr.height / 2;
      if (cx >= box.left && cx <= box.right && cy >= box.top && cy <= box.bottom) {
        const idx = parseInt(cap.dataset.index, 10);
        selectedKeys.add(idx);
        lastAdded = idx;
      }
    });
    updateSelectionUI();
    if (lastAdded !== null) syncSlidersFromSelectedKey(lastAdded);
  });
}

function bindEvents() {
  // Tabs
  document.querySelectorAll('.nav-tab').forEach(btn => {
    btn.addEventListener('click', () => {
      activeTab = btn.dataset.tab;
      document.querySelectorAll('.nav-tab').forEach(b => b.classList.toggle('active', b === btn));
      document.querySelectorAll('.panel').forEach(p => p.classList.toggle('active', p.id === 'panel-' + activeTab));
      updateBoardVisibility();
      if (activeTab === 'trigger' || activeTab === 'rgb') renderKeyboard();
    });
  });

  // Reconnect
  $('btnReconnect').addEventListener('click', async () => {
    showToast(t('reconnecting'));
    try {
      state = await api('/api/connect', 'POST');
      renderAll();
      showToast(state.connected ? t('connectedToast') : t('notFoundToast'));
    } catch (e) {
      showToast(t('errorPrefix') + e.message);
    }
  });

  // Profiles
  document.querySelectorAll('#profileGroup .profile-btn').forEach(btn => {
    btn.addEventListener('click', async () => {
      const idx = parseInt(btn.dataset.profile, 10);
      try {
        state = await api('/api/profile', 'POST', { index: idx });
        renderAll();
        showToast(t('profileActivated', { n: idx + 1 }));
      } catch (e) {
        showToast(t('errorPrefix') + e.message);
      }
    });
  });

  // Presets
  document.querySelectorAll('.preset-btn').forEach(btn => {
    btn.addEventListener('click', () => applyPresetToControls(btn.dataset.preset));
  });

  // Selection buttons
  $('btnSelectAll').addEventListener('click', () => {
    if (!state || !state.layout) return;
    selectedKeys = new Set(state.layout.keys.map(k => k.index));
    updateSelectionUI();
  });
  $('btnInvertSel').addEventListener('click', () => {
    if (!state || !state.layout) return;
    const next = new Set();
    for (const k of state.layout.keys) {
      if (!selectedKeys.has(k.index)) next.add(k.index);
    }
    selectedKeys = next;
    updateSelectionUI();
  });
  $('btnClearSel').addEventListener('click', () => {
    selectedKeys.clear();
    updateSelectionUI();
  });
  $('btnSelectWASD').addEventListener('click', () => {
    if (!state || !state.layout) return;
    const codes = new Set(['KeyW', 'KeyA', 'KeyS', 'KeyD']);
    selectedKeys = new Set(state.layout.keys.filter(k => codes.has(k.code)).map(k => k.index));
    updateSelectionUI();
  });

  // Trigger sliders
  $('sliderTravel').addEventListener('input', e => {
    clearActivePreset();
    $('valTravel').textContent = fmtMM(parseInt(e.target.value, 10));
    updateSwitchDiagram();
  });
  $('sliderRT1').addEventListener('input', e => {
    clearActivePreset();
    $('valRT1').textContent = fmtMM(parseInt(e.target.value, 10));
  });
  $('sliderRT2').addEventListener('input', e => {
    clearActivePreset();
    $('valRT2').textContent = fmtMM(parseInt(e.target.value, 10));
  });
  $('sliderDbTop').addEventListener('input', e => {
    $('valDbTop').textContent = fmtMM(parseInt(e.target.value, 10));
    updateSwitchDiagram();
  });
  $('sliderDbBottom').addEventListener('input', e => {
    $('valDbBottom').textContent = fmtMM(parseInt(e.target.value, 10));
    updateSwitchDiagram();
  });
  $('chkRT').addEventListener('change', () => {
    clearActivePreset();
    updateRTVisibility();
  });
  $('chkSeparateRT').addEventListener('change', () => {
    clearActivePreset();
    updateRTVisibility();
  });

  $('btnApplyTrigger').addEventListener('click', async () => {
    if (selectedKeys.size === 0) return showToast(t('selectAtLeastOne'));
    const rtOn = $('chkRT').checked;
    const sep = $('chkSeparateRT').checked;
    const mode = rtOn ? (sep ? 0x0D : 0x0C) : 0x00;
    const travel = parseInt($('sliderTravel').value, 10);
    const i1 = parseInt($('sliderRT1').value, 10);
    const i2 = sep ? parseInt($('sliderRT2').value, 10) : i1;
    const indices = [...selectedKeys];
    try {
      await api('/api/trigger', 'POST', { mode, indices, travel, interval1: i1, interval2: i2 });
      for (const idx of indices) {
        if (!state.triggers) state.triggers = {};
        state.triggers[idx] = { index: idx, mode, travel, interval1: i1, interval2: i2 };
      }
      renderKeyboard();
      showToast(t('triggersApplied', { n: indices.length }));
    } catch (e) {
      showToast(t('errorPrefix') + e.message);
    }
  });

  $('btnResetTrigger').addEventListener('click', async () => {
    if (!confirm(t('resetConfirm'))) return;
    try {
      state = await api('/api/trigger/reset', 'POST');
      renderAll();
      showToast(t('triggersReset'));
    } catch (e) {
      showToast(t('errorPrefix') + e.message);
    }
  });

  $('btnApplyDeadband').addEventListener('click', async () => {
    if (selectedKeys.size === 0) return showToast(t('selectAtLeastOne'));
    const top = parseInt($('sliderDbTop').value, 10);
    const bottom = parseInt($('sliderDbBottom').value, 10);
    const indices = [...selectedKeys];
    try {
      await api('/api/deadband', 'POST', { indices, top, bottom });
      if (!state.deadband) state.deadband = {};
      for (const idx of indices) state.deadband[idx] = { top, bottom };
      showToast(t('deadzoneApplied', { n: indices.length }));
    } catch (e) {
      showToast(t('errorPrefix') + e.message);
    }
  });

  $('btnToggleMonitor').addEventListener('click', toggleMonitor);

  // RGB controls
  document.querySelectorAll('#lightZoneSeg .seg-item').forEach(btn => {
    btn.addEventListener('click', () => {
      lightSide = btn.dataset.side === '1';
      document.querySelectorAll('#lightZoneSeg .seg-item').forEach(b => b.classList.toggle('active', b === btn));
      renderRGBPanel();
      renderKeyboard();
    });
  });

  $('chkLightPower').addEventListener('change', sendLightUpdate);
  $('selLightMode').addEventListener('change', sendLightUpdate);
  $('sliderBright').addEventListener('input', e => $('valBright').textContent = e.target.value);
  $('sliderBright').addEventListener('change', sendLightUpdate);
  $('sliderSpeed').addEventListener('input', e => $('valSpeed').textContent = e.target.value);
  $('sliderSpeed').addEventListener('change', sendLightUpdate);
  $('selDirection').addEventListener('change', sendLightUpdate);
  $('chkFullColor').addEventListener('change', sendLightUpdate);
  $('colorFg').addEventListener('change', sendLightUpdate);
  $('colorBg').addEventListener('change', sendLightUpdate);

  // Color swatches
  const swContainer = $('colorSwatches');
  for (const hex of SWATCHES) {
    const b = document.createElement('button');
    b.className = 'swatch';
    b.type = 'button';
    b.style.background = hex;
    b.title = hex;
    b.addEventListener('click', () => {
      $('colorFg').value = hex;
      $('chkFullColor').checked = false;
      sendLightUpdate();
    });
    swContainer.appendChild(b);
  }

  // Custom RGB per-key painting
  document.querySelectorAll('#customSlotSeg .seg-item').forEach(btn => {
    btn.addEventListener('click', () => {
      customSlot = parseInt(btn.dataset.slot, 10);
      document.querySelectorAll('#customSlotSeg .seg-item').forEach(b => b.classList.toggle('active', b === btn));
      renderKeyboard();
    });
  });

  async function paintIndices(indices) {
    if (!indices.length) return showToast(t('selectAtLeastOne'));
    const rgb = hexToRgb($('colorFg').value);
    const colors = {};
    for (const idx of indices) colors[String(idx)] = rgb;
    try {
      await api('/api/light/custom', 'POST', { slot: customSlot, colors });
      const targetMap = customSlot === 0 ? (state.customLight0 ||= {}) : (state.customLight1 ||= {});
      for (const idx of indices) targetMap[idx] = rgb;
      renderKeyboard();
      showToast(t('paintedToast', { n: indices.length, slot: customSlot + 1 }));
    } catch (e) {
      showToast(t('errorPrefix') + e.message);
    }
  }

  $('btnPaintKeys').addEventListener('click', () => paintIndices([...selectedKeys]));
  $('btnPaintAll').addEventListener('click', () => {
    if (!state || !state.layout) return;
    paintIndices(state.layout.keys.map(k => k.index));
  });

  // Poll rate
  document.querySelectorAll('#pollRateSeg .seg-item').forEach(btn => {
    btn.addEventListener('click', async () => {
      const rate = parseInt(btn.dataset.rate, 10);
      const hz = rate * 1000;
      if (!confirm(t('pollRateConfirm', { hz }))) return;
      try {
        await api('/api/pollrate', 'POST', { rate });
        showToast(t('pollRateChanged', { hz }));
        setTimeout(() => $('btnReconnect').click(), 2200);
      } catch (e) {
        showToast(t('errorPrefix') + e.message);
      }
    });
  });

  // Performance
  $('btnApplyPerf').addEventListener('click', async () => {
    const winLock = {
      disableWin: $('wlWin').checked,
      disableShiftTab: $('wlShiftTab').checked,
      disableAltTab: $('wlAltTab').checked,
      disableAltF4: $('wlAltF4').checked,
    };
    const is6Key = $('chk6Key').checked;
    try {
      await api('/api/performance', 'POST', { winLock, is6Key });
      showToast(t('perfSaved'));
    } catch (e) {
      showToast(t('errorPrefix') + e.message);
    }
  });

  setupDragSelect();
  window.addEventListener('resize', () => {
    if (activeTab === 'trigger' || activeTab === 'rgb') renderKeyboard();
  });
}

window.addEventListener('DOMContentLoaded', () => {
  document.documentElement.lang = currentLang;
  bindEvents();
  applyStaticTranslations();
  renderLanguagePanel();
  loadState();
});
