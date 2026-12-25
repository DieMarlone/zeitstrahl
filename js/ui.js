// Gemeinsame Bausteine für alle Ansichten
export const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

export const lesen = (k) => { try { return JSON.parse(localStorage.getItem(k)); } catch { return null; } };
export const schreiben = (k, v) => { try { v == null ? localStorage.removeItem(k) : localStorage.setItem(k, JSON.stringify(v)); } catch { /* voll oder gesperrt */ } };

const DEK = { 1950: '#9fd3ff', 1960: '#a6f0c6', 1970: '#ffb38a', 1980: '#ff9fd1', 1990: '#c9b3ff', 2000: '#ffe17a', 2010: '#8ef0ea', 2020: '#ffc4c4' };
export const farbe = (y) => DEK[Math.min(2020, Math.max(1950, Math.floor(y / 10) * 10))];

// Verdeckte Karte: Schallplatte, im Kassetten-Design eine Kassette (CSS blendet je nach data-skin um)
export const vinyl = `<svg class="bild-platte" viewBox="0 0 200 200" aria-hidden="true"><defs><radialGradient id="g" cx="40%" cy="35%"><stop offset="0" stop-color="#3a3340"/><stop offset="1" stop-color="#0d0b0f"/></radialGradient></defs>
<circle cx="100" cy="100" r="98" fill="url(#g)"/>${[86, 76, 66, 56, 48].map((r) => `<circle cx="100" cy="100" r="${r}" fill="none" stroke="#fff" stroke-opacity=".07" stroke-width="1.5"/>`).join('')}
<path d="M40 60a70 70 0 0 1 40-26" stroke="#fff" stroke-opacity=".25" stroke-width="5" fill="none" stroke-linecap="round"/>
<circle cx="100" cy="100" r="36" style="fill:var(--acc)"/><text x="100" y="114" text-anchor="middle" font-size="40" fill="#fff" style="font-family:var(--disp)">?</text><circle cx="100" cy="100" r="4" fill="#0d0b0f"/></svg>
<svg class="bild-kassette" viewBox="0 0 240 150" aria-hidden="true"><rect x="4" y="4" width="232" height="142" rx="12" style="fill:var(--acc2);stroke:var(--ink)" stroke-width="4"/><rect x="24" y="20" width="192" height="44" rx="4" style="fill:var(--card)"/><text x="120" y="52" text-anchor="middle" font-size="28" style="fill:var(--ink);font-family:var(--disp)">MIX ?</text><rect x="56" y="78" width="128" height="40" rx="20" style="fill:var(--ink)" fill-opacity=".15"/><circle class="spule" cx="82" cy="98" r="14" style="fill:var(--card);stroke:var(--ink)" stroke-width="3" stroke-dasharray="6 4"/><circle class="spule" cx="158" cy="98" r="14" style="fill:var(--card);stroke:var(--ink)" stroke-width="3" stroke-dasharray="6 4"/><path d="M60 146l14-20h92l14 20" fill="none" style="stroke:var(--ink)" stroke-width="4"/></svg>`;

// ---------- Designs ----------
export const DESIGNS = { platte: 'Platte', kassette: 'Kassette', disco: 'Disco' };
const DESIGN_KEY = 'zeitstrahl-design';
export const gemerktesDesign = () => (DESIGNS[lesen(DESIGN_KEY)] ? lesen(DESIGN_KEY) : 'platte');
export function designSetzen(d, merken = false) {
  if (!DESIGNS[d]) d = 'platte';
  document.documentElement.dataset.skin = d;
  if (merken) schreiben(DESIGN_KEY, d);
}
export const designWahl = (akt, aktion = 'design') => `<div class="designwahl" role="group" aria-label="Design">${Object.entries(DESIGNS).map(([k, n]) =>
  `<button class="${k === akt ? 'pri' : ''}" data-a="${aktion}" data-skin-wahl="${k}" aria-pressed="${k === akt}">${n}</button>`).join('')}</div>`;
