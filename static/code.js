const DEFAULT_SETTINGS = {
  sym: 6,
  hqCount: 6,
  diameter: 125,
  innerNoResourceDiameter: 10,
  startRadiusPercent: 67,
  miningTerrainExpansion: 1,
  landLevel: 1,
  seed: Math.floor(Math.random() * Number.MAX_SAFE_INTEGER),
  forest: 27,
  resources: {
    coal:          { tiles: 80,  clusters: 2 },
    iron:          { tiles: 40,  clusters: 2 },
    gold:          { tiles: 20,  clusters: 1 },
    granite:       { tiles: 40,  clusters: 2 },
    surfaceStone:  { tiles: 18,  clusters: 2 },
    forests:       { tiles: 100, clusters: 4 },
    lakes:         { tiles: 25,  clusters: 3 },
    wildlife:      { tiles: 40,  clusters: 3 },
    emptyMountain: { tiles: 0,   clusters: 0 }
  },
  viewMode: 'terrain'
};

const $ = id => document.getElementById(id);
const names = ['Coal', 'Iron', 'Gold', 'Granite (Mine)', 'Surface Stone'];
const depositColors = ['#000000', '#272727', '#eb6434', '#ffd34a', '#b77aff', '#f4f4e8', '#25d9ff', '#ff75ba'];
const depositNames = ['', 'Coal', 'Iron', 'Gold', 'Granite (Mine)', 'Surface Stones', 'Fish', 'Wildlife'];
const resourceRows = [
  ['Coal',                   'coal',          1000, 40],
  ['Iron',                   'iron',          1000, 40],
  ['Gold',                   'gold',          1000, 40],
  ['Granite (Mine)',         'granite',       1000, 40],
  ['Surface Stone',          'surfaceStone',  1000, 40],
  ['Forests',                'forests',       1000, 40],
  ['Lakes (tiles/lake)',     'lakes',         120,  10],
  ['Wildlife',               'wildlife',      1000, 40],
  ['Empty Mountain Terrain', 'emptyMountain', 1000, 40]
];

let clusters = [], variants = [], current = 0, last = null, working = false, previewParamsKey = '';
let pendingRefresh = null, seedTimer = null, rangeTimer = null, rangePendingReset = false;
let runtimeMode = null, wasmWorker = null, wasmReqId = 0;
const wasmPending = new Map();

const HEX_Y = Math.sqrt(3) / 2;
const MAP_PIXELS = 720;
const proj = { w: 109, h: 127, hexScale: 1, hexOffX: 0, hexOffY: 0, rawScale: 1, rawOffX: 0, rawOffY: 0 };

$('resources').innerHTML = resourceRows.map(([name, key, maxCount, maxGroups], i) => {
  const { tiles, clusters: cnt } = DEFAULT_SETTINGS.resources[key];
  return `<div class="resource-row"><label for="t${i}">${name}</label><div class="quantity"><input id="t${i}" type="range" min="${i === 6 ? 1 : 0}" max="${maxCount}" value="${tiles}" oninput="$('tv${i}').textContent=this.value"><output id="tv${i}">${tiles}</output></div><input id="g${i}" title="Number of Clusters" aria-label="${name} Clusters" type="number" min="0" max="${maxGroups}" value="${cnt}"></div>`;
}).join('');

$('legend').innerHTML = depositNames.slice(1).map((n, i) =>
  `<span class="legend-item"><i class="swatch" style="background:${depositColors[i + 1]}"></i>${n}</span>`
).join('') +
  '<span class="legend-item"><i class="swatch" style="background:#184a23"></i>Forest with Wildlife</span>' +
  '<span class="legend-item"><i class="swatch" style="background:transparent;border-style:dashed"></i>No Deposit</span>';

function setSlider(id, outId, value) {
  $(id).value = String(value);
  if (outId) $(outId).textContent = String(value);
}

