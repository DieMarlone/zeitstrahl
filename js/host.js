// Host-Bildschirm für die Raum-Modi: steht für alle sichtbar und spielt die Musik ab.
// Zeigt den laufenden Song erst nach dem Auflösen. Die URI kommt nur hierher und wird nie angezeigt.
import * as pl from './player.js';
import {
  cover, szene,
  esc, lesen, schreiben, mehrzahl, farbe, vinyl, icoPlay, icoPause, icoVorn, karte, api, verbinden, wachHalten,
  fristAb, sekundenBis, MODUS_NAME, tokenPunkte, spielerFarbe, designSetzen, designWahl
} from './ui.js';

// Farbe pro Spieler aus der Reihenfolge im Raum, damit sie eindeutig ist
const farbeVon = (id) => spielerFarbe(Z?.spieler.find((p) => p.id === id)?.farbe ?? id);
const punkt = (id) => `<i class="spdot" style="background:${farbeVon(id)}"></i>`;

const app = document.getElementById('app');
let code = '';
let Z = null;          // letzter Stand vom Server
let beitritt = '';
let verbunden = false;
let verbindung = null;
let frist = null;
let hinweis = '';
let sicher = '';       // Aktion, die gerade bestätigt werden muss
let tonAn = false;     // Nutzer hat geklickt, Browser darf Ton abspielen
let gespielt = '';     // Runde, deren Song schon gestartet wurde
let spielFehler = '';
let startet = false;
let zu = null;         // Raum geschlossen / kein Zugang
let weiterUm = null;   // Zeitpunkt für „Automatisch weiter“
let weiterAus = '';    // Runde, in der „Automatisch weiter“ angehalten wurde

let geraete = null;    // Spotify-Geräte des Hosts, null = noch nicht geladen
let geraeteLaden = false;

const AUTO_SEK = 8;
const E = lesen('zeitstrahl-setup') || {};
const modus = () => (E.modus !== 'connect' && pl.sdkMoeglich() ? 'sdk' : 'connect');
const senden = (m) => { if (!verbindung?.senden(m)) zeigeHinweis('Keine Verbindung, versuche neu …'); };
const klassik = () => Z.einst.modus === 'klassik';
const parallel = () => Z.einst.modus === 'parallel';
const mitKarten = () => parallel() || klassik();
const hoeher = () => Z.einst.modus === 'hoeher';
const buzzer = () => Z.einst.modus === 'buzzer';
let buzzBis = null;   // Countdown für den, der gerade antwortet
let buzzVorher = '';  // wer zuletzt gebuzzert hat, für Pause/Fortsetzen
const zahl = (x) => (x == null ? '–' : x.toLocaleString('de-DE'));
const sek = (ms) => (ms / 1000).toLocaleString('de-DE', { maximumFractionDigits: 1 });
const minSpieler = () => (klassik() ? 2 : 1);

function lueckenText(tl, i) {
  if (!tl.length) return 'Hier';
  if (i === 0) return 'Früher als ' + tl[0].y;
  if (i === tl.length) return 'Später als ' + tl[tl.length - 1].y;
  return 'Zwischen ' + tl[i - 1].y + ' und ' + tl[i].y;
}

// ---------- Kopfleiste ----------
function leiste() {
  const laeuft = Z.phase === 'runde' || Z.phase === 'aufloesung';
  return `<div class="leiste">
    <span class="codechip">${esc(code)}</span>
    <div class="leiste-rechts">
      ${laeuft ? `<button class="schalterknopf ${Z.einst.autoWeiter ? 'an' : ''}" data-a="auto" aria-pressed="${!!Z.einst.autoWeiter}"><i></i>Auto</button>` : ''}
      ${laeuft && Z.spotify ? `<button data-a="pause">${icoPause} Pause</button>` : ''}
      ${Z.phase === 'runde' && !klassik() ? '<button data-a="aufloesen">Runde jetzt beenden</button>' : ''}
      <button data-a="beenden">${sicher === 'beenden' ? 'Wirklich?' : Z.phase === 'ende' || Z.phase === 'lobby' ? 'Raum schließen' : 'Spiel beenden'}</button>
    </div></div>
    ${verbunden ? '' : '<p class="hinweis">Verbindung zum Server weg, versuche neu …</p>'}`;
}

// ---------- Lobby ----------
const chipWahl = (feld, werte, akt, text = (v) => v) => `<div class="chipwahl">${werte.map((v) => `<button class="${v === akt ? 'pri' : ''}" data-a="einst" data-k="${feld}" data-v="${v}" aria-pressed="${v === akt}">${text(v)}</button>`).join('')}</div>`;
const umschalter = (feld, an, text) => `<label class="schalter"><input type="checkbox" data-f="einst" data-k="${feld}" ${an ? 'checked' : ''}> ${text}</label>`;