export const icoPlay = '<svg width="20" height="20" viewBox="0 0 20 20" aria-hidden="true"><path d="M5 3l12 7-12 7z" fill="currentColor"/></svg>';
export const icoPause = '<svg width="18" height="18" viewBox="0 0 20 20" aria-hidden="true"><path d="M4 3h4v14H4zM12 3h4v14h-4z" fill="currentColor"/></svg>';
export const icoVorn = '<svg width="18" height="18" viewBox="0 0 20 20" aria-hidden="true"><path d="M4 3h3v14H4zM17 3v14L8 10z" fill="currentColor"/></svg>';

export const karte = (s) => `<div class="c"><div class="yr" style="background:${farbe(s.y)}">${s.y}</div><div><b>${esc(s.t)}</b><span>${esc(s.a)}</span></div></div>`;

// Animationen laufen nur beim Wechsel der Ansicht, nicht bei jedem Neuzeichnen
let letzteSzene = null;
export function szene(el, name) {
  const wechsel = name !== letzteSzene;
  el.classList.toggle('neu', wechsel);
  letzteSzene = name;
  return wechsel;
}

// Neues HTML einsetzen. Innerhalb einer Szene ändert sich nur, was wirklich anders ist,
// sonst springt die Platte bei jeder Nachricht vom Server auf Anfang und Taps gehen verloren.
export function zeichnen(el, html, wechsel) {
  if (wechsel) { el.innerHTML = html; return; }
  const t = document.createElement('template');
  t.innerHTML = html;
  kinderAngleichen(el, t.content);
}

const verwandt = (a, b) => a.nodeName === b.nodeName && (a.id || '') === (b.id || '') && (a.classList?.[0] || '') === (b.classList?.[0] || '');

function kinderAngleichen(alt, neu) {
  let a = alt.firstChild;
  const rest = [...neu.childNodes];
  while (rest.length) {
    const n = rest.shift();
    if (a && !verwandt(a, n) && !rest.some((x) => x.nodeType === 1 && verwandt(a, x))) {
      let b = a;
      while (b && !(b.nodeType === 1 && verwandt(b, n))) b = b.nextSibling;
      while (b && a !== b) { const weg = a; a = a.nextSibling; weg.remove(); }
    }
    if (a && verwandt(a, n)) { angleichen(a, n); a = a.nextSibling; }
    else alt.insertBefore(n, a);
  }
  while (a) { const weg = a; a = a.nextSibling; weg.remove(); }
}

function angleichen(a, n) {
  if (a.nodeType !== 1) { if (a.nodeValue !== n.nodeValue) a.nodeValue = n.nodeValue; return; }
  if (a.isEqualNode(n)) { if (a.type === 'checkbox') a.checked = n.checked; return; }
  const wert = a.getAttribute('value');
  for (const { name } of [...a.attributes]) if (!n.hasAttribute(name) && name !== 'open') a.removeAttribute(name);
  for (const { name, value } of n.attributes) if (a.getAttribute(name) !== value) a.setAttribute(name, value);
  if (a.type === 'checkbox') a.checked = n.checked;
  else if (a.nodeName === 'INPUT' && n.getAttribute('value') !== wert) a.value = n.value;
  // Wird erst nach dem Zeichnen gefüllt
  if (a.matches('[data-pruefung],[data-deckinfo]')) return;
  kinderAngleichen(a, n);
  if (a.nodeName === 'SELECT' && a !== document.activeElement && a.value !== n.value) a.value = n.value;
}

export const korrekturForm = (s) => `<details class="box small korrektur" style="margin-top:14px"><summary>Song stimmt nicht?</summary>
    <p class="mute">Ändert Jahr, Titel und Interpret, wertet die Runde neu und gilt für alle künftigen Spiele.</p>
    <label for="korr">Jahr</label><input id="korr" type="number" inputmode="numeric" min="1900" max="2099" value="${s.y}">
    <label for="korrT">Titel</label><input id="korrT" maxlength="200" autocomplete="off" value="${esc(s.t)}">
    <label for="korrA">Interpret</label><input id="korrA" maxlength="200" autocomplete="off" value="${esc(s.a)}">
    <button class="full" style="margin-top:10px" data-a="korrektur">Übernehmen</button></details>`;