function applyDefaultSettings(cfg = DEFAULT_SETTINGS) {
  $('sym').value = String(cfg.sym);
  $('hqCount').value = String(cfg.hqCount ?? cfg.sym);
  $('diameter').value = String(cfg.diameter);
  setSlider('innerNoResourceDiameter', 'innerNoResourceDiameterValue', cfg.innerNoResourceDiameter);
  setSlider('startRadiusPercent', 'startRadiusValue', cfg.startRadiusPercent);
  setSlider('miningTerrainExpansion', 'miningTerrainExpansionValue', cfg.miningTerrainExpansion);
  $('landLevel').value = String(cfg.landLevel);
  $('seed').value = String(cfg.seed);
  setSlider('forest', 'forestv', cfg.forest);
  $('viewMode').value = cfg.viewMode;
  resourceRows.forEach(([, key], i) => {
    const { tiles, clusters: cnt } = cfg.resources[key];
    setSlider('t' + i, 'tv' + i, tiles);
    $('g' + i).value = String(cnt);
  });
}

const CIRCULAR_OUTER_MARGIN = 4;

function hexDimensionsFor(d, sym) {
  if ([3, 5, 6].includes(sym)) {
    const s = d + 2 * CIRCULAR_OUTER_MARGIN;
    return [s, s];
  }
  return [d, sym === 4 ? d - 1 : d];
}

function circularRadiusFor(w, h) {
  return Math.floor(Math.min((w - 1) / 2 - CIRCULAR_OUTER_MARGIN, ((h - 1) / 2 - CIRCULAR_OUTER_MARGIN) * HEX_Y));
}

function circularPlayableDiameterFor(d, sym) {
  if (![3, 5, 6].includes(sym)) return 0;
  const [w, h] = hexDimensionsFor(d, sym);
  return 2 * circularRadiusFor(w, h);
}

function maxInnerNoResourceDiameterFor(d, sym) {
  return Math.floor((circularPlayableDiameterFor(d, sym) * 70) / 100);
}

function syncInnerCircleBounds() {
  const d = Number($('diameter').value), sym = Number($('sym').value);
  const playableD = circularPlayableDiameterFor(d, sym);
  if (playableD <= 0) return;
  const slider = $('innerNoResourceDiameter');
  const maxInner = maxInnerNoResourceDiameterFor(d, sym);
  slider.min = 0;
  slider.max = maxInner;
  slider.step = 1;
  const cur = Math.max(0, Math.min(maxInner, Number(slider.value) || 0));
  slider.value = String(cur);
  updateInnerCircleLabel();
}

function updateInnerCircleLabel() {
  const d = Number($('diameter').value), sym = Number($('sym').value);
  const playableD = circularPlayableDiameterFor(d, sym);
  const maxInner = maxInnerNoResourceDiameterFor(d, sym);
  const val = Number($('innerNoResourceDiameter').value) || 0;
  $('innerNoResourceDiameterValue').textContent = val;
  if (playableD <= 0) {
    $('innerCircleHint').textContent = '';
    return;
  }
  const pct = Math.round((val / playableD) * 100);
  $('innerCircleHint').textContent = val === 0
    ? `Disabled (0–${maxInner} tiles, up to 70% of playable circle).`
    : `${pct}% of playable circle (${playableD} tiles; max ${maxInner}). Clusters stay outside; scattered trees may grow inside.`;
}

function syncHQCountButtons() {
  const cur = Number($('hqCount').value);
  const val = [2, 3, 6].includes(cur) ? cur : 6;
  $('hqCount').value = String(val);
  document.querySelectorAll('[data-hq]').forEach(b => {
    const active = Number(b.dataset.hq) === val;
    b.classList.toggle('selected', active);
    b.setAttribute('aria-pressed', String(active));
  });
}

function selectHQCount(n) {
  $('hqCount').value = String(n);
  syncHQCountButtons();
  refresh();
}

function syncSymmetryLimits() {
  const sym = Number($('sym').value);
  const circular = [3, 5, 6].includes(sym);
  const slider = $('diameter');
  slider.min = circular ? 65 : 64;
  slider.max = circular ? 139 : 140;
  slider.step = 2;
  document.querySelectorAll('[data-sym]').forEach(b => {
    const active = b.dataset.sym === $('sym').value;
    b.classList.toggle('selected', active);
    b.setAttribute('aria-pressed', String(active));
  });
  $('hqCountSettings').hidden = sym !== 6;
  syncHQCountButtons();
  $('innerCircleSettings').hidden = !circular;
  $('roundStartSettings').hidden = !circular;
  $('projectionMode').disabled = false;
  const oldSize = Number(slider.value);
  const parityFix = oldSize % 2 === (circular ? 1 : 0) ? 0 : 1;
  slider.value = Math.max(Number(slider.min), Math.min(Number(slider.max), oldSize + parityFix));
  updateDiameterLabel();
}