function einstellungen() {
  const e = Z.einst;
  let html = `<label>Design</label>${designWahl(e.design || 'platte')}<p class="mute small">Gilt auch auf allen Handys.</p>`;
  if (mitKarten()) html += `<label>Karten zum Sieg</label>${chipWahl('ziel', [5, 8, 10, 12, 15], e.ziel)}`;
  else html += `<label>Runden</label>${chipWahl('runden', [10, 15, 20, 30], e.runden)}`;
  const zeiten = buzzer() ? [30, 45, 60, 90] : hoeher() ? [0, 10, 15, 20, 30] : [0, 20, 30, 45, 60];
  if (!klassik()) html += `<label>Sekunden pro Runde</label>${chipWahl('zeit', zeiten, e.zeit, (v) => (v ? v : 'aus'))}`;
  if (e.modus === 'alle') html += umschalter('zeitbonus', e.zeitbonus, 'Zeitbonus für schnelle Tipps');
  if (hoeher()) html += umschalter('zeitbonus', e.zeitbonus, 'Schnell und richtig: +1 extra');
  html += umschalter('autoWeiter', e.autoWeiter, `Automatisch weiter nach ${AUTO_SEK} Sekunden`);
  if (Z.spotify) html += umschalter('zufallsStart', e.zufallsStart, 'Song irgendwo zwischen Sekunde 30 und 60 starten');
  return html;
}

function vLobby() {
  const basis = beitritt.replace(/\/r\/[A-Z]{4}$/, '');
  const genug = Z.spieler.length >= minSpieler();
  return `${leiste()}
  <div class="lobby3">
    <div class="box qr">${beitritt ? `<img src="/api/qr.svg?d=${encodeURIComponent(beitritt)}" alt="QR-Code zum Beitreten" width="320" height="320">` : ''}
      <p class="mute small">Mit der Handykamera scannen</p>
      <div class="kacheln" aria-label="Raumcode ${esc(code)}">${[...code].map((c) => `<span>${c}</span>`).join('')}</div>
      <p class="small">oder <b>${esc(basis.replace(/^https?:\/\//, ''))}/j</b> öffnen und den Code eingeben</p></div>
    <div class="box">
      <h1 style="font-size:clamp(26px,3vw,38px)">${esc(MODUS_NAME[Z.einst.modus])}</h1>
      <h2 style="font-size:22px;margin-top:14px">${mehrzahl(Z.spieler.length, 'Spieler', 'Spieler')}</h2>
      ${Z.spieler.length ? `<ul class="spielerliste">${Z.spieler.map((p) => `<li class="${p.online ? '' : 'offline'}">${punkt(p.id)}<b>${esc(p.name)}</b>
        <button data-a="entfernen" data-id="${esc(p.id)}" aria-label="${esc(p.name)} entfernen">${sicher === 'weg' + p.id ? 'Raus?' : '×'}</button></li>`).join('')}</ul>`
        : '<p class="mute">Warten auf Spieler …</p>'}
      ${tonZeile()}
      <button class="pri full play" style="margin-top:14px" data-a="start" ${genug ? '' : 'disabled'}>${icoPlay} Spiel starten</button>
      ${genug ? '' : `<p class="mute small" style="text-align:center">Mindestens ${minSpieler()} Spieler nötig</p>`}
    </div>
    <div class="box"><h2 style="font-size:22px">Einstellungen</h2>${einstellungen()}
      <p class="mute small" style="margin-top:14px">${mehrzahl(Z.songs, 'Song', 'Songs')} im Deck</p></div>
  </div>`;
}

function tonZeile() {
  if (!Z.spotify) return '<p class="hinweis">Ohne Spotify: Musik läuft woanders. Den Titel kannst du dir pro Runde einzeln anzeigen lassen.</p>';
  const wahl = pl.sdkMoeglich() ? `<label>Wo läuft die Musik?</label><div class="chipwahl">
    <button class="${modus() === 'sdk' ? 'pri' : ''}" data-a="tonmodus" data-v="sdk" aria-pressed="${modus() === 'sdk'}">Dieser Browser</button>
    <button class="${modus() === 'connect' ? 'pri' : ''}" data-a="tonmodus" data-v="connect" aria-pressed="${modus() === 'connect'}">Spotify-Gerät</button></div>` : '';
  if (modus() === 'sdk') {
    return wahl + (tonAn ? '<p class="mute small">Ton ist an: Dieser Browser spielt die Musik.</p>'
      : '<button class="full" data-a="ton" style="margin-top:10px">Ton testen</button><p class="mute small">Laptop an die Box. Soll die Musik woanders laufen, nimm „Spotify-Gerät“.</p>');
  }
  return wahl + geraetWahl();
}

// Spotify Connect: Box, Fernseher oder ein Handy mit Spotify-App spielt, dieser Bildschirm steuert nur.
function geraetWahl() {
  const gemerkt = pl.gemerktesGeraet();
  const liste = geraete == null
    ? `<p class="mute small">${geraeteLaden ? 'Suche Geräte …' : 'Noch keine Geräte geladen.'}</p>`
    : geraete.length
      ? `<select id="geraet" aria-label="Spotify-Gerät"><option value="">Gerät wählen …</option>${geraete.map((d) => `<option value="${esc(d.id)}" ${d.id === gemerkt ? 'selected' : ''}>${esc(d.name)} (${esc(d.type)})</option>`).join('')}</select>`
      : '<p class="fehler small">Kein Gerät gefunden.</p>';
  return `${liste}
    <button class="full" style="margin-top:8px" data-a="geraete" ${geraeteLaden ? 'disabled' : ''}>Geräte neu laden</button>
    <p class="mute small">Taucht die Box nicht auf: Spotify-App öffnen, kurz was auf der Box abspielen, dann „Geräte neu laden“.</p>`;
}