// null, wenn das Jahr nicht passt
export function korrekturWerte() {
  const wert = (id) => document.getElementById(id)?.value.trim() || '';
  const jahr = parseInt(wert('korr'), 10);
  return jahr >= 1900 && jahr <= 2099 ? { jahr, titel: wert('korrT'), interpret: wert('korrA') } : null;
}

export const cover = (pfad) => (pfad ? `<img class="cover" src="${esc(pfad)}" alt="">` : '');
// Ohne Bild lieber gar nichts zeigen als ein kaputtes Symbol
// Ohne diesen Listener reagiert Safari auf dem iPhone nicht auf :active
document.addEventListener('touchstart', () => {}, { passive: true });
document.addEventListener('error', (e) => { if (e.target.classList?.contains('cover')) e.target.remove(); }, true);

// Ohne Frist bliebe die Seite hängen, wenn das WLAN mittendrin weg ist
export async function api(pfad, { method = 'GET', body, headers = {}, frist = 45 } = {}) {
  let res;
  const abbruch = new AbortController();
  const uhr = setTimeout(() => abbruch.abort(), frist * 1000);
  try {
    res = await fetch(pfad, {
      method, credentials: 'same-origin', signal: abbruch.signal,
      headers: { ...(body ? { 'Content-Type': 'application/json' } : {}), ...headers },
      body: body ? JSON.stringify(body) : undefined
    });
  } catch {
    clearTimeout(uhr);
    throw Object.assign(new Error(abbruch.signal.aborted ? 'Das dauert zu lange. Nochmal versuchen.' : 'Keine Verbindung zum Server.'), { status: 0 });
  }
  const d = await res.json().catch(() => null);
  clearTimeout(uhr);
  if (!res.ok) throw Object.assign(new Error(d?.fehler || 'Das hat nicht geklappt.'), { status: res.status });
  return d;
}

// Bildschirm anlassen, solange gespielt wird (wo der Browser es kann)
let sperre = null;
export async function wachHalten(an) {
  try {
    if (an && !sperre && 'wakeLock' in navigator && document.visibilityState === 'visible') {
      sperre = await navigator.wakeLock.request('screen');
      sperre.addEventListener('release', () => { sperre = null; });
    } else if (!an && sperre) { await sperre.release(); sperre = null; }
  } catch { /* nicht erlaubt oder nicht unterstützt */ }
}

// WebSocket mit automatischem Neuverbinden. onNachricht bekommt das geparste JSON.
export function verbinden(url, { onNachricht, onStatus, onAbgelehnt }) {
  let ws = null, versuche = 0, aus = false, timer = null, pingTimer = null;
  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
  const auf = () => {
    if (aus) return;
    const s = ws = new WebSocket(proto + '//' + location.host + url);
    ws.onopen = () => { versuche = 0; onStatus?.(true); };
    ws.onmessage = (e) => { if (s === ws) try { onNachricht(JSON.parse(e.data)); } catch { /* kaputt */ } };
    ws.onclose = () => {
      if (s !== ws) return; // schon durch eine neue Verbindung ersetzt
      onStatus?.(false);
      clearInterval(pingTimer);
      if (aus) return;
      // 1008/403 beim Aufbau: Token ungültig. Browser melden das nur als 1006, daher prüft onAbgelehnt selbst nach.
      versuche++;
      if (versuche >= 3 && onAbgelehnt) onAbgelehnt().then((weiter) => { if (weiter) planen(); });
      else planen();
    };
    clearInterval(pingTimer);
    pingTimer = setInterval(() => senden({ a: 'ping' }), 30000);
  };
  const planen = () => { clearTimeout(timer); timer = setTimeout(auf, Math.min(8000, 500 * 2 ** Math.min(versuche, 4))); };
  const senden = (m) => { if (ws?.readyState === 1) { ws.send(JSON.stringify(m)); return true; } return false; };
  // Nach Bildschirmsperre oder WLAN-Wechsel meldet der Browser eine tote Verbindung oft noch minutenlang
  // als offen. Darum immer frisch verbinden, der Server schickt dann den aktuellen Stand.
  const frisch = () => {
    if (aus) return;
    const alt = ws;
    versuche = 0; clearTimeout(timer); auf();
    alt?.close();
  };
  document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'visible') frisch(); });
  window.addEventListener('online', frisch);
  auf();
  return { senden, schliessen: () => { aus = true; clearInterval(pingTimer); ws?.close(); } };
}