function selectSymmetry(n) {
  $('sym').value = String(n);
  syncSymmetryLimits();
  refresh(true);
}

function updateDiameterLabel() {
  const d = Number($('diameter').value), sym = Number($('sym').value);
  const [w, h] = hexDimensionsFor(d, sym);
  $('diameterValue').textContent = d;
  $('diameterHint').textContent = [3, 5, 6].includes(sym)
    ? `SWD ${w}×${h} (square). Circular playable hex disk (radius ${circularRadiusFor(w, h)}) with outer mountains.`
    : `SWD ${w}×${h}. Fully usable hex-mirrored map.`;
  syncInnerCircleBounds();
}

function params() {
  const sym = Number($('sym').value);
  return {
    seed: Number($('seed').value) || 0,
    sym,
    hqCount: sym === 6 ? Number($('hqCount').value) : sym,
    water: 13,
    lakes: Number($('g6').value),
    lakeSize: Number($('t6').value),
    mountain: 23,
    forest: Number($('forest').value),
    diameter: Number($('diameter').value),
    innerNoResourceDiameter: [3, 5, 6].includes(Number($('sym').value)) ? Number($('innerNoResourceDiameter').value) : 0,
    landLevel: Number($('landLevel').value),
    startRadiusPercent: Number($('startRadiusPercent').value),
    miningTerrainExpansion: Number($('miningTerrainExpansion').value),
    totals: names.map((_, i) => Number($('t' + i).value)),
    groups: names.map((_, i) => Number($('g' + i).value)),
    forestTiles: Number($('t5').value),
    forestGroups: Number($('g5').value),
    surfaceStoneGroups: Number($('g4').value),
    animals: Number($('t7').value),
    animalGroups: Number($('g7').value),
    emptyMountainTiles: Number($('t8').value),
    emptyMountainGroups: Number($('g8').value),
    variant: variants[current]?.map(a => a.count) || [],
    variantTypes: variants[current]?.map(a => a.type) || []
  };
}

async function api(endpoint, p) {
  const r = await fetch(endpoint, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(p) });
  if (!r.ok) throw Error(`Server ${r.status}: ${(await r.text()).slice(0, 350)}`);
  return r;
}

async function detectRuntime() {
  if (runtimeMode) return runtimeMode;
  try {
    const r = await fetch('static/settlers2.wasm', { method: 'HEAD' });
    if (r.ok) {
      runtimeMode = 'wasm';
      const btn = $('saveRunBtn');
      if (btn) btn.textContent = 'Download SWD';
      return runtimeMode;
    }
  } catch (_) {}
  runtimeMode = 'http';
  return runtimeMode;
}

function callWasm(action, payloadObj) {
  if (!wasmWorker) {
    wasmWorker = new Worker('static/wasm_worker.js');
    wasmWorker.onmessage = e => {
      const entry = wasmPending.get(e.data.id);
      if (!entry) return;
      wasmPending.delete(e.data.id);
      if (e.data.error) entry.reject(new Error(e.data.error));
      else entry.resolve(e.data);
    };
    wasmWorker.onerror = e => {
      for (const entry of wasmPending.values()) entry.reject(new Error(e.message || 'WASM worker error'));
      wasmPending.clear();
    };
  }
  const id = ++wasmReqId;
  return new Promise((resolve, reject) => {
    wasmPending.set(id, { resolve, reject });
    wasmWorker.postMessage({ id, action, payload: JSON.stringify(payloadObj) });
  });
}

async function generatePreviewData(p) {
  if (await detectRuntime() === 'wasm') return JSON.parse((await callWasm('preview', p)).preview);
  return (await api('/api/map', p)).json();
}

async function generateSWDBlob(p) {
  if (await detectRuntime() === 'wasm') return new Blob([(await callWasm('swd', p)).swd], { type: 'application/octet-stream' });
  return (await api('/api/download', p)).blob();
}

function showGenerationError(message) {
  const el = $('generationError');
  el.textContent = message;
  el.hidden = false;
}