async function geraeteHolen() {
  if (geraeteLaden) return;
  geraeteLaden = true; render();
  try {
    geraete = await pl.geraete();
    const gemerkt = pl.gemerktesGeraet();
    if (!geraete.some((g) => g.id === gemerkt)) {
      const neu = geraete.find((g) => g.is_active) || geraete[0];
      pl.geraetMerken(neu?.id || null);
    }
  } catch (e) { geraete = []; spielFehler = pl.fehlerText(e); }
  geraeteLaden = false; render();
}

// ---------- Linke Spalte: Platte, Countdown, Wiedergabe bzw. aufgedeckter Song ----------
function kartenspalte() {
  const r = Z.runde;
  if (Z.phase === 'aufloesung') {
    const s = Z.aufloesung.song;
    const rest = weiterUm ? Math.max(0, Math.ceil((weiterUm - Date.now()) / 1000)) : null;
    return `<div class="spalte-karte aufgedeckt">
      <div class="songkarte">${cover(s.cover)}<div class="yr" style="background:${farbe(s.y)}">${s.y}</div><b>${esc(s.t)}</b><span>${esc(s.a)}</span></div>
      ${hoeher() && r.ref ? `<p>Vergleich war <b>${r.ref}</b>: ${s.y === r.ref ? 'gleich, alles zählt' : s.y < r.ref ? '<b>früher</b>' : '<b>später</b>'}</p>` : ''}
      ${rest != null ? `<p class="mute" id="weiterin">Weiter in ${rest} s</p>` : ''}
      <div class="row" style="justify-content:center">
        <button class="pri" data-a="weiter">${letzteRunde() ? 'Zum Ergebnis' : 'Weiter'}</button>
        ${rest != null ? '<button data-a="anhalten">Anhalten</button>' : ''}
      </div></div>`;
  }
  const s = sekundenBis(frist);
  return `<div class="spalte-karte">
    <div class="rec">${vinyl}</div>
    ${s != null ? `<div class="ring ${s <= 5 ? 'knapp' : ''}" id="countdown">${s}</div>` : `<div class="ring ruhig" title="Runde">${r.nr}</div>`}
    ${wiedergabe()}
  </div>`;
}

function wiedergabe() {
  const r = Z.runde;
  if (!Z.spotify) {
    return r.song ? `<p class="small" style="text-align:center"><b>${esc(r.song.t)}</b><br>${esc(r.song.a)}<br><span class="mute">Nur für die Spielleitung</span></p>`
      : `<button class="full" data-a="zeigen">${sicher === 'zeigen' ? 'Wirklich? Steht dann hier' : 'Song für die Spielleitung zeigen'}</button>`;
  }
  if (r.uriFehler) return '<p class="fehler small" style="text-align:center">Diesen Song findet Spotify nicht.</p><button class="full" data-a="ueberspringen">Überspringen</button>';
  return `<button class="pri full" data-a="play" ${startet || !r.uri ? 'disabled' : ''}>${icoPlay} ${!r.uri ? 'Lade …' : startet ? 'Starte …' : 'Abspielen'}</button>
  <button class="full" data-a="play" ${r.uri ? '' : 'disabled'}>${icoVorn} Von vorn</button>
  ${spielFehler ? `<p class="fehler small" style="text-align:center">${esc(spielFehler)}</p>${modus() === 'connect' ? geraetWahl() : ''}` : ''}`;
}

function letzteRunde() {
  if (mitKarten()) return Z.spieler.some((p) => p.karten >= Z.einst.ziel);
  return Z.runde.nr >= Z.einst.runden || (Z.einst.punktziel && Z.spieler.some((p) => p.punkte >= Z.einst.punktziel));
}

// ---------- Rangliste mit Fortschritt und Mini-Zeitstrahl ----------
function abwText(abw) {
  if (abw == null) return '';
  if (abw === 0) return 'exakt';
  return (abw > 0 ? '+' : '−') + Math.abs(abw);
}