// Countdown, der bis zur Frist herunterzählt (Server schickt die Restzeit, nicht die Uhrzeit)
export function fristAb(restMs) { return restMs == null ? null : Date.now() + restMs; }
export function sekundenBis(frist) { return frist == null ? null : Math.max(0, Math.ceil((frist - Date.now()) / 1000)); }

export const mehrzahl = (n, eins, viele) => `${n.toLocaleString('de-DE')} ${n === 1 ? eins : viele}`;

export const MODUS_NAME = { alle: 'Alle raten', parallel: 'Zeitstrahl parallel', klassik: 'Zeitstrahl klassisch', hoeher: 'Höher oder tiefer', buzzer: 'Buzzer-Runde' };

export const tokenPunkte = (n) => `<span class="tok" aria-label="${n} Token">${'<i class="dot"></i>'.repeat(Math.min(n, 5))}</span>`;

// Kleine Grafiken für die Modus-Karten: zeigen, wer wo spielt
const L = 'stroke="currentColor" stroke-width="3" fill="none" stroke-linejoin="round" stroke-linecap="round"';
export const GRAFIK = {
  handy: `<svg viewBox="0 0 120 64" aria-hidden="true"><rect x="50" y="6" width="20" height="36" rx="4" ${L}/><circle cx="60" cy="36" r="2" fill="currentColor"/>
    <circle cx="22" cy="40" r="8" fill="var(--acc)"/><circle cx="98" cy="40" r="8" fill="var(--acc)"/><circle cx="60" cy="56" r="6" fill="currentColor"/>
    <path d="M34 22q26-20 52 0" ${L} stroke-dasharray="4 6"/></svg>`,
  gross: `<svg viewBox="0 0 120 64" aria-hidden="true"><rect x="28" y="4" width="64" height="36" rx="5" ${L}/><path d="M52 46h16" ${L}/>
    <path d="M40 22h40" ${L}/><circle cx="48" cy="22" r="3.5" fill="var(--acc)"/><circle cx="62" cy="22" r="3.5" fill="var(--acc)"/><circle cx="74" cy="22" r="3.5" fill="var(--acc)"/>
    ${[14, 38, 74, 98].map((x) => `<rect x="${x}" y="48" width="9" height="14" rx="2" ${L}/>`).join('')}</svg>`,
  klassik: `<svg viewBox="0 0 120 64" aria-hidden="true"><path d="M8 32h104" ${L}/>
    ${[14, 36, 80, 102].map((x) => `<rect x="${x - 7}" y="18" width="14" height="28" rx="3" ${L} fill="var(--card)"/>`).join('')}
    <rect x="51" y="14" width="18" height="36" rx="3" fill="var(--acc)"/><path d="M57 25l8 7-8 7z" fill="#fff"/>
    <circle cx="92" cy="8" r="4" fill="var(--acc)"/><circle cx="104" cy="8" r="4" fill="var(--acc)"/></svg>`,
  alle: `<svg viewBox="0 0 120 64" aria-hidden="true"><text x="60" y="34" text-anchor="middle" font-family="Archivo Black,Impact" font-size="28" fill="currentColor">19<tspan fill="var(--acc)">??</tspan></text>
    <rect x="22" y="42" width="76" height="7" rx="3.5" ${L}/><rect x="22" y="42" width="30" height="7" rx="3.5" fill="var(--acc)"/>
    ${[34, 52, 70, 88].map((x) => `<circle cx="${x}" cy="58" r="3.5" fill="currentColor"/>`).join('')}</svg>`,
  parallel: `<svg viewBox="0 0 120 64" aria-hidden="true">${[14, 36, 58].map((y) => `<path d="M10 ${y}h100" ${L} opacity=".35"/>`).join('')}
    ${[[30, 14], [70, 14], [50, 36], [86, 36], [24, 58], [62, 58]].map(([x, y]) => `<rect x="${x - 6}" y="${y - 8}" width="12" height="16" rx="2.5" ${L} fill="var(--card)"/>`).join('')}
    ${[[96, 14], [70, 36], [44, 58]].map(([x, y]) => `<rect x="${x - 6}" y="${y - 8}" width="12" height="16" rx="2.5" fill="var(--acc)"/>`).join('')}</svg>`,
  hoeher: `<svg viewBox="0 0 120 64" aria-hidden="true"><text x="60" y="42" text-anchor="middle" font-family="Archivo Black,Impact" font-size="26" fill="currentColor">1985</text>
    <path d="M20 38V14m-9 9 9-9 9 9" ${L} stroke="var(--acc)"/><path d="M100 26v24m-9-9 9 9 9-9" ${L} stroke="var(--acc)"/></svg>`,
  buzzer: `<svg viewBox="0 0 120 64" aria-hidden="true"><path d="M36 50a24 24 0 0 1 48 0z" fill="var(--acc)" stroke="currentColor" stroke-width="3"/><rect x="28" y="50" width="64" height="8" rx="3" ${L}/>
    <path d="M60 8v8M38 14l5 6M82 14l-5 6" ${L}/><circle cx="16" cy="40" r="4" fill="currentColor"/><circle cx="104" cy="40" r="4" fill="currentColor"/></svg>`
};