function clearGenerationError() {
  const el = $('generationError');
  el.textContent = '';
  el.hidden = true;
}

function scheduleRangeRefresh(reset = true) {
  rangePendingReset = rangePendingReset || reset;
  clearTimeout(rangeTimer);
  rangeTimer = setTimeout(() => {
    const doReset = rangePendingReset;
    rangeTimer = null;
    rangePendingReset = false;
    refresh(doReset);
  }, 150);
}

function flushRangeTimer() {
  clearTimeout(rangeTimer);
  rangeTimer = null;
  rangePendingReset = false;
}

function onSeedInput() {
  clearTimeout(seedTimer);
  if ($('seed').value === '') return;
  seedTimer = setTimeout(() => { seedTimer = null; refresh(true); }, 150);
}

function onSeedChange() {
  clearTimeout(seedTimer);
  seedTimer = null;
  if ($('seed').value !== '' && previewParamsKey !== JSON.stringify(params())) refresh(true);
}

function attachWheelStep(input, dispatchInput, onStep) {
  input.addEventListener('wheel', e => {
    e.preventDefault();
    const step = Number(input.step) || 1;
    const min = input.min === '' ? -Infinity : Number(input.min);
    const max = input.max === '' ? Infinity : Number(input.max);
    const rawDelta = e.deltaY !== 0 ? e.deltaY : e.deltaX;
    const dir = rawDelta < 0 ? 1 : (rawDelta > 0 ? -1 : 0);
    if (!dir) return;
    const delta = e.shiftKey ? (Math.round(10 / step) * step || 10) : step;
    const cur = Number(input.value) || 0;
    const next = Math.max(min, Math.min(max, cur + dir * delta));
    if (next === cur) return;
    input.value = String(next);
    if (dispatchInput) input.dispatchEvent(new Event('input', { bubbles: true }));
    onStep();
  }, { passive: false });
}

document.querySelectorAll('input[type="range"]').forEach(input => {
  const resetOnChange = input.id !== 'diameter';
  if (!input.getAttribute('onchange')) {
    input.addEventListener('change', () => { flushRangeTimer(); refresh(resetOnChange); });
  }
  attachWheelStep(input, true, () => scheduleRangeRefresh(resetOnChange));
});

document.querySelectorAll('#resources input[type="number"]').forEach(input => {
  input.addEventListener('input', () => { if (input.value !== '') scheduleRangeRefresh(true); });
  input.addEventListener('change', () => {
    flushRangeTimer();
    if (input.value !== '' && previewParamsKey !== JSON.stringify(params())) refresh(true);
  });
  attachWheelStep(input, false, () => scheduleRangeRefresh(true));
});

async function refresh(reset = false) {
  if (working) {
    pendingRefresh = { reset: Boolean(pendingRefresh?.reset || reset) };
    return;
  }
  working = true;
  $('status').textContent = 'Generating...';
  try {
    const p = params();
    if (reset) { p.variant = []; p.variantTypes = []; }
    const m = await generatePreviewData(p);
    if (reset || !variants.length || clusters.length !== m.clusters.length) {
      clusters = m.clusters;
      variants = [clusters.map(c => ({ type: c.type, count: c.count ?? c.capacity }))];
      current = 0;
    } else {
      clusters = clusters.map(c => ({ ...c }));
    }
    last = m;
    previewParamsKey = JSON.stringify(params());
    draw(m);
    drawTable();
    $('status').textContent = 'Map ready.' + (m.issues?.length ? ' Warnings: ' + m.issues.join('; ') : '');
    clearGenerationError();
    return true;
  } catch (e) {
    $('status').textContent = '';
    showGenerationError('Error: ' + e.message);
    return false;
  } finally {
    working = false;
    if (pendingRefresh) {
      const next = pendingRefresh;
      pendingRefresh = null;
      refresh(next.reset);
    }
  }
}

function updateProjectionMetrics(w, h) {
  const physW = w + 0.5, physH = (h - 1) * HEX_Y + 1;
  proj.w = w;
  proj.h = h;
  proj.hexScale = MAP_PIXELS / Math.max(physW, physH);
  proj.hexOffX = (MAP_PIXELS - physW * proj.hexScale) / 2;
  proj.hexOffY = (MAP_PIXELS - physH * proj.hexScale) / 2;
  proj.rawScale = MAP_PIXELS / Math.max(w, h);
  proj.rawOffX = (MAP_PIXELS - w * proj.rawScale) / 2;
  proj.rawOffY = (MAP_PIXELS - h * proj.rawScale) / 2;
}