function rangliste() {
  const zs = Object.fromEntries((Z.zeitstrahlen || []).map((z) => [z.id, z.karten]));
  const tipps = Object.fromEntries((Z.aufloesung?.tipps || []).map((t) => [t.id, t]));
  const maxPunkte = Math.max(10, ...Z.spieler.map((p) => p.punkte));
  return `<ol class="rangliste">${Z.spieler.map((p) => {
    const wert = mitKarten() ? p.karten / Z.einst.ziel : p.punkte / maxPunkte;
    const t = tipps[p.id];
    let ergebnis = '';
    const bz = Z.buzzer;
    if (Z.phase === 'runde' && buzzer()) ergebnis = bz?.buzz?.id === p.id ? '<span class="marke">buzzert!</span>' : bz?.gesperrt.includes(p.id) ? '<span class="bad">raus</span>' : '';
    else if (Z.phase === 'runde' && !klassik()) ergebnis = p.abgegeben ? '<span class="ok">✓ fertig</span>' : '<span class="mute">tippt …</span>';
    if (Z.phase === 'aufloesung' && buzzer()) {
      ergebnis = t ? `<b>+${t.punkte}</b>${t.titelOk ? ' <span class="marke">Titel</span>' : ''}${t.interpretOk ? ' <span class="marke">Interpret</span>' : ''}` : '';
    } else if (Z.phase === 'aufloesung' && hoeher()) {
      ergebnis = !t ? '<span class="mute">kein Tipp</span>' : `${t.wahl === 'frueher' ? 'früher' : 'später'} ${t.richtig ? '<span class="ok">✓</span>' : '<span class="bad">✗</span>'} <b>+${t.punkte}</b>`;
    } else if (Z.phase === 'aufloesung' && !klassik()) {
      ergebnis = !t ? '<span class="mute">kein Tipp</span>'
        : parallel() ? (t.richtig ? '<span class="ok">✓ Karte</span>' : '<span class="bad">✗ daneben</span>') + (t.punkte ? ' <span class="marke">Bonus</span>' : '')
          : `<b>${t.jahr}</b> <span class="mute">${abwText(t.abw)}</span> <b>+${t.punkte}</b>${t.titelOk ? ' <span class="marke">Titel</span>' : ''}${t.interpretOk ? ' <span class="marke">Interpret</span>' : ''}`;
    }
    const dran = klassik() && Z.klassik?.aktiv === p.id && Z.phase !== 'ende';
    return `<li class="${dran ? 'dran' : ''} ${p.online ? '' : 'offline'}" style="--sp:${farbeVon(p.id)}">
      <span class="platz">${p.platz}</span>
      <div class="wer"><span>${punkt(p.id)}<b>${esc(p.name)}</b></span>
        <span class="mute">${mitKarten() ? `${p.karten}/${Z.einst.ziel} · noch ${Math.max(0, Z.einst.ziel - p.karten)}` : mehrzahl(p.punkte, 'Punkt', 'Punkte')}</span>
        ${klassik() ? tokenPunkte(p.tok) : ''}</div>
      <div class="verlauf">
        <div class="fortschritt"><i style="width:${Math.min(100, Math.round(wert * 100))}%"></i></div>
        ${zs[p.id] ? `<div class="mini">${zs[p.id].map((k) => `<span class="minikarte" style="background:${farbe(k.y)}" title="${esc(k.t)} – ${esc(k.a)}">${k.y}</span>`).join('')}</div>` : ''}
      </div>
      <div class="ergebnis">${ergebnis}</div>
    </li>`;
  }).join('')}</ol>`;
}