// ---------- Auf den Homescreen ----------
let installEvent = null;
window.addEventListener('beforeinstallprompt', (e) => { e.preventDefault(); installEvent = e; document.querySelectorAll('[data-a="installieren"]').forEach((b) => { b.hidden = false; }); });
const istHandy = () => /Android|iPhone|iPad|iPod/i.test(navigator.userAgent) || (navigator.maxTouchPoints > 1 && /Mac/.test(navigator.platform));
const istIOS = () => /iPhone|iPad|iPod/i.test(navigator.userAgent) || (navigator.maxTouchPoints > 1 && /Mac/.test(navigator.platform));
const installiert = () => matchMedia('(display-mode: standalone)').matches || navigator.standalone === true;

export function installHinweis() {
  if (!istHandy() || installiert() || lesen('zeitstrahl-install-weg')) return '';
  const wie = istIOS() ? 'Unten auf <b>Teilen</b> tippen, dann „Zum Home-Bildschirm“.' : 'Im Browser-Menü <b>⋮</b> auf „Zum Startbildschirm hinzufügen“.';
  return `<div class="install" id="install"><div><b>Zeitstrahl auf den Homescreen</b><p class="small">${wie} Dann ist das Spiel beim nächsten Mal mit einem Tipp da.</p></div>
  <div class="row"><button class="pri" data-a="installieren" ${installEvent ? '' : 'hidden'}>Installieren</button><button data-a="install-weg">Später</button></div></div>`;
}

document.addEventListener('click', async (e) => {
  const b = e.target.closest('[data-a="installieren"], [data-a="install-weg"]');
  if (!b) return;
  e.stopPropagation();
  if (b.dataset.a === 'installieren' && installEvent) { installEvent.prompt(); await installEvent.userChoice.catch(() => {}); installEvent = null; }
  schreiben('zeitstrahl-install-weg', true);
  document.getElementById('install')?.remove();
}, true);

// Feste Farbe pro Spieler, damit man sich auf Bildschirm und Handy wiederfindet
const FARBEN = ['#2ec4ff', '#ff2e63', '#ffb000', '#1f9d55', '#9b5cff', '#ff7a00', '#00b3a4', '#e040a0', '#6c8cff', '#c2b200'];
export function spielerFarbe(id) {
  if (typeof id === 'number') return FARBEN[id % FARBEN.length];
  let h = 0;
  for (const c of String(id)) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  return FARBEN[h % FARBEN.length];
}
export const punkt = (id) => `<i class="spdot" style="background:${spielerFarbe(id)}"></i>`;