function oddRToScreen(x, y, hex) {
  if (!hex) return [proj.rawOffX + (x + 0.5) * proj.rawScale, proj.rawOffY + (y + 0.5) * proj.rawScale];
  return [proj.hexOffX + (x + 0.5 * (y & 1) + 0.5) * proj.hexScale, proj.hexOffY + (y * HEX_Y + 0.5) * proj.hexScale];
}

function physHexToScreen(px, py, hex) {
  if (!hex) return [proj.rawOffX + (px + 0.5) * proj.rawScale, proj.rawOffY + (py / HEX_Y + 0.5) * proj.rawScale];
  return [proj.hexOffX + (px + 0.5) * proj.hexScale, proj.hexOffY + (py + 0.5) * proj.hexScale];
}

function cubeRound(q, r) {
  const s = -q - r;
  let qi = Math.round(q), ri = Math.round(r), si = Math.round(s);
  const dq = Math.abs(q - qi), dr = Math.abs(r - ri), ds = Math.abs(s - si);
  if (dq > dr && dq > ds) qi = -ri - si;
  else if (dr > ds) ri = -qi - si;
  return [qi, ri];
}

function screenToMap(px, py, hex) {
  if (!hex) return [Math.floor((px - proj.rawOffX) / proj.rawScale), Math.floor((py - proj.rawOffY) / proj.rawScale)];
  const ux = (px - proj.hexOffX) / proj.hexScale - 0.5;
  const uy = (py - proj.hexOffY) / proj.hexScale - 0.5;
  const rf = uy / HEX_Y;
  const [q, r] = cubeRound(ux - rf / 2, rf);
  return [q + ((r - (r & 1)) >> 1), r];
}

function useHexProjection() { return $('projectionMode').value === 'hex'; }

function draw(m) {
  updateProjectionMetrics(m.width, m.height);
  const ctx = $('map').getContext('2d');
  const hex = useHexProjection();
  const pixels = ctx.createImageData(MAP_PIXELS, MAP_PIXELS);
  const rgb = [[128, 180, 78], [52, 124, 50], [154, 202, 92], [24, 74, 35], [120, 124, 131], [38, 124, 186], [166, 143, 102], [234, 242, 248]];
  const view = $('viewMode').value, overlay = m.deposits || [];
  const cols = depositColors.map(c => [parseInt(c.slice(1, 3), 16), parseInt(c.slice(3, 5), 16), parseInt(c.slice(5, 7), 16)]);
  const bg = view === 'resources' ? [26, 36, 42] : [96, 100, 106];

  for (let py = 0; py < MAP_PIXELS; py++) {
    for (let px = 0; px < MAP_PIXELS; px++) {
      const [x, y] = screenToMap(px + 0.5, py + 0.5, hex);
      let v = bg;
      if (x >= 0 && x < proj.w && y >= 0 && y < proj.h) {
        const i = y * proj.w + x, dep = overlay[i] || 0;
        v = rgb[m.tiles[i]] || rgb[4];
        if (view === 'resources') v = dep ? cols[dep] : [36, 51, 59];
        else if (view === 'both' && dep && !(m.tiles[i] === 3 && dep === 7)) v = cols[dep];
      }
      const off = (py * MAP_PIXELS + px) * 4;
      pixels.data[off] = v[0]; pixels.data[off + 1] = v[1]; pixels.data[off + 2] = v[2]; pixels.data[off + 3] = 255;
    }
  }
  ctx.putImageData(pixels, 0, 0);
  drawOverlays(ctx, m, hex);
  renderStatsAndBalance(m);
}

