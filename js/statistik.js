// Statistik über alle Spiele: Bestenliste, Verlauf pro Spieler, letzte Spiele.
// Songs tauchen hier nur auf, wenn sie in einem Spiel schon aufgelöst wurden.
import { esc, api, mehrzahl, karte, MODUS_NAME } from './ui.js';

const app = document.getElementById('app');
let D = null;
let fehler = '';
let offen = null;       // name_key mit aufgeklapptem Verlauf
let verlauf = {};
let sicher = '';
let host = false;

const zahl = (x, n = 1) => (x == null ? '–' : x.toLocaleString('de-DE', { maximumFractionDigits: n }));
const datum = (s) => new Date(s * 1000).toLocaleDateString('de-DE', { day: 'numeric', month: 'short', year: 'numeric' });
const quote = (a, b) => (b ? Math.round((a / b) * 100) + ' %' : '–');

// Kleiner Verlauf der mittleren Abweichung pro Spiel: unten = besser
function kurve(punkte) {
  const p = punkte.filter((x) => x.avgAbw != null);
  if (p.length < 2) return '<p class="mute small">Für einen Verlauf braucht es mindestens zwei Spiele „Alle raten“.</p>';
  const w = 300, h = 90, pad = 8;
  const max = Math.max(...p.map((x) => x.avgAbw), 1);
  const xy = p.map((x, i) => [pad + (i * (w - 2 * pad)) / (p.length - 1), pad + (1 - x.avgAbw / max) * (h - 2 * pad)]);
  return `<svg class="kurve" viewBox="0 0 ${w} ${h}" role="img" aria-label="Mittlere Abweichung pro Spiel, ${p.map((x) => zahl(x.avgAbw)).join(', ')} Jahre">
  <polyline fill="none" stroke="currentColor" stroke-width="3" stroke-linejoin="round" stroke-linecap="round" points="${xy.map((q) => q.join(',')).join(' ')}"/>
  ${xy.map(([x, y], i) => `<circle cx="${x}" cy="${y}" r="4" fill="var(--acc)"><title>${datum(p[i].ende)}: Ø ${zahl(p[i].avgAbw)} Jahre</title></circle>`).join('')}</svg>
  <p class="mute small">Ø Jahre daneben pro Spiel, tiefer = besser. Zuletzt ${zahl(p[p.length - 1].avgAbw)}, am Anfang ${zahl(p[0].avgAbw)}.</p>`;
}

function vSpieler(b) {
  const v = verlauf[b.key];
  return `<div class="box"><button class="zeilenknopf" data-a="auf" data-k="${esc(b.key)}" aria-expanded="${offen === b.key}">
    <b>${esc(b.name)}</b><span>${mehrzahl(b.spiele, 'Spiel', 'Spiele')} · ${mehrzahl(b.siege, 'Sieg', 'Siege')}${b.avgAbw != null ? ` · Ø ${zahl(b.avgAbw)} J.` : ''}</span></button>
  ${offen === b.key ? `<dl class="statdl">
      <dt>Siegquote</dt><dd>${quote(b.siege, b.spiele)}</dd>
      ${b.tipps ? `<dt>Jahre getippt</dt><dd>${b.tipps}</dd><dt>Exakt</dt><dd>${b.exakt} (${quote(b.exakt, b.tipps)})</dd><dt>Ø daneben</dt><dd>${zahl(b.avgAbw)} Jahre</dd>` : ''}
      ${b.gelegt ? `<dt>Richtig gelegt</dt><dd>${b.richtig} von ${b.gelegt} (${quote(b.richtig, b.gelegt)})</dd>` : ''}
      <dt>Titel erkannt</dt><dd>${b.titel}</dd>
      <dt>Zuletzt</dt><dd>${datum(b.zuletzt)}</dd></dl>
    ${v ? kurve(v) : '<p class="mute small">Lade Verlauf …</p>'}
    ${host ? `<button class="full" style="margin-top:8px" data-a="loeschen" data-k="${esc(b.key)}">${sicher === b.key ? 'Wirklich alle Daten von ' + esc(b.name) + ' löschen?' : 'Daten löschen'}</button>` : ''}` : ''}
  </div>`;
}

function vSpiel(s) {
  const info = s.info || {};
  return `<div class="box"><div class="status"><b>${esc(MODUS_NAME[s.modus] || s.modus)}</b><span class="mute small">${datum(s.ende)} · ${mehrzahl(s.runden, 'Runde', 'Runden')}</span></div>
  <ol class="stand">${(s.plaetze || []).map((p) => `<li><span class="platz">${p.platz}.</span> <b>${esc(p.name)}</b> <span>${p.punkte}${s.modus === 'parallel' ? ' Karten' : ''}</span></li>`).join('')}</ol>
  ${info.schwerster ? `<details class="small"><summary>Schwerster Song</summary>${karte(info.schwerster)}</details>` : ''}</div>`;
}

function render() {
  document.title = 'Zeitstrahl';
  let html = `<div class="top"><h2>Statistik</h2><a class="btn" href="/" style="min-height:40px;font-size:14px;padding:6px 12px">Zurück</a></div>`;
  if (fehler) html += `<p class="fehler">${esc(fehler)}</p>`;
  if (!D) { app.innerHTML = html + (fehler ? '' : '<p class="mute">Lade …</p>'); return; }
  const liste = D.bestenliste.slice().sort((a, b) => b.siege - a.siege || (a.avgAbw ?? 99) - (b.avgAbw ?? 99));
  html += liste.length ? `<p class="mute small">Spieler werden über ihren Namen wiedererkannt. Antippen für Details.</p>${liste.map(vSpieler).join('')}`
    : '<div class="box"><p>Noch keine Spiele. Nach dem ersten „Alle raten“ oder „Zeitstrahl parallel“ steht hier, wer am besten schätzt.</p></div>';
  if (D.spiele.length) html += `<h2 style="margin-top:20px;font-size:22px">Letzte Spiele</h2>${D.spiele.map(vSpiel).join('')}`;
  if (host && liste.length) html += '<a class="btn full" style="margin-top:14px" href="/api/statistik.csv" download>Alle Tipps als CSV</a>';
  app.innerHTML = html;
}

async function laden() {
  try { D = await api('/api/statistik'); fehler = ''; } catch (e) { fehler = e.message; }
  render();
}

app.addEventListener('click', async (e) => {
  const b = e.target.closest('[data-a]');
  if (!b) return;
  const k = b.dataset.k;
  if (b.dataset.a === 'auf') {
    offen = offen === k ? null : k;
    sicher = '';
    render();
    if (offen && !verlauf[k]) {
      try { verlauf[k] = await api('/api/statistik/spieler/' + encodeURIComponent(k)); } catch { verlauf[k] = []; }
      render();
    }
  } else if (b.dataset.a === 'loeschen') {
    if (sicher !== k) { sicher = k; render(); return; }
    try { await api('/api/statistik/spieler/' + encodeURIComponent(k), { method: 'DELETE' }); offen = null; delete verlauf[k]; } catch (err) { fehler = err.message; }
    sicher = '';
    laden();
  }
});

export async function start() {
  render();
  try { host = !!(await api('/api/ich')).host; } catch { /* egal */ }
  laden();
}