function zusammenfassung() {
  const a = Z.aufloesung;
  if (!a) return '';
  if (buzzer()) {
    const w = a.tipps[0];
    return `<p class="zusammen">${w ? `${esc(w.name)} hat's erkannt!` : 'Keiner hat\'s erkannt.'}</p>${versuche()}`;
  }
  if (hoeher()) {
    const ja = a.tipps.filter((t) => t.richtig).length;
    return `<p class="zusammen">${mehrzahl(ja, 'Tipp war', 'Tipps waren')} richtig, ${mehrzahl(a.tipps.length - ja, 'Tipp war', 'Tipps waren')} falsch.</p>`;
  }
  if (parallel()) {
    const ja = a.tipps.filter((t) => t.richtig).length;
    return `<p class="zusammen">${a.song.y}: ${mehrzahl(ja, 'Spieler hat', 'Spieler haben')} die Karte, ${mehrzahl(a.tipps.length - ja, 'Spieler lag', 'Spieler lagen')} daneben.</p>`;
  }
  const exakt = a.tipps.filter((t) => t.abw === 0).map((t) => t.name);
  const nah = a.tipps.filter((t) => t.abw != null && Math.abs(t.abw) <= 2).length;
  const rest = nah ? `${mehrzahl(nah, 'Tipp lag', 'Tipps lagen')} höchstens 2 Jahre daneben.` : 'Keiner lag näher als 3 Jahre dran.';
  return `<p class="zusammen">${a.song.y}: ${exakt.length ? esc(exakt.join(' & ')) + ' exakt! ' : ''}${rest}</p>`;
}

function korrektur() {
  const s = Z.aufloesung.song;
  return `<details class="box small" style="margin-top:14px"><summary>Jahr falsch?</summary>
    <p class="mute">Korrigiert die Wertung dieser Runde und merkt sich das Jahr für alle künftigen Spiele.</p>
    <div class="pl"><input id="korr" type="number" inputmode="numeric" min="1900" max="2099" value="${s.y}"><button data-a="jahr" style="width:auto;padding:0 16px">Ändern</button></div>
  </details>`;
}

// ---------- Runde und Auflösung (Alle raten, parallel) ----------
function vBrett() {
  const r = Z.runde;
  const titel = mitKarten() ? `Wer zuerst ${Z.einst.ziel} Karten hat` : `Runde ${r.nr} von ${Z.einst.runden}`;
  const abgegeben = Z.spieler.filter((p) => p.abgegeben).length;
  const frage = hoeher() && Z.phase === 'runde' && r.ref ? `<div class="hfrage">Früher oder später als <span class="yr" style="background:${farbe(r.ref)}">${r.ref}</span>?</div>` : '';
  return `${leiste()}<h1 class="brett-titel">${titel}</h1>${frage}
  <div class="brett">
    ${kartenspalte()}
    <div>
      ${buzzer() && Z.phase === 'runde' ? buzzerStatus() : ''}
      ${rangliste()}
      ${Z.phase === 'runde' && buzzer() ? '<div class="row" style="margin-top:10px;justify-content:flex-end"><button data-a="ueberspringen" style="flex:0 1 auto">' + (sicher === 'ueberspringen' ? 'Wirklich?' : 'Song überspringen') + '</button></div>'
        : Z.phase === 'runde' ? `<div class="festgelegt"><div class="fortschritt"><i style="width:${Math.round((abgegeben / Math.max(1, Z.spieler.length)) * 100)}%"></i></div><span id="abgabe">${abgegeben} von ${Z.spieler.length} festgelegt</span></div>
        <div class="row" style="margin-top:10px;justify-content:flex-end"><button data-a="ueberspringen" style="flex:0 1 auto">${sicher === 'ueberspringen' ? 'Wirklich? Tipps verfallen' : 'Song überspringen'}</button></div>`
        : zusammenfassung() + korrektur()}
    </div>
  </div>`;
}

// ---------- Buzzer ----------
function buzzerStatus() {
  const b = Z.buzzer;
  const s = b.buzz ? sekundenBis(buzzBis) : null;
  return `<div class="buzzstatus ${b.buzz ? 'an' : ''}">${b.buzz
    ? `<b>${esc(b.buzz.name)} hat gebuzzert!</b><span>antwortet am Handy … <b id="buzzrest">${s}</b> s</span>`
    : `<b>Wer weiß es?</b><span>Buzzer ist frei${b.gesperrt.length ? `, ${mehrzahl(b.gesperrt.length, 'Spieler ist', 'Spieler sind')} raus` : ''}.</span>`}</div>${versuche()}`;
}

function versuche() {
  const v = Z.buzzer?.versuche || [];
  if (!v.length) return '';
  const gewonnen = new Set((Z.aufloesung?.tipps || []).map((t) => t.id));
  return `<ul class="versuche">${v.map((x) => `<li>${esc(x.name)}: ${x.zeit ? '<span class="mute">Zeit abgelaufen</span>'
    : `„${esc([x.titel, x.interpret].filter(Boolean).join(' – '))}“ ${x.ok ? '<span class="ok">✓</span>' : '<span class="bad">✗</span>'}`}
    ${!x.ok && !x.zeit && !gewonnen.has(x.id) ? `<button data-a="gelten" data-id="${esc(x.id)}">Gelten lassen</button>` : ''}</li>`).join('')}</ul>`;
}

// ---------- Zeitstrahl klassisch ----------
function grosserZeitstrahl(k) {
  const tl = k.zeitstrahl;
  const wer = (i) => {
    if (i === k.slot) return { name: k.name, id: k.aktiv, richtig: k.schritt === 'aufgeloest' ? !!k.ok : undefined };
    const c = k.ch.find((x) => x.slot === i);
    return c ? { name: c.name, id: c.id, richtig: c.richtig } : null;
  };
  const luecke = (i) => {
    const w = k.schritt === 'legen' ? null : wer(i);
    if (!w) return '<div class="hluecke"></div>';
    const zeichen = w.richtig === true ? ' ✓' : w.richtig === false ? ' ✗' : '';
    return `<div class="hluecke belegt ${i === k.slot ? 'aktiv' : ''}" style="--sp:${farbeVon(w.id)}"><span>${esc(w.name)}${zeichen}</span></div>`;
  };
  return `<div class="hzeitstrahl">${tl.map((c, i) => luecke(i) + `<div class="hkarte" style="background:${farbe(c.y)}"><b>${c.y}</b><span>${esc(c.t)}</span></div>`).join('')}${luecke(tl.length)}</div>`;
}

function vKlassik() {
  const k = Z.klassik;
  const text = k.schritt === 'legen' ? 'legt gerade am Handy …'
    : `legt <b>${esc(lueckenText(k.zeitstrahl, k.slot).toLowerCase())}</b>. ${k.frei ? 'Wer widerspricht? Kostet 1 Token.' : 'Keiner kann mehr widersprechen.'}`;
  return `${leiste()}
  <h1 class="brett-titel" style="text-decoration:underline;text-decoration-color:${farbeVon(k.aktiv)};text-decoration-thickness:8px;text-underline-offset:10px">${esc(k.name)} ist dran</h1>
  <p class="brett-unter">${text}</p>
  <div class="brett">
    ${kartenspalte()}
    <div>
      ${k.gekauft ? `<p class="hinweis">${esc(k.name)} hat eine Karte gekauft: <b>${esc(k.gekauft.t)}</b> (${k.gekauft.y})</p>` : ''}
      ${grosserZeitstrahl(k)}
      <div class="row" style="margin:14px 0;justify-content:flex-end">
        <button class="pri" style="flex:0 1 auto" data-a="aufloesen" ${k.schritt === 'widerspruch' ? '' : 'disabled'}>Auflösen</button>
        <button style="flex:0 1 auto" data-a="ueberspringen">${sicher === 'ueberspringen' ? 'Wirklich?' : 'Song überspringen'}</button>
      </div>
      ${rangliste()}
    </div>
  </div>`;
}

function vKlassikAufl() {
  const k = Z.klassik;
  const verdikt = k.ok ? `Richtig, die Karte gehört ${esc(k.name)}!` : k.gotName ? `${esc(k.gotName)} klaut die Karte!` : 'Daneben, die Karte ist weg!';
  return `${leiste()}
  <h1 class="brett-titel ${k.got ? 'ok' : 'bad'}">${verdikt}</h1>
  <div class="brett">
    ${kartenspalte()}
    <div>
      ${grosserZeitstrahl(k)}
      <button class="full ${k.knew ? 'pri' : ''}" style="margin:14px 0" data-a="gewusst">${k.knew ? `${esc(k.name)} wusste Titel & Interpret: +1 Token` : `Wusste ${esc(k.name)} Titel & Interpret?`}</button>
      ${rangliste()}
      ${korrektur()}
    </div>
  </div>`;
}

// ---------- Ende ----------
function statKarte(s) {
  const zeilen = [];
  if (mitKarten()) {
    zeilen.push(['Karten', s.karten], ['Richtig gelegt', `${s.richtig} von ${s.runden}`]);
    if (klassik()) zeilen.push(['Geklaut', s.geklaut], ['Widersprochen', s.widersprochen], ['Token übrig', s.tok]);
  } else if (hoeher()) {
    zeilen.push(['Punkte', s.punkte], ['Richtig', `${s.richtig} von ${s.runden}`]);
  } else if (buzzer()) {
    zeilen.push(['Punkte', s.punkte], ['Runden gewonnen', s.richtig]);
  } else {
    zeilen.push(['Punkte', s.punkte], ['Exakt', s.exakt], ['Höchstens 2 daneben', s.nah]);
    if (s.avgAbw != null) zeilen.push(['Ø daneben', mehrzahl(s.avgAbw, 'Jahr', 'Jahre')]);
    if (s.tendenz != null && Math.abs(s.tendenz) >= 0.5) zeilen.push(['Tendenz', `schätzt ${zahl(Math.abs(s.tendenz))} Jahre zu ${s.tendenz < 0 ? 'früh' : 'spät'}`]);
  }
  if (s.bestesJz != null) zeilen.push(['Liegt dir', `${s.bestesJz}er`]);
  if (s.schwachJz != null) zeilen.push(['Liegt dir nicht', `${s.schwachJz}er`]);
  if (s.serie > 1) zeilen.push(['Beste Serie', `${s.serie} in Folge`]);
  if (s.schnellste != null && !klassik()) zeilen.push(['Schnellster Tipp', sek(s.schnellste) + ' s']);
  if (s.titel || s.interpret) zeilen.push(['Erkannt', `${s.titel}× Titel, ${s.interpret}× Interpret`]);
  return `<div class="box statkarte" style="border-top:8px solid ${farbeVon(s.id)}"><b>${s.platz}. ${esc(s.name)}</b>
  <dl>${zeilen.map(([k, v]) => `<dt>${k}</dt><dd>${v}</dd>`).join('')}</dl></div>`;
}

function songHighlight(titel, s, einheit) {
  if (!s) return '';
  return `<div class="box"><span class="mute small">${titel}</span>${karte(s)}<p class="small mute" style="margin-top:6px">${einheit(s)}</p></div>`;
}

function vEnde() {
  const st = Z.stat;
  const sieger = Z.sieger || [];
  const proz = (s) => `${Math.round(s.wert * 100)} % lagen daneben`;
  const jahre = (s) => `im Schnitt ${mehrzahl(s.wert, 'Jahr', 'Jahre')} daneben`;
  return `${leiste()}
  <h1 class="sieger" style="text-align:center;margin:14px 0">${sieger.length > 1 ? 'Gleichstand: ' + sieger.map(esc).join(' & ') : sieger.length ? esc(sieger[0]) + ' gewinnt!' : 'Spiel vorbei'}</h1>
  ${rangliste()}
  ${st ? `<div class="statgrid">${st.spieler.map(statKarte).join('')}</div>
  <div class="statgrid">
    ${songHighlight('Am schwersten', st.schwerster, parallel() || hoeher() ? proz : jahre)}
    ${songHighlight('Am leichtesten', st.leichtester, parallel() || hoeher() ? proz : jahre)}
    ${songHighlight('Größter Ausreißer', st.ausreisser, (s) => `${esc(s.wer)} lag ${mehrzahl(s.wert, 'Jahr', 'Jahre')} daneben`)}
  </div>` : ''}
  <button class="pri full" data-a="nochmal">Nochmal, gleiche Leute</button>
  <a class="btn full" style="margin-top:10px" href="/statistik">Statistik über alle Spiele</a>`;
}

// ---------- Zeichnen ----------
function render() {
  document.title = 'Zeitstrahl';
  let html;
  if (zu) html = `<h1>Raum ${esc(code)}</h1><p>${esc(zu)}</p><a class="btn full" href="/">Zur Startseite</a>`;
  else if (!Z) html = `<h1>Raum ${esc(code)}</h1><p class="mute">Verbinde …</p>`;
  else if (Z.phase === 'lobby') html = vLobby();
  else if (Z.phase === 'ende') html = vEnde();
  else if (klassik() && Z.klassik) html = Z.phase === 'runde' ? vKlassik() : vKlassikAufl();
  else html = vBrett();
  if (hinweis) html = `<div class="toast">${esc(hinweis)}</div>` + html;
  const korr = document.getElementById('korr')?.value;
  const offen = document.querySelector('details')?.open;
  szene(app, Z && !zu ? [Z.phase, Z.runde?.nr, Z.klassik?.schritt, Z.klassik?.aktiv].join('|') : 'start');
  app.innerHTML = html;
  if (korr && document.getElementById('korr')) document.getElementById('korr').value = korr;
  if (offen && document.querySelector('details')) document.querySelector('details').open = true;
}

// ---------- Wiedergabe ----------
async function abspielen() {
  const r = Z?.runde;
  if (!Z?.spotify || !r?.uri || startet) return;
  startet = true; spielFehler = ''; render();
  try {
    await pl.abspielen(modus(), r.uri, r.startMs);
    gespielt = r.nr + '|' + r.uri;
    tonAn = true;
  } catch (e) { spielFehler = pl.fehlerText(e); }
  startet = false; render();
}

function nachStand(neu) {
  const alt = Z;
  Z = neu;
  designSetzen(neu.einst?.design, true);
  if (neu.phase === 'runde' && neu.runde?.rest != null) frist = fristAb(neu.runde.rest);
  else if (neu.phase !== 'runde') frist = null;
  const rundeNeu = !alt || alt.phase !== neu.phase || alt.runde?.nr !== neu.runde?.nr;
  if (rundeNeu) { sicher = ''; window.scrollTo(0, 0); }
  // Automatisch weiter: Countdown pro Auflösung, Anhalten gilt nur für diese Runde
  const schluessel = neu.runde?.nr + '|' + neu.phase;
  if (neu.phase === 'aufloesung' && neu.einst.autoWeiter && weiterAus !== schluessel) { if (rundeNeu || !weiterUm) weiterUm = Date.now() + AUTO_SEK * 1000; }
  else weiterUm = null;
  if (neu.phase === 'runde' && neu.runde?.uri && tonAn && gespielt !== neu.runde.nr + '|' + neu.runde.uri) abspielen();
  // Buzzer: Musik anhalten, solange jemand antwortet, danach weiter
  const buzzJetzt = neu.phase === 'runde' ? neu.buzzer?.buzz?.id || '' : '';
  buzzBis = neu.buzzer?.buzz ? fristAb(neu.buzzer.buzz.rest) : null;
  if (neu.spotify && buzzJetzt !== buzzVorher) {
    if (buzzJetzt) pl.pausieren(modus()).catch(() => {});
    else if (neu.phase === 'runde' && buzzVorher && alt?.runde?.nr === neu.runde?.nr) pl.fortsetzen(modus()).catch(() => {});
  }
  buzzVorher = buzzJetzt;
  if (neu.phase === 'ende' && alt && alt.phase !== 'ende' && Z.spotify) pl.pausieren(modus()).catch(() => {});
  wachHalten(neu.phase === 'runde' || neu.phase === 'aufloesung');
  render();
  if (neu.spotify && modus() === 'connect' && geraete == null) geraeteHolen();
}

setInterval(() => {
  const el = document.getElementById('countdown');
  if (el && frist != null) {
    const s = sekundenBis(frist);
    el.textContent = s;
    el.classList.toggle('knapp', s <= 5);
  }
  const br = document.getElementById('buzzrest');
  if (br && buzzBis != null) br.textContent = sekundenBis(buzzBis);
  if (weiterUm) {
    const rest = Math.max(0, Math.ceil((weiterUm - Date.now()) / 1000));
    const w = document.getElementById('weiterin');
    if (w) w.textContent = `Weiter in ${rest} s`;
    if (rest <= 0 && Z?.phase === 'aufloesung') { weiterUm = null; senden({ a: 'weiter' }); }
  }
}, 250);

let hinweisTimer = null;
function zeigeHinweis(t) {
  hinweis = t; render();
  clearTimeout(hinweisTimer);
  hinweisTimer = setTimeout(() => { hinweis = ''; render(); }, 3000);
}

const einstSetzen = (k, v) => senden({ a: 'einst', einst: { ...Z.einst, [k]: v } });

app.addEventListener('change', (e) => {
  const t = e.target;
  if (t.dataset.f === 'einst') einstSetzen(t.dataset.k, t.checked);
  else if (t.id === 'geraet') { pl.geraetMerken(t.value || null); spielFehler = ''; render(); }
});

app.addEventListener('click', async (e) => {
  const b = e.target.closest('[data-a]');
  if (!b || b.disabled) return;
  const a = b.dataset.a;
  const bestaetigen = (k) => { if (sicher !== k) { sicher = k; render(); return false; } sicher = ''; return true; };
  // Jeder Klick ist eine Nutzergeste: ab jetzt darf der Browser Ton abspielen
  if (Z?.spotify && modus() === 'sdk' && !tonAn && ['start', 'ton', 'play', 'weiter'].includes(a)) {
    try { await pl.sdkStarten(); tonAn = true; } catch (err) { spielFehler = pl.fehlerText(err); }
  }
  switch (a) {
    case 'ton': render(); return;
    case 'tonmodus':
      E.modus = b.dataset.v; schreiben('zeitstrahl-setup', E);
      if (modus() === 'connect') { tonAn = true; if (geraete == null) geraeteHolen(); } else tonAn = false;
      render(); return;
    case 'geraete': spielFehler = ''; geraeteHolen(); return;
    case 'start': tonAn = tonAn || !Z.spotify || modus() !== 'sdk'; senden({ a: 'start' }); return;
    case 'einst': einstSetzen(b.dataset.k, +b.dataset.v); return;
    case 'design': designSetzen(b.dataset.skinWahl, true); einstSetzen('design', b.dataset.skinWahl); return;
    case 'auto':
      if (Z.phase === 'aufloesung' && Z.einst.autoWeiter) weiterAus = Z.runde?.nr + '|aufloesung';
      senden({ a: 'auto' });
      return;
    case 'anhalten': weiterUm = null; weiterAus = Z.runde?.nr + '|' + Z.phase; render(); return;
    case 'entfernen': if (bestaetigen('weg' + b.dataset.id)) senden({ a: 'entfernen', id: b.dataset.id }); return;
    case 'play': abspielen(); return;
    case 'pause': pl.pausieren(modus()).catch((err) => { spielFehler = pl.fehlerText(err); render(); }); return;
    case 'aufloesen': senden({ a: 'aufloesen' }); return;
    case 'ueberspringen': if (bestaetigen('ueberspringen')) senden({ a: 'ueberspringen' }); return;
    case 'zeigen': if (bestaetigen('zeigen')) senden({ a: 'zeigen' }); return;
    case 'weiter': weiterUm = null; senden({ a: 'weiter' }); return;
    case 'gewusst': senden({ a: 'gewusst' }); return;
    case 'gelten': senden({ a: 'gelten', id: b.dataset.id }); return;
    case 'nochmal': senden({ a: 'nochmal' }); return;
    case 'jahr': {
      const y = parseInt(document.getElementById('korr')?.value, 10);
      if (y >= 1900 && y <= 2099) { senden({ a: 'jahr', jahr: y }); zeigeHinweis('Jahr geändert, Wertung neu berechnet.'); }
      return;
    }
    case 'beenden':
      if (!bestaetigen('beenden')) return;
      if (Z.spotify) pl.pausieren(modus()).catch(() => {});
      senden({ a: Z.phase === 'lobby' || Z.phase === 'ende' ? 'schliessen' : 'beenden' });
      return;
  }
});

export async function start(c) {
  code = c;
  document.body.classList.add('host');
  render();
  try {
    const info = await api('/api/raum/' + code);
    beitritt = info.beitritt;
    if (!info.host) {
      zu = 'Diesen Raum leitet jemand anderes. Zum Mitspielen geht\'s hier entlang:';
      render();
      app.insertAdjacentHTML('beforeend', `<a class="btn pri full" style="margin-top:10px" href="/r/${esc(code)}">Mitspielen</a>`);
      return;
    }
  } catch (e) {
    zu = e.status === 404 ? 'Diesen Raum gibt es nicht (mehr).' : e.message;
    render();
    return;
  }
  verbindung = verbinden('/ws/' + code, {
    onNachricht: (m) => {
      if (m.typ === 'zustand') nachStand(m);
      else if (m.typ === 'fehler') zeigeHinweis(m.text);
      else if (m.typ === 'geschlossen') { verbindung.schliessen(); location.assign('/'); }
    },
    onStatus: (s) => { verbunden = s; render(); },
    onAbgelehnt: async () => {
      try { const i = await api('/api/raum/' + code); return i.host; } catch (e) { if (e.status === 404) { zu = 'Diesen Raum gibt es nicht mehr.'; render(); return false; } return true; }
    }
  });
}