function drawOverlays(ctx, m, hex) {
  ctx.strokeStyle = '#eff8fa';
  ctx.lineWidth = 2;
  ctx.setLineDash([9, 7]);
  const sym = Number($('sym').value);
  if (sym === 2 || sym === 4) {
    const midPx = sym === 2 ? (proj.w - 0.5) / 2 : (proj.w - 1) / 2;
    const [vx0, vy0] = physHexToScreen(midPx, -0.5, hex);
    const [vx1, vy1] = physHexToScreen(midPx, (proj.h - 1) * HEX_Y + 0.5, hex);
    ctx.beginPath(); ctx.moveTo(vx0, vy0); ctx.lineTo(vx1, vy1); ctx.stroke();
    if (sym === 4) {
      const midPy = Math.floor(proj.h / 2) * HEX_Y;
      const [hx0, hy0] = physHexToScreen(-0.5, midPy, hex);
      const [hx1, hy1] = physHexToScreen(proj.w, midPy, hex);
      ctx.beginPath(); ctx.moveTo(hx0, hy0); ctx.lineTo(hx1, hy1); ctx.stroke();
    }
  } else {
    const cx = (proj.w - 1) / 2, cy = (proj.h - 1) / 2;
    const cpx = cx + 0.5 * (cy & 1), cpy = cy * HEX_Y, radius = circularRadiusFor(proj.w, proj.h);
    const [scx, scy] = physHexToScreen(cpx, cpy, hex);
    for (let i = 0; i < sym; i++) {
      const a = (i + 0.5) * Math.PI * 2 / sym;
      const [ex, ey] = physHexToScreen(cpx + (radius + 1) * Math.cos(a), cpy + (radius + 1) * Math.sin(a), hex);
      ctx.beginPath(); ctx.moveTo(scx, scy); ctx.lineTo(ex, ey); ctx.stroke();
    }
    ctx.strokeStyle = '#fff8cb';
    ctx.setLineDash([5, 8]);
    ctx.beginPath();
    for (let j = 0; j <= 180; j++) {
      const a = j * 2 * Math.PI / 180;
      const [px, py] = physHexToScreen(cpx + radius * Math.cos(a), cpy + radius * Math.sin(a), hex);
      if (j === 0) ctx.moveTo(px, py); else ctx.lineTo(px, py);
    }
    ctx.closePath();
    ctx.stroke();
    const innerDiameter = m.innerNoResourceDiameter ?? Number($('innerNoResourceDiameter').value) ?? 0;
    if (innerDiameter > 0) {
      const innerRadius = innerDiameter / 2;
      ctx.strokeStyle = '#9bd273';
      ctx.setLineDash([4, 6]);
      ctx.beginPath();
      for (let j = 0; j <= 180; j++) {
        const a = j * 2 * Math.PI / 180;
        const [px, py] = physHexToScreen(cpx + innerRadius * Math.cos(a), cpy + innerRadius * Math.sin(a), hex);
        if (j === 0) ctx.moveTo(px, py); else ctx.lineTo(px, py);
      }
      ctx.closePath();
      ctx.stroke();
    }
  }
  ctx.setLineDash([]);
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';
  (m.harbors || []).forEach(h => {
    const [x, y] = oddRToScreen(h[0], h[1], hex);
    ctx.beginPath(); ctx.arc(x, y, 8, 0, Math.PI * 2); ctx.fillStyle = '#54e2b9'; ctx.fill();
    ctx.strokeStyle = '#062d30'; ctx.lineWidth = 2; ctx.stroke();
    ctx.fillStyle = '#062d30'; ctx.font = 'bold 10px Segoe UI'; ctx.fillText('P', x, y);
  });
  (m.hq || []).forEach((h, i) => {
    const [x, y] = oddRToScreen(h[0], h[1], hex);
    ctx.beginPath(); ctx.arc(x, y, 12, 0, Math.PI * 2); ctx.fillStyle = '#fff0b8'; ctx.fill();
    ctx.fillStyle = '#263027'; ctx.font = 'bold 15px Segoe UI'; ctx.fillText(i + 1, x, y);
  });
}

