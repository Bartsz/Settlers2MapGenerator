
const DEFAULT_SETTINGS = {
  // Map Settings
  sym: 6,                    // Players / Symmetry: 2, 3, 4, 5, 6
  diameter: 125,             // Playable map diameter (odd for 3/5/6p, even for 2/4p)
  startRadiusPercent: 67,    // Starting position distance from center (10..90%)
  miningTerrainExpansion: 1, // Extra mountain rings around deposits (0..8)
  landLevel: 1,              // Flattened land height: 1, 40, 100
  seed: Math.floor(Math.random()* Number.MAX_SAFE_INTEGER),                  // Map seed

  // Resources per Player
  forest: 27,                // Fill empty grassland with trees (0..85%)
  resources: {
    coal:          { tiles: 80, clusters: 2 },
    iron:          { tiles: 40,  clusters: 2 },
    gold:          { tiles: 20,  clusters: 1 },
    granite:       { tiles: 40,  clusters: 2 },
    surfaceStone:  { tiles: 18,  clusters: 2 },
    forests:       { tiles: 100, clusters: 4 },
    lakes:         { tiles: 25,  clusters: 3 }, // tiles per lake, number of lakes
    wildlife:      { tiles: 40,  clusters: 3 },
    emptyMountain: { tiles: 0,   clusters: 0 }
  },

  // Preview
  viewMode: 'terrain'           // 'terrain' | 'both' | 'resources'
};

const $ = id => document.getElementById(id), names = ['Coal', 'Iron', 'Gold', 'Granite (Mine)', 'Surface Stone'], colors = ['#80b44e', '#347c32', '#9aca5c', '#b29a68', '#787c83', '#267cba']; let clusters = [], variants = [], current = 0, last = null, working = false, previewParamsKey = '';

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
$('resources').innerHTML = resourceRows.map(([name, key, maxCount, maxGroups], i) => {
  const { tiles, clusters } = DEFAULT_SETTINGS.resources[key];
  return `<div class="resource-row"><label for="t${i}">${name}</label><div class="quantity"><input id="t${i}" type="range" min="${i === 6 ? 1 : 0}" max="${maxCount}" value="${tiles}" oninput="$('tv${i}').textContent=this.value"><output id="tv${i}">${tiles}</output></div><input id="g${i}" title="Number of Clusters" aria-label="${name} Clusters" type="number" min="0" max="${maxGroups}" value="${clusters}"></div>`;
}).join('');

function applyDefaultSettings(cfg = DEFAULT_SETTINGS) {
  $('sym').value = String(cfg.sym);
  $('diameter').value = String(cfg.diameter);
  $('startRadiusPercent').value = String(cfg.startRadiusPercent);
  $('startRadiusValue').textContent = $('startRadiusPercent').value;
  $('miningTerrainExpansion').value = String(cfg.miningTerrainExpansion);
  $('miningTerrainExpansionValue').textContent = $('miningTerrainExpansion').value;
  $('landLevel').value = String(cfg.landLevel);
  $('seed').value = String(cfg.seed);
  $('forest').value = String(cfg.forest);
  $('forestv').textContent = $('forest').value;
  $('viewMode').value = cfg.viewMode;
  resourceRows.forEach(([, key], i) => {
    const { tiles, clusters } = cfg.resources[key];
    $('t' + i).value = String(tiles);
    $('tv' + i).textContent = String(tiles);
    $('g' + i).value = String(clusters);
  });
}


function hexDimensionsFor(d, sym) {
  const hy = Math.sqrt(3) / 2;
  if ([3, 5, 6].includes(sym)) {
    const halfH = Math.ceil(((d - 1) / 2) / hy);
    return [d, 2 * halfH + 1];
  }
  const halfH = Math.round(d / (2 * hy));
  return [d, sym === 4 ? 2 * halfH + 1 : 2 * halfH];
}