function renderStatsAndBalance(m) {
  const sym = Number($('sym').value);
  const stoneCount = (m.clusters || []).filter(c => c.type === 4).length;
  $('stats').textContent =
    `Variant: ${current + 1} / ${variants.length} · Mining clusters: ${m.clusters.length} · ` +
    `Source sector: ${(m.symmetryReport?.templateSourceSector ?? 0) + 1} · SWD: ${m.width}×${m.height} · ` +
    `HQs: ${(m.hq || []).length} · ` +
    `Area: ${sym === 2 || sym === 4 ? 'hex rectangle (~1:1)' : 'hex circle + outer mountains'} · ` +
    `Surface stone: ${stoneCount} clusters · Lakes: ${m.lakesReport?.perPlayer ?? '—'} × ${m.lakesReport?.tilesPerLake ?? '—'} tiles · ` +
    `Height: ${$('landLevel').value} · Projection: ${useHexProjection() ? 'hexagonal (Settlers II)' : 'raw SWD array'}`;

  const info = m.symmetryReport;
  if (!info) { $('balance').textContent = 'No symmetry report.'; return; }
  const series = ['lakes', 'water', 'coal', 'iron', 'gold', 'granite', 'rocks', 'fish', 'animals'];
  const per = key => info[key] || [];
  const same = series.every(k => per(k).length === info.players && per(k).every(v => Number.isFinite(v) && v === per(k)[0]));
  const badge = same
    ? (info.players === 5 ? 'EQUAL RESOURCE COUNTS (HEX ROTATION WITH REPAIR)' : 'EQUAL RESOURCE COUNTS (EXACT HEXAGONAL SYMMETRY)')
    : 'WARNING: SECTOR IMBALANCE';
  const rows = Array.from({ length: info.players }, (_, i) =>
    `<tr><td>${i + 1}</td>${series.map(k => `<td>${per(k)[i] ?? '—'}</td>`).join('')}</tr>`
  ).join('');
  $('balance').innerHTML =
    `<p><strong>${badge}</strong> — ${info.playablePerPlayer} playable hexes per player (excluding the outer mountain belt). Verified on the generated map model.</p>` +
    `<table><thead><tr><th>Player</th><th>Lakes</th><th>Water</th><th>Coal</th><th>Iron</th><th>Gold</th><th>Granite</th><th>Stone</th><th>Fish</th><th>Wildlife</th></tr></thead><tbody>${rows}</tbody></table>`;
}

function openDrawer() { $('drawer').classList.add('show'); $('shade').classList.add('show'); drawTable(); }
function closeDrawer() { $('drawer').classList.remove('show'); $('shade').classList.remove('show'); }

function drawTable() {
  if (!clusters.length) return;
  const esc = s => String(s).replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;');
  const head = clusters.map((c, i) => `<th>Cluster ${i + 1}<div class="tiny">${names[c.type]}<br>max ${c.capacity}</div></th>`).join('');
  const body = variants.map((variant, r) => {
    const cells = variant.map((entry, i) => {
      const opts = names.map((n, k) =>
        `<option value="${k}" ${entry.type === k ? 'selected' : ''} ${(k === 4) !== (clusters[i].type === 4) ? 'disabled' : ''}>${esc(n)}</option>`
      ).join('');
      return `<td><select aria-label="Cluster type" onchange="setType(${r},${i},this.value)">${opts}</select><div><input aria-label="Tile count" type="number" min="0" max="${clusters[i].capacity}" value="${entry.count}" onchange="setAmount(${r},${i},this.value)"> / ${clusters[i].capacity}</div></td>`;
    }).join('');
    return `<tr class="${r === current ? 'active' : ''}"><td><label><input type="radio" name="variant" ${r === current ? 'checked' : ''} onchange="pick(${r})"> ${r + 1}</label></td>${cells}</tr>`;
  }).join('');
  $('variantTable').innerHTML = `<table><thead><tr><th>Variant</th>${head}</tr></thead><tbody>${body}</tbody></table>`;
}

function pick(i) { current = i; applyVariant(); }
function setType(r, i, v) { variants[r][i].type = Number(v); drawTable(); if (r === current) refresh(); }
function setAmount(r, i, v) { variants[r][i].count = Math.max(0, Math.min(clusters[i].capacity, Number(v) || 0)); drawTable(); if (r === current) refresh(); }
function addVariant() { if (!variants.length) return; variants.push(variants[current].map(v => ({ ...v }))); current = variants.length - 1; drawTable(); }
function applyVariant() { refresh(); drawTable(); }
function newMap() { $('seed').value = Math.floor(Math.random() * 2147483647); refresh(true); }

function saveBlob(blob, name) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 3000);
}

async function ensureFreshPreview(errMsg) {
  if (working) throw Error('Generation is still in progress');
  if (!last || previewParamsKey !== JSON.stringify(params())) {
    if (!await refresh()) throw Error(errMsg);
  }
}

async function downloadSWD() {
  try {
    await ensureFreshPreview('Could not update preview — export cancelled');
    const blob = await generateSWDBlob(params());
    const sym = Number($('sym').value);
    const hq = sym === 6 ? Number($('hqCount').value) : sym;
    const playerTag = sym === 6 && hq !== 6 ? `${hq}p_sym6` : `${sym}p`;
    saveBlob(blob, `Settlers_${$('seed').value}_${playerTag}_${last.width}x${last.height}_D${$('diameter').value}_H${$('landLevel').value}.swd`);
    $('status').textContent = 'SWD saved from the displayed preview.';
  } catch (e) {
    showGenerationError('Export error: ' + e.message);
  }
}

async function saveAndRun() {
  if (await detectRuntime() === 'wasm') return downloadSWD();
  try {
    await ensureFreshPreview('Cannot save an invalid map');
    const result = await (await api('/api/save-and-run', params())).json();
    $('status').textContent = `Saved map: ${result.path}; requested opening in the associated application.`;
  } catch (e) {
    showGenerationError('Save and Run: ' + e.message);
  }
}

function saveProject() {
  const blob = new Blob([JSON.stringify({ version: 3, settings: params(), clusters, variants, current }, null, 2)], { type: 'application/json' });
  saveBlob(blob, `Settlers_project_${$('seed').value}.json`);
}

async function loadProject(e) {
  try {
    const obj = JSON.parse(await e.target.files[0].text());
    if (obj.version !== 2 && obj.version !== 3) throw Error('Unsupported project version');
    const p = obj.settings, d = DEFAULT_SETTINGS, dr = d.resources;
    $('seed').value = p.seed ?? d.seed;
    $('sym').value = p.sym ?? d.sym;
    $('hqCount').value = String([2, 3, 6].includes(Number(p.hqCount)) ? Number(p.hqCount) : 6);
    $('diameter').value = p.diameter || ([3, 5, 6].includes(Number(p.sym)) ? 109 : 108);
    $('landLevel').value = [1, 40, 100].includes(Number(p.landLevel)) ? Number(p.landLevel) : d.landLevel;
    setSlider('forest', 'forestv', p.forest ?? d.forest);
    setSlider('innerNoResourceDiameter', 'innerNoResourceDiameterValue', p.innerNoResourceDiameter ?? 0);
    setSlider('startRadiusPercent', 'startRadiusValue', p.startRadiusPercent ?? d.startRadiusPercent);
    setSlider('miningTerrainExpansion', 'miningTerrainExpansionValue', p.miningTerrainExpansion ?? d.miningTerrainExpansion);
    syncSymmetryLimits();
    for (let i = 0; i < 5; i++) {
      const def = dr[resourceRows[i][1]];
      setSlider('t' + i, 'tv' + i, p.totals?.[i] ?? def.tiles);
      if (i < 4) $('g' + i).value = p.groups?.[i] ?? def.clusters;
    }
    $('g4').value = Math.max(0, Math.min(40, Number(p.surfaceStoneGroups ?? p.groups?.[4] ?? dr.surfaceStone.clusters)));
    setSlider('t5', 'tv5', p.forestTiles ?? dr.forests.tiles);
    $('g5').value = p.forestGroups ?? dr.forests.clusters;
    setSlider('t6', 'tv6', p.lakeSize ?? dr.lakes.tiles);
    $('g6').value = p.lakes ?? dr.lakes.clusters;
    setSlider('t7', 'tv7', p.animals ?? dr.wildlife.tiles);
    $('g7').value = p.animalGroups ?? dr.wildlife.clusters;
    setSlider('t8', 'tv8', p.emptyMountainTiles ?? dr.emptyMountain.tiles);
    $('g8').value = p.emptyMountainGroups ?? dr.emptyMountain.clusters;
    clusters = obj.clusters;
    variants = obj.variants;
    current = obj.current;
    await refresh();
  } catch (err) {
    showGenerationError('Could not open project: ' + err.message);
  }
}

applyDefaultSettings();
syncSymmetryLimits();
refresh(true);