function syncSymmetryLimits() {
  const sym = Number($('sym').value);
  const exact = [3, 5, 6].includes(sym);
  const slider = $('diameter'); slider.min = exact ? 65 : 64; slider.max = exact ? 139 : 140; slider.step = 2;
  document.querySelectorAll('[data-sym]').forEach(b => { b.classList.toggle('selected', b.dataset.sym === $('sym').value); b.setAttribute('aria-pressed', String(b.dataset.sym === $('sym').value)) });
  $('roundStartSettings').hidden = !exact;
  $('projectionMode').disabled = false;
  const oldSize = Number(slider.value);
  slider.value = Math.max(Number(slider.min), Math.min(Number(slider.max), oldSize + (oldSize % 2 === (exact ? 1 : 0) ? 0 : 1)));
  updateDiameterLabel();
}
function selectSymmetry(n) {
  $('sym').value = String(n); syncSymmetryLimits(); refresh(true)
}
function updateDiameterLabel() {
  const d = Number($('diameter').value), sym = Number($('sym').value), rot = [3, 5, 6].includes(sym);
  const [w, h] = hexDimensionsFor(d, sym);
  $('diameterValue').textContent = d;
  $('diameterHint').textContent = rot
    ? 'SWD ' + w + '×' + h + ' (hex-proportioned). Circular playable hex disk with outer mountains.'
    : 'SWD ' + w + '×' + h + ' (hex-proportioned ~1:1). Fully usable hex-mirrored rectangle.';
}
applyDefaultSettings();
syncSymmetryLimits();
function params() { return { seed: Number($('seed').value) || 0, sym: Number($('sym').value), water: 13, lakes: Number($('g6').value), lakeSize: Number($('t6').value), mountain: 23, forest: Number($('forest').value), diameter: Number($('diameter').value), landLevel: Number($('landLevel').value), startRadiusPercent: Number($('startRadiusPercent').value), miningTerrainExpansion: Number($('miningTerrainExpansion').value), totals: names.map((_, i) => Number($('t' + i).value)), groups: names.map((_, i) => Number($('g' + i).value)), forestTiles: Number($('t5').value), forestGroups: Number($('g5').value), surfaceStoneGroups: Number($('g4').value), animals: Number($('t7').value), animalGroups: Number($('g7').value), emptyMountainTiles: Number($('t8').value), emptyMountainGroups: Number($('g8').value), variant: variants[current]?.map(a => a.count) || [], variantTypes: variants[current]?.map(a => a.type) || [] } }
async function api(endpoint, p) { const r = await fetch(endpoint, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(p) }); if (!r.ok) throw Error('Server ' + r.status + ': ' + (await r.text()).slice(0, 350)); return r }
let runtimeMode = null, wasmWorker = null, wasmReqId = 0;
const wasmPending = new Map();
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
    wasmWorker.onmessage = (e) => {
      const entry = wasmPending.get(e.data.id);
      if (!entry) return;
      wasmPending.delete(e.data.id);
      if (e.data.error) entry.reject(new Error(e.data.error));
      else entry.resolve(e.data);
    };
    wasmWorker.onerror = (e) => {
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
  if (await detectRuntime() === 'wasm') {
    const res = await callWasm('preview', p);
    return JSON.parse(res.preview);
  }
  return (await api('/api/map', p)).json();
}
async function generateSWDBlob(p) {
  if (await detectRuntime() === 'wasm') {
    const res = await callWasm('swd', p);
    return new Blob([res.swd], { type: 'application/octet-stream' });
  }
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
let pendingRefresh = null, seedTimer = null, rangeTimer = null, rangePendingReset = false;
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
document.querySelectorAll('input[type="range"]').forEach(input => {
  const resetOnChange = input.id !== 'diameter';
  if (!input.getAttribute('onchange')) {
    input.addEventListener('change', () => {
      clearTimeout(rangeTimer);
      rangeTimer = null;
      rangePendingReset = false;
      refresh(resetOnChange);
    });
  }
  input.addEventListener('wheel', e => {
    e.preventDefault();
    const step = Number(input.step) || 1;
    const min = input.min === '' ? -Infinity : Number(input.min);
    const max = input.max === '' ? Infinity : Number(input.max);
    const rawDelta = e.deltaY !== 0 ? e.deltaY : e.deltaX;
    const dir = rawDelta < 0 ? 1 : (rawDelta > 0 ? -1 : 0);
    if (!dir) return;
    const delta = e.shiftKey ? (Math.round(10 / step) * step || 10) : step;
    const currentVal = Number(input.value);
    const nextVal = Math.max(min, Math.min(max, currentVal + dir * delta));
    if (nextVal === currentVal) return;
    input.value = String(nextVal);
    input.dispatchEvent(new Event('input', { bubbles: true }));
    scheduleRangeRefresh(resetOnChange);
  }, { passive: false });
});
document.querySelectorAll('#resources input[type="number"]').forEach(input => {
  input.addEventListener('input', () => {
    if (input.value === '') return;
    scheduleRangeRefresh(true);
  });
  input.addEventListener('change', () => {
    clearTimeout(rangeTimer);
    rangeTimer = null;
    rangePendingReset = false;
    if (input.value !== '' && previewParamsKey !== JSON.stringify(params())) refresh(true);
  });
  input.addEventListener('wheel', e => {
    e.preventDefault();
    const step = Number(input.step) || 1;
    const min = input.min === '' ? -Infinity : Number(input.min);
    const max = input.max === '' ? Infinity : Number(input.max);
    const rawDelta = e.deltaY !== 0 ? e.deltaY : e.deltaX;
    const dir = rawDelta < 0 ? 1 : (rawDelta > 0 ? -1 : 0);
    if (!dir) return;
    const delta = e.shiftKey ? (Math.round(10 / step) * step || 10) : step;
    const currentVal = Number(input.value) || 0;
    const nextVal = Math.max(min, Math.min(max, currentVal + dir * delta));
    if (nextVal === currentVal) return;
    input.value = String(nextVal);
    scheduleRangeRefresh(true);
  }, { passive: false });
});
async function refresh(reset = false) { if (working) { pendingRefresh = { reset: Boolean(pendingRefresh?.reset || reset) }; return; } working = true; $('status').textContent = 'Generating...'; try { let p = params(); if (reset) { p.variant = []; p.variantTypes = [] } let m = await generatePreviewData(p); if (reset || !variants.length || clusters.length !== m.clusters.length) { clusters = m.clusters; variants = [clusters.map(c => ({ type: c.type, count: (c.count ?? c.capacity) }))]; current = 0 } else { clusters = clusters.map((c, i) => ({ ...c })) } last = m; previewParamsKey = JSON.stringify(params()); draw(m); drawTable(); $('status').textContent = 'Map ready.' + (m.issues?.length ? ' Warnings: ' + m.issues.join('; ') : ''); clearGenerationError(); return true } catch (e) { $('status').textContent = ''; showGenerationError('Error: ' + e.message); return false } finally { working = false; if (pendingRefresh) { const next = pendingRefresh; pendingRefresh = null; refresh(next.reset); } } }
const depositColors = ['#000000', '#272727', '#eb6434', '#ffd34a', '#b77aff', '#f4f4e8', '#25d9ff', '#ff75ba'];
const depositNames = ['', 'Coal', 'Iron', 'Gold', 'Granite (Mine)', 'Surface Stones', 'Fish', 'Wildlife'];
$('legend').innerHTML = depositNames.slice(1).map((n, i) => `<span class="legend-item"><i class="swatch" style="background:${depositColors[i + 1]}"></i>${n}</span>`).join('') + '<span class="legend-item"><i class="swatch" style="background:#184a23"></i>Forest with Wildlife</span>' + '<span class="legend-item"><i class="swatch" style="background:transparent;border-style:dashed"></i>No Deposit</span>';
// Map generation, sectors and SWD geometry operate natively on the Settlers II
// odd-r hexagonal grid (odd rows shifted +0.5 horizontally, row spacing sqrt(3)/2).
// Hexagonal Grid is the default true-scale view; Raw SWD Array shows stored [y][x].
const HEX_Y = Math.sqrt(3) / 2, MAP_PIXELS = 720;
let mapW = 109, mapH = 127, hexScale = 1, hexOffX = 0, hexOffY = 0, rawScale = 1, rawOffX = 0, rawOffY = 0;

function updateProjectionMetrics(w, h) {
  mapW = w; mapH = h;
  const physW = w + 0.5;
  const physH = (h - 1) * HEX_Y + 1;
  hexScale = MAP_PIXELS / Math.max(physW, physH);
  hexOffX = (MAP_PIXELS - physW * hexScale) / 2;
  hexOffY = (MAP_PIXELS - physH * hexScale) / 2;
  rawScale = MAP_PIXELS / Math.max(w, h);
  rawOffX = (MAP_PIXELS - w * rawScale) / 2;
  rawOffY = (MAP_PIXELS - h * rawScale) / 2;
}
function oddRToScreen(x, y, hex) {
  if (!hex) return [rawOffX + (x + 0.5) * rawScale, rawOffY + (y + 0.5) * rawScale];
  return [hexOffX + (x + 0.5 * (y & 1) + 0.5) * hexScale, hexOffY + (y * HEX_Y + 0.5) * hexScale];
}
function physHexToScreen(px, py, hex) {
  if (!hex) return [rawOffX + (px + 0.5) * rawScale, rawOffY + (py / HEX_Y + 0.5) * rawScale];
  return [hexOffX + (px + 0.5) * hexScale, hexOffY + (py + 0.5) * hexScale];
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
  if (!hex) return [Math.floor((px - rawOffX) / rawScale), Math.floor((py - rawOffY) / rawScale)];
  const ux = (px - hexOffX) / hexScale - 0.5;
  const uy = (py - hexOffY) / hexScale - 0.5;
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
  const rgb = [[128, 180, 78], [52, 124, 50], [154, 202, 92], [24, 74, 35], [120, 124, 131], [38, 124, 186], [166, 143, 102]];
  const view = $('viewMode').value, overlay = m.deposits || [];
  const cols = depositColors.map(c => [parseInt(c.slice(1, 3), 16), parseInt(c.slice(3, 5), 16), parseInt(c.slice(5, 7), 16)]);
  const bg = view === 'resources' ? [26, 36, 42] : [96, 100, 106];
  for (let py = 0; py < MAP_PIXELS; py++) {
    for (let px = 0; px < MAP_PIXELS; px++) {
      const [x, y] = screenToMap(px + 0.5, py + 0.5, hex);
      const inside = x >= 0 && x < mapW && y >= 0 && y < mapH;
      let v = bg;
      if (inside) {
        const i = y * mapW + x;
        const dep = overlay[i] || 0;
        v = rgb[m.tiles[i]] || rgb[4];
        if (view === 'resources') v = dep ? cols[dep] : [36, 51, 59];
        else if (view === 'both' && dep && !(m.tiles[i] === 3 && dep === 7)) v = cols[dep];
      }
      const off = (py * MAP_PIXELS + px) * 4;
      pixels.data[off] = v[0]; pixels.data[off + 1] = v[1]; pixels.data[off + 2] = v[2]; pixels.data[off + 3] = 255;
    }
  }
  ctx.putImageData(pixels, 0, 0);
  // Symmetry lines denote exact sector boundaries in physical hex space.
  ctx.strokeStyle = '#eff8fa'; ctx.lineWidth = 2; ctx.setLineDash([9, 7]);
  const sym = Number($('sym').value);
  if (sym === 2 || sym === 4) {
    const midPx = sym === 2 ? (mapW - 0.5) / 2 : (mapW - 1) / 2;
    const [vx0, vy0] = physHexToScreen(midPx, -0.5, hex);
    const [vx1, vy1] = physHexToScreen(midPx, (mapH - 1) * HEX_Y + 0.5, hex);
    ctx.beginPath(); ctx.moveTo(vx0, vy0); ctx.lineTo(vx1, vy1); ctx.stroke();
    if (sym === 4) {
      const midPy = Math.floor(mapH / 2) * HEX_Y;
      const [hx0, hy0] = physHexToScreen(-0.5, midPy, hex);
      const [hx1, hy1] = physHexToScreen(mapW, midPy, hex);
      ctx.beginPath(); ctx.moveTo(hx0, hy0); ctx.lineTo(hx1, hy1); ctx.stroke();
    }
  } else {
    const cx = (mapW - 1) / 2, cy = (mapH - 1) / 2;
    const cpx = cx + 0.5 * (cy & 1), cpy = cy * HEX_Y, radius = (mapW - 1) / 2;
    const [scx, scy] = physHexToScreen(cpx, cpy, hex);
    for (let i = 0; i < sym; i++) {
      const a = (i + 0.5) * Math.PI * 2 / sym;
      const [ex, ey] = physHexToScreen(cpx + (radius + 1) * Math.cos(a), cpy + (radius + 1) * Math.sin(a), hex);
      ctx.beginPath(); ctx.moveTo(scx, scy); ctx.lineTo(ex, ey); ctx.stroke();
    }
    ctx.strokeStyle = '#fff8cb'; ctx.lineWidth = 2; ctx.setLineDash([5, 8]); ctx.beginPath();
    for (let j = 0; j <= 180; j++) {
      const a = j * 2 * Math.PI / 180;
      const [px, py] = physHexToScreen(cpx + radius * Math.cos(a), cpy + radius * Math.sin(a), hex);
      if (j === 0) ctx.moveTo(px, py); else ctx.lineTo(px, py);
    }
    ctx.closePath(); ctx.stroke();
  }
  ctx.setLineDash([]);
  (m.harbors || []).forEach(h => {
    const [x, y] = oddRToScreen(h[0], h[1], hex);
    ctx.beginPath(); ctx.arc(x, y, 8, 0, Math.PI * 2); ctx.fillStyle = '#54e2b9'; ctx.fill(); ctx.strokeStyle = '#062d30'; ctx.lineWidth = 2; ctx.stroke(); ctx.fillStyle = '#062d30'; ctx.textAlign = 'center'; ctx.textBaseline = 'middle'; ctx.font = 'bold 10px Segoe UI'; ctx.fillText('P', x, y);
  });
  (m.hq || []).forEach((h, i) => {
    const [x, y] = oddRToScreen(h[0], h[1], hex);
    ctx.beginPath(); ctx.arc(x, y, 12, 0, Math.PI * 2); ctx.fillStyle = '#fff0b8'; ctx.fill(); ctx.fillStyle = '#263027'; ctx.textAlign = 'center'; ctx.textBaseline = 'middle'; ctx.font = 'bold 15px Segoe UI'; ctx.fillText(i + 1, x, y);
  });
  $('stats').textContent = 'Variant: ' + (current + 1) + ' / ' + variants.length + ' · Mining clusters: ' + m.clusters.length + ' · Source sector: ' + ((m.symmetryReport?.templateSourceSector ?? 0) + 1) + ' · SWD: ' + m.width + '×' + m.height + ' · Area: ' + (sym === 2 || sym === 4 ? 'hex rectangle (~1:1)' : 'hex circle + outer mountains') + ' · Surface stone: ' + (m.clusters || []).filter(c => c.type === 4).length + ' clusters · Lakes: ' + (m.lakesReport?.perPlayer ?? '—') + ' × ' + (m.lakesReport?.tilesPerLake ?? '—') + ' tiles · Height: ' + $('landLevel').value + ' · Projection: ' + (useHexProjection() ? 'hexagonal (Settlers II)' : 'raw SWD array');
  const info = m.symmetryReport;
  if (info) {
    const per = (key) => info[key] || [];
    const series = ['lakes', 'water', 'coal', 'iron', 'gold', 'granite', 'rocks', 'fish', 'animals'];
    const same = series.every(k => per(k).length === info.players && per(k).every(v => Number.isFinite(v) && v === per(k)[0]));
    $('balance').innerHTML = '<p><strong>' + (same ? (info.players === 5 ? 'EQUAL RESOURCE COUNTS (HEX ROTATION WITH REPAIR)' : 'EQUAL RESOURCE COUNTS (EXACT HEXAGONAL SYMMETRY)') : 'WARNING: SECTOR IMBALANCE') + '</strong> — ' + info.playablePerPlayer + ' playable hexes per player (excluding the outer mountain belt). Verified on the generated map model.</p>' +
      '<table><thead><tr><th>Player</th><th>Lakes</th><th>Water</th><th>Coal</th><th>Iron</th><th>Gold</th><th>Granite</th><th>Stone</th><th>Fish</th><th>Wildlife</th></tr></thead><tbody>' + Array.from({ length: info.players }, (_, i) => '<tr><td>' + (i + 1) + '</td>' + series.map(k => '<td>' + (per(k)[i] ?? '—') + '</td>').join('') + '</tr>').join('') + '</tbody></table>';
  } else $('balance').textContent = 'No symmetry report.';
}

function openDrawer() { $('drawer').classList.add('show'); $('shade').classList.add('show'); drawTable() } function closeDrawer() { $('drawer').classList.remove('show'); $('shade').classList.remove('show') }
function drawTable() { if (!clusters.length) return; const escapeHTML = s => String(s).replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;'); let h = '<table><thead><tr><th>Variant</th>' + clusters.map((c, i) => `<th>Cluster ${i + 1}<div class="tiny">${names[c.type]}<br>max ${c.capacity}</div></th>`).join('') + '</tr></thead><tbody>'; variants.forEach((variant, r) => { h += `<tr class="${r === current ? 'active' : ''}"><td><label><input type="radio" name="variant" ${r === current ? 'checked' : ''} onchange="pick(${r})"> ${r + 1}</label></td>` + variant.map((entry, i) => `<td><select aria-label="Cluster type" onchange="setType(${r},${i},this.value)">${names.map((n, k) => `<option value="${k}" ${entry.type === k ? 'selected' : ''} ${((k === 4) != (clusters[i].type === 4)) ? 'disabled' : ''}>${escapeHTML(n)}</option>`).join('')}</select><div><input aria-label="Tile count" type="number" min="0" max="${clusters[i].capacity}" value="${entry.count}" onchange="setAmount(${r},${i},this.value)"> / ${clusters[i].capacity}</div></td>`).join('') + '</tr>' }); $('variantTable').innerHTML = h + '</tbody></table>'; }
function pick(i) { current = i; applyVariant() } function setType(r, i, v) { variants[r][i].type = Number(v); drawTable(); if (r === current) refresh() } function setAmount(r, i, v) { variants[r][i].count = Math.max(0, Math.min(clusters[i].capacity, Number(v) || 0)); drawTable(); if (r === current) refresh() } function addVariant() { if (!variants.length) return; variants.push(variants[current].map(v => ({ ...v }))); current = variants.length - 1; drawTable() } function applyVariant() { refresh(); drawTable() }
function newMap() { $('seed').value = Math.floor(Math.random() * 2147483647); refresh(true) }
async function downloadSWD() { try { if (working) throw Error('Generation is still in progress'); if (!last || previewParamsKey !== JSON.stringify(params())) { const ok = await refresh(); if (!ok) throw Error('Could not update preview — export cancelled') } let blob = await generateSWDBlob(params()); saveBlob(blob, 'Settlers_' + $('seed').value + '_' + $('sym').value + 'p_' + last.width + 'x' + last.height + '_D' + $('diameter').value + '_H' + $('landLevel').value + '.swd'); $('status').textContent = 'SWD saved from the displayed preview.' } catch (e) { showGenerationError('Export error: ' + e.message) } }
function saveBlob(blob, name) { let url = URL.createObjectURL(blob); let a = document.createElement('a'); a.href = url; a.download = name; a.click(); setTimeout(() => URL.revokeObjectURL(url), 3000) }
function saveProject() { saveBlob(new Blob([JSON.stringify({ version: 3, settings: params(), clusters, variants, current }, null, 2)], { type: 'application/json' }), 'Settlers_project_' + $('seed').value + '.json') }
async function loadProject(e) {
  try {
    const obj = JSON.parse(await e.target.files[0].text()); if (obj.version !== 2 && obj.version !== 3) throw Error('Unsupported project version'); let p = obj.settings, d = DEFAULT_SETTINGS, dr = d.resources; for (let k of ['seed', 'sym', 'forest']) $(k).value = p[k] ?? d[k]; $('diameter').value = p.diameter || ([3, 5, 6].includes(Number(p.sym)) ? 109 : 108); $('landLevel').value = ([1, 40, 100].includes(Number(p.landLevel)) ? Number(p.landLevel) : d.landLevel); $('startRadiusPercent').value = p.startRadiusPercent ?? d.startRadiusPercent; $('startRadiusValue').textContent = $('startRadiusPercent').value; $('miningTerrainExpansion').value = p.miningTerrainExpansion ?? d.miningTerrainExpansion; $('miningTerrainExpansionValue').textContent = $('miningTerrainExpansion').value; syncSymmetryLimits(); for (let i = 0; i < 5; i++) { const rk = resourceRows[i][1]; $('t' + i).value = p.totals?.[i] ?? dr[rk].tiles; if (i < 4) $('g' + i).value = p.groups?.[i] ?? dr[rk].clusters; $('tv' + i).textContent = $('t' + i).value } $('g4').value = Math.max(0, Math.min(40, Number(p.surfaceStoneGroups ?? p.groups?.[4] ?? dr.surfaceStone.clusters))); $('forestv').textContent = $('forest').value; $('t7').value = p.animals ?? dr.wildlife.tiles; $('tv7').textContent = $('t7').value; $('g7').value = p.animalGroups ?? dr.wildlife.clusters;
    $('t8').value = p.emptyMountainTiles ?? dr.emptyMountain.tiles; $('tv8').textContent = $('t8').value; $('g8').value = p.emptyMountainGroups ?? dr.emptyMountain.clusters; $('g6').value = p.lakes ?? dr.lakes.clusters; $('t6').value = p.lakeSize ?? dr.lakes.tiles; $('tv6').textContent = $('t6').value; $('t5').value = p.forestTiles ?? dr.forests.tiles; $('tv5').textContent = $('t5').value; $('g5').value = p.forestGroups ?? dr.forests.clusters; clusters = obj.clusters; variants = obj.variants; current = obj.current; await refresh()
  } catch (err) { showGenerationError('Could not open project: ' + err.message) }
}
refresh(true);

async function saveAndRun() {
  if (await detectRuntime() === 'wasm') return downloadSWD();
  try {
    if (working) throw Error('Generation is still in progress');
    if (!last || previewParamsKey !== JSON.stringify(params())) { const ok = await refresh(); if (!ok) throw Error('Cannot save an invalid map'); }
    const r = await api('/api/save-and-run', params()); const result = await r.json();
    $('status').textContent = 'Saved map: ' + result.path + '; requested opening in the associated application.';
  } catch (e) { showGenerationError('Save and Run: ' + e.message); }
}
