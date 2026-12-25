// Startseite: Einrichtung (Spotify, Decks, Modus) und der Klassik-Modus, bei dem ein Handy herumgeht.
import * as G from './game.js';
import * as sp from './spotify.js';
import * as pl from './player.js';
import * as D from './decks.js';
import { KLASSIKER } from './songs.js';
import { esc, lesen, schreiben, farbe, vinyl, icoPlay, icoPause, icoVorn, cover, szene, zeichnen, korrekturForm, korrekturWerte, api, GRAFIK, installHinweis, designSetzen, designWahl, gemerktesDesign } from './ui.js';

const SPIEL_KEY = 'zeitstrahl-spiel';
const SETUP_KEY = 'zeitstrahl-setup';
const app = document.getElementById('app');

const E = Object.assign({
  namen: ['', ''], ziel: 10, sprachen: { en: true, de: true }, decks: [], modus: 'sdk', zufallsStart: true,
  art: 'handy', runden: 10, zeit: 30, zeitbonus: false, pziel: 10
}, lesen(SETUP_KEY) || {});
let S = lesen(SPIEL_KEY);
let ansicht = S ? 'spiel' : 'setup';

// Flüchtiger UI-Zustand, wird nicht gespeichert
const U = {
  fehler: '', info: '', ich: null, geraete: null, geraeteLaden: false, playlists: null, decks: [], liste: null,
  raeume: [], schritt: 'start', laeuft: false, spielFehler: '', nichtGefunden: false, picking: null,
  sicher: null, endeSicher: false, busy: false,
  deckAuf: null, hinzu: false, plSuche: '', playlistsLaden: false, laedt: null, songInfo: '', songFehler: '',
  suche: '', filter: 'alle', zeigen: 100
};

// Geführte Einrichtung beim ersten Start
const EINR_KEY = 'zeitstrahl-einrichtung';
const W = Object.assign({ fertig: false, ohneSpotify: false, schritt: 'hallo' }, lesen(EINR_KEY) || {});
const sichernEinr = () => schreiben(EINR_KEY, W);

const sichernSetup = () => schreiben(SETUP_KEY, E);
const sichernSpiel = () => schreiben(SPIEL_KEY, S);
const modus = () => (E.modus === 'sdk' && pl.sdkMoeglich() ? 'sdk' : 'connect');
const istHost = () => !!U.ich?.host;
const angemeldet = () => !!U.ich?.spotify?.verbunden;

const karteK = (k) => { const s = S.songs[k]; return `<div class="c"><div class="yr" style="background:${farbe(s.y)}">${s.y}</div><div><b>${esc(s.t)}</b><span>${esc(s.a)}</span></div></div>`; };
const chips = () => `<div class="chips">${S.players.map((p, i) => `<div class="chip ${i === S.cur ? 'on' : ''}">${esc(p.n)} · ${p.cards.length}/${S.ziel} <span class="tok">${'<i class="dot"></i>'.repeat(Math.min(p.tok, 5))}</span></div>`).join('')}</div>`;
const kopf = () => `<div class="top"><h2>Zeitstrahl</h2><button data-a="ende">${U.endeSicher ? 'Wirklich beenden?' : 'Spiel beenden'}</button></div>`;

// ---------- Einrichtung ----------
function vZugang() {
  const i = U.ich;
  if (!i) return '<div class="box"><p class="mute">Verbinde mit dem Server …</p></div>';
  if (i.passwortNoetig) {
    return `<div class="box"><b>Spielleitung</b><p class="mute small">Zum Eröffnen von Räumen und für Spotify braucht's das Passwort. Es steht beim Start des Servers in der Konsole.</p>
    <input id="pw" type="password" autocomplete="current-password" placeholder="Passwort">
    <button class="pri full" style="margin-top:8px" data-a="pwlogin">Anmelden</button></div>`;
  }
  return '';
}

function vSpotify() {
  const i = U.ich;
  if (!i || i.passwortNoetig) return '';
  if (!i.clientId) {
    const redirect = i.loginMoeglich ? i.redirect : (i.lokaleAdresse || 'http://127.0.0.1:8080') + '/callback';
    return `<div class="box"><b>Spotify einrichten</b>
    <p class="mute small">Einmalig, dauert 2 Minuten. Ohne Spotify geht's auch: Dann läuft die Musik woanders und hier wird nur gespielt.</p>
    <ol class="small schritte">
      <li><a href="https://developer.spotify.com/dashboard" target="_blank" rel="noopener">developer.spotify.com/dashboard</a> öffnen, mit deinem Spotify einloggen, <b>Create app</b>.</li>
      <li>Name: Zeitstrahl. Redirect URI: <code class="kopier">${esc(redirect)}</code></li>
      <li>Bei den APIs <b>Web API</b> und <b>Web Playback SDK</b> anhaken, speichern.</li>
      <li>Unter Settings die <b>Client ID</b> kopieren und hier einfügen:</li>
    </ol>
    <input id="cid" placeholder="Client ID (32 Zeichen)" autocomplete="off" spellcheck="false">
    <button class="pri full" style="margin-top:8px" data-a="cid">Speichern</button></div>`;
  }
  if (!angemeldet()) {
    if (!i.loginMoeglich) {
      return `<div class="box"><b>Spotify</b><p class="small">Spotify erlaubt den Login nur über HTTPS oder direkt am Server-Rechner.
      Öffne die Seite dort unter <code>${esc(i.lokaleAdresse)}</code> und melde dich an. Mitspieler brauchen kein Spotify.</p>
      <p class="mute small">Server steht woanders? Mit <code>ssh -L ${esc((i.lokaleAdresse.split(':')[2] || '8080'))}:127.0.0.1:${esc((i.lokaleAdresse.split(':')[2] || '8080'))} benutzer@server</code> klappt's auch vom Laptop.</p></div>`;
    }
    return `<div class="box"><b>Spotify</b><p class="mute small">Gespielt wird mit deinem Account: Deine Playlists werden zu Decks, die Musik läuft hier im Browser. Premium ist Pflicht. Mitspieler brauchen kein Spotify.</p>
    <button class="pri full" data-a="anmelden">Mit Spotify anmelden</button></div>`;
  }
  const k = i.spotify;
  const premium = k.produkt && k.produkt !== 'premium'
    ? '<p class="fehler">Dein Konto ist nicht Premium. Ohne Premium spielt Spotify hier nichts ab.</p>' : '';
  let wiedergabe;
  if (modus() === 'sdk') {
    wiedergabe = '<p class="mute small">Dieser Browser ist selbst der Lautsprecher. Laptop an die Box, fertig.</p>';
  } else {
    const g = U.geraete;
    const gemerkt = pl.gemerktesGeraet();
    wiedergabe = `<label for="geraet" style="margin-top:12px">Wo soll's laufen?</label>
    ${g == null ? `<p class="mute small">${U.geraeteLaden ? 'Suche Geräte …' : 'Noch keine Geräte geladen.'}</p>`
      : g.length ? `<select id="geraet"><option value="">Gerät wählen …</option>${g.map((d) => `<option value="${esc(d.id)}" ${d.id === gemerkt ? 'selected' : ''}>${esc(d.name)} (${esc(d.type)})</option>`).join('')}</select>`
      : '<p class="fehler small">Kein Gerät gefunden.</p>'}
    <p class="hinweis">Spotify-App einmal öffnen und kurz was abspielen, dann zurück hierher. Erst dann taucht das Gerät auf.</p>
    <button class="full" data-a="geraete" ${U.geraeteLaden ? 'disabled' : ''}>Geräte neu laden</button>`;
  }
  return `<div class="box"><div class="status"><b>Spotify: ${esc(k.name)}</b>${k.abmelden ? '<button data-a="abmelden" style="min-height:40px;font-size:14px">Abmelden</button>' : ''}</div>${premium}
  ${pl.sdkMoeglich() ? `<label class="schalter"><input type="checkbox" data-f="sdk" ${E.modus === 'sdk' ? 'checked' : ''}> Im Browser abspielen (Laptop an der Box)</label>` : pl.sdkHinweis()}
  ${wiedergabe}
  <label class="schalter"><input type="checkbox" data-f="zufall" ${E.zufallsStart ? 'checked' : ''}> Irgendwo zwischen Sekunde 30 und 60 starten</label>
  <p class="mute small">Damit das Intro nicht alles verrät.</p></div>`;
}

// Fortschritt der Jahresprüfung: bewegter Balken, Restzeit, bei Überlastung ein Countdown
function pruefAnzeige(fs) {
  if (!fs?.laeuft) return fs?.fehler ? `<p class="fehler small">${esc(fs.fehler)}</p>` : '';
  const g = Math.max(fs.gesamt, 1);
  const rest = Math.max(0, fs.gesamt - fs.fertig);
  const dauer = rest > 60 ? `noch etwa ${Math.ceil(rest * 1.3 / 60)} Min.` : rest ? 'gleich fertig' : '';
  const text = fs.warteSek ? `MusicBrainz ist gerade überlastet. Nächster Versuch in ${fs.warteSek} s, es geht von allein weiter.`
    : fs.gesamt ? `Song ${Math.min(fs.fertig + 1, fs.gesamt)} von ${fs.gesamt}${dauer ? ' · ' + dauer : ''}` : 'Startet …';
  return `<div class="pruefung ${fs.warteSek ? 'wartet' : ''}" role="status"><div class="balken laeuft"><i style="width:${Math.max(4, Math.round(fs.fertig / g * 100))}%"></i></div>
  <p class="small">${fs.warteSek ? '' : '<span class="dreher" aria-hidden="true"></span>'}${esc(text)}</p></div>`;
}

// Zahlen und Balken der Jahresprüfung ticken im Hintergrund. Sie werden nach dem Zeichnen eingesetzt,
// damit nicht alle zwei Sekunden die Seite unter dem Finger neu gebaut wird.
function pruefungFuellen() {
  for (const el of app.querySelectorAll('[data-pruefung]')) {
    const d = U.decks.find((x) => x.id === el.dataset.pruefung);
    const html = d ? pruefAnzeige(d.fortschritt) : '';
    if (el.stand !== html) { el.innerHTML = html; el.stand = html; }
  }
  for (const el of app.querySelectorAll('[data-deckinfo]')) {
    const d = U.decks.find((x) => x.id === el.dataset.deckinfo);
    const text = d ? deckInfo(d) : '';
    if (el.textContent !== text) el.textContent = text;
  }
}

const deckInfo = (d) => `${d.anzahl === d.gesamt ? d.anzahl : `${d.anzahl} von ${d.gesamt}`} Songs${d.offen ? ` · ${d.offen} Jahre ungeprüft` : ''}${d.unsicher ? ` · ${d.unsicher} unsicher` : ''}`;

function deckZeile(d) {
  const auf = U.deckAuf === d.id;
  const laedt = U.laedt === d.id;
  return `<div class="deckkarte"><label class="deck"><input type="checkbox" id="deck-${esc(d.id)}" data-f="deck" data-id="${esc(d.id)}" ${E.decks.includes(d.id) ? 'checked' : ''}>
  <div><b>${esc(d.name)}</b><span class="mute" data-deckinfo="${esc(d.id)}"></span></div></label>
  <button class="mehr" data-a="deckAuf" data-id="${esc(d.id)}" aria-expanded="${auf}" aria-label="${esc(d.name)} verwalten">${auf ? '×' : '⋯'}</button>
  <div class="pruefplatz" data-pruefung="${esc(d.id)}"></div>
  ${auf ? `<div class="aktionen">
    <button data-a="liste" data-id="${esc(d.id)}">${U.sicher === 'liste' + d.id ? 'Wirklich? Zeigt alle Titel!' : 'Songs ansehen und ändern (Spoiler!)'}</button>
    <button data-a="importId" data-id="${esc(d.id)}" ${U.laedt || !angemeldet() ? 'disabled' : ''}>${laedt ? '<span class="dreher" aria-hidden="true"></span>Lade …' : 'Neu von Spotify laden'}</button>
    <button data-a="pruefen" data-id="${esc(d.id)}">Jahre prüfen</button>
    <button data-a="loeschen" data-id="${esc(d.id)}">${U.sicher === 'weg' + d.id ? 'Wirklich löschen?' : 'Löschen'}</button>
  </div>` : ''}</div>`;
}

const SPRACHEN = { en: 'Klassiker International', de: 'Klassiker Deutsch' };

function klassikerZeile(l) {
  const host = istHost();
  const auf = U.deckAuf === 'kl-' + l;
  return `<div class="deckkarte"><label class="deck"><input type="checkbox" id="kl-${l}" data-f="sprache" data-l="${l}" ${E.sprachen[l] ? 'checked' : ''}>
  <div><b>${SPRACHEN[l]}</b><span class="mute">${KLASSIKER.filter((s) => s.l === l).length} eingebaute Songs</span></div></label>
  ${host ? `<button class="mehr" data-a="deckAuf" data-id="kl-${l}" aria-expanded="${auf}" aria-label="${SPRACHEN[l]} verwalten">${auf ? '×' : '⋯'}</button>` : ''}
  ${host && auf ? `<div class="aktionen"><button data-a="klassikerListe">${U.sicher === 'klassiker' ? 'Wirklich? Zeigt alle Titel!' : 'Songs ansehen und ändern (Spoiler!)'}</button></div>` : ''}</div>`;
}

const songMeldung = () => `${U.songInfo ? `<p class="small" role="status"><b>${esc(U.songInfo)}</b></p>` : ''}${U.songFehler ? `<p class="fehler small" role="alert">${esc(U.songFehler)}</p>` : ''}`;

function vHinzufuegen() {
  if (!angemeldet()) return '<p class="mute small">Für eigene Playlists erst bei Spotify anmelden.</p><button class="full" data-a="einrNeu">Spotify einrichten</button>';
  if (!U.hinzu) return '<button class="full" style="margin-top:10px" data-a="hinzu">+ Playlist hinzufügen</button>';
  const such = U.plSuche.trim().toLowerCase();
  const liste = (U.playlists || []).filter((p) => !such || p.name.toLowerCase().includes(such));
  const da = new Set(U.decks.map((d) => d.id));
  return `<div class="hinzu"><div class="status"><b>Playlist hinzufügen</b><button class="mehr" data-a="hinzu" aria-label="Schließen">×</button></div>
  <label for="pl">Link einfügen</label>
  <div class="eingabezeile"><input id="pl" placeholder="open.spotify.com/playlist/…" autocomplete="off" inputmode="url"><button class="pri" data-a="import" ${U.laedt ? 'disabled' : ''}>${U.laedt === 'link' ? 'Lade …' : 'Laden'}</button></div>
  ${songMeldung()}
  <label for="plsuche">Oder aus deinen Playlists</label>
  ${U.playlistsLaden ? '<p class="mute small"><span class="dreher" aria-hidden="true"></span> Hole deine Playlists …</p>'
    : U.playlists == null ? '<button class="full" data-a="meine">Meine Playlists laden</button>'
    : `<input id="plsuche" type="search" placeholder="Suchen" autocomplete="off">
  <div class="plwahl">${liste.map((p) => `<button data-a="importId" data-id="${esc(p.id)}" ${U.laedt || da.has(p.id) ? 'disabled' : ''}><b>${esc(p.name)}</b><span class="mute">${U.laedt === p.id ? '<span class="dreher" aria-hidden="true"></span>' : da.has(p.id) ? 'dabei ✓' : p.anzahl != null ? p.anzahl + ' Songs' : ''}</span></button>`).join('') || '<p class="mute small">Nichts gefunden.</p>'}</div>`}
  <p class="mute small">Spotify gibt nur eigene Playlists her und solche, an denen du mitarbeitest. Alles andere erst in eine eigene kopieren.</p></div>`;
}

// Steht auf der Startseite und bei der Spiel-Einrichtung
function vSongs() {
  const nichts = !E.decks.length && !Object.keys(SPRACHEN).some((l) => E.sprachen[l]);
  return `<div class="box songs"><b class="titel">Songs</b>
  <p class="mute small">Haken setzen, was mitspielt. Über ⋯ verwalten.</p>
  ${U.hinzu ? '' : songMeldung()}
  ${Object.keys(SPRACHEN).map(klassikerZeile).join('')}
  ${istHost() ? U.decks.map(deckZeile).join('') : ''}
  ${nichts ? '<p class="fehler small">Nichts ausgewählt, so gibt es keine Songs zum Spielen.</p>' : ''}
  ${istHost() ? vHinzufuegen() : ''}</div>`;
}

// Ablauf wie ein Assistent: Rolle → wie spielt ihr → welches Spiel → Songs und Einstellungen
const SPIELE = {
  klassik: ['Zeitstrahl klassisch', 'Einer nach dem anderen legt, die anderen widersprechen und klauen mit Token.', '2–10 Spieler'],
  alle: ['Alle raten', 'Alle tippen gleichzeitig das Jahr. Je näher, desto mehr Punkte.', 'bis 20 Spieler'],
  parallel: ['Zeitstrahl parallel', 'Alle legen denselben Song gleichzeitig in den eigenen Zeitstrahl.', 'bis 20 Spieler'],
  hoeher: ['Höher oder tiefer', 'Früher oder später als das Jahr auf dem Bildschirm? Ein Tipp, fertig.', 'schnell, bis 20 Spieler'],
  buzzer: ['Buzzer-Runde', 'Wer zuerst buzzert und Titel oder Interpret weiß, holt den Punkt.', 'Kneipenquiz, bis 20 Spieler']
};
const HAUPTSPIELE = ['klassik', 'alle', 'parallel'];
const ART_NAME = { handy: 'Ein Handy geht rum', ...Object.fromEntries(Object.entries(SPIELE).map(([k, v]) => [k, v[0]])) };

function gehe(schritt) {
  U.schritt = schritt; U.fehler = ''; U.info = '';
  history.pushState({ schritt }, '', schritt === 'start' ? '/' : '/?s=' + schritt);
  render();
}
window.addEventListener('popstate', (e) => {
  if (ansicht === 'spiel') return;
  if (ansicht === 'liste') listeZu();
  U.schritt = e.state?.schritt || new URLSearchParams(location.search).get('s') || 'start';
  render();
});

const meldungen = () => `${U.fehler ? `<p class="fehler">${esc(U.fehler)}</p>` : ''}${U.info ? `<p><b>${esc(U.info)}</b></p>` : ''}`;
const zurueck = (ziel) => `<button class="zurueckknopf" data-a="schritt" data-k="${ziel}" aria-label="Zurück">‹ Zurück</button>`;

const JAHRE = [1957, 1964, 1969, 1977, 1982, 1985, 1991, 1994, 1999, 2003, 2008, 2012, 2016, 2021, 2024];
const titelWelle = (t) => [...t].map((z, i) => `<span style="--i:${i}">${esc(z)}</span>`).join('');

function vHeld() {
  const schweber = [[1977, 6, 18], [1985, 78, 8], [1999, 86, 62], [2012, 2, 70], [1964, 40, 2]]
    .map(([y, x, top], i) => `<span class="schweber" style="left:min(${x}%, 100% - 76px);top:${top}%;--d:${i * 0.7}s;background:${farbe(y)}">${y}</span>`).join('');
  return `<section class="held" aria-label="Zeitstrahl">
    <div class="held-buehne" aria-hidden="true">${schweber}<div class="rec held-rec">${vinyl}</div>
      <div class="eq">${'<i></i>'.repeat(7)}</div></div>
    <h1 class="held-titel" aria-label="Zeitstrahl">${titelWelle('Zeitstrahl')}</h1>
    <p class="held-text">Song hören, Jahr schätzen, richtig einsortieren.</p>
  </section>`;
}

const ticker = () => `<div class="ticker" aria-hidden="true"><div>${[...JAHRE, ...JAHRE].map((y) => `<span style="background:${farbe(y)}">${y}</span>`).join('')}</div></div>`;

function vLaufend(l) {
  return `<div class="box laufend"><div class="puls" aria-hidden="true"></div><b>Gerade läuft ein Spiel</b>
  <p class="mute small">Raum <b class="codechip klein">${esc(l.code)}</b> · ${esc(ART_NAME[l.modus] || '')}${l.phase === 'lobby' ? ' · wartet auf Spieler' : ''}</p>
  <div class="karten zwei">
    <a class="wahl" href="/j?c=${esc(l.code)}">${GRAFIK.handy}<b>Mitspielen</b><span>Mit deinem Handy in Raum ${esc(l.code)} einsteigen.</span></a>
    ${l.eigener ? `<a class="wahl" href="/h/${esc(l.code)}">${GRAFIK.gross}<b>Zum Spielbrett</b><span>Zurück zum großen Bildschirm dieses Spiels.</span></a>` : ''}
  </div>
  <p class="mute small">Der Server spielt über ein Spotify-Konto, darum läuft immer nur ein Spiel. Ein neues geht, wenn dieses beendet ist.</p>
  ${l.beendbar ? `<button class="full" data-a="spielBeenden" data-id="${esc(l.code)}">${U.sicher === 'ende' + l.code ? 'Wirklich für alle beenden?' : 'Spiel beenden'}</button>`
    : '<p class="mute small">Beenden geht am Spielbrett oder am Server-Rechner. Ist das Spielbrett zu, geht es auch hier: Seite neu laden.</p>'}</div>`;
}

function vStart() {
  const i = U.ich;
  const l = i?.laufend;
  const einrOffen = i && !i.passwortNoetig && !W.fertig && !W.ohneSpotify && !angemeldet();
  return `<div class="start"><div class="start-links">${vHeld()}
  ${meldungen()}
  ${l ? vLaufend(l) : `${einrOffen ? `<button class="box einr-hinweis" data-a="schritt" data-k="einrichtung"><b>Erst einrichten?</b><span class="mute small">Spotify verbinden und festlegen, wo die Musik läuft. Ich führ dich durch.</span><i class="pfeil" aria-hidden="true">›</i></button>` : ''}
  <div class="karten zwei">
    <button class="wahl" data-a="schritt" data-k="wie">${GRAFIK.gross}<b>Spiel leiten</b><span>Laptop an die Box oder ein Handy für alle. Hier wählst du Spiel und Songs.</span></button>
    <a class="wahl" href="/j">${GRAFIK.handy}<b>Mitspielen</b><span>Code vom großen Bildschirm eingeben und los.</span></a>
  </div>`}</div>
  <div class="start-rechts">${istHost() ? vSongs() : ''}
  ${installHinweis()}
  <div class="box"><b>Design</b><div style="margin-top:8px">${designWahl(gemerktesDesign())}</div></div>
  ${vUpdate()}</div></div>
  <p class="fusszeile"><a href="/statistik">Statistik</a> · <button class="linkknopf" data-a="einrNeu">Einrichtung</button>${U.update?.erlaubt ? ` · <button class="linkknopf" data-a="updateSuchen">${U.updateSucht ? 'Suche …' : 'Nach Updates suchen'}</button>` : ''}${i?.version ? `<br><span class="mute small">Version ${esc(i.version)}</span>` : ''}</p>
  ${ticker()}`;
}

function vUpdate() {
  const u = U.update;
  if (U.updateLaeuft) return `<div class="box update"><b><span class="dreher" aria-hidden="true"></span> Update wird installiert</b>
    <p class="mute small">${esc(U.updateText || 'Lade die neue Version. Zeitstrahl startet danach neu und die Seite lädt von allein.')}</p></div>`;
  if (!u?.erlaubt) return '';
  if (!u.neu) return U.updateGeprueft ? `<p class="mute small zentriert">${u.fehler ? esc(u.fehler) : 'Du hast die neueste Version.'}</p>` : '';
  const notizen = (u.notizen || '').trim().split('\n').filter(Boolean).slice(0, 6);
  return `<div class="box update"><b>Neue Version ${esc(u.neu)}</b> <span class="mute small">du hast ${esc(u.aktuell)}</span>
    ${notizen.length ? `<ul class="small">${notizen.map((z) => `<li>${esc(z.replace(/^[-*]\s*/, ''))}</li>`).join('')}</ul>` : ''}
    ${u.moeglich ? `<button class="pri full" data-a="updaten">Jetzt aktualisieren</button><p class="mute small">Deine Decks, Einstellungen und Statistiken bleiben erhalten.</p>`
      : `<p class="mute small">${esc(u.fehler || 'Selbst aktualisieren geht hier nicht.')} Lade das neue Setup von GitHub und installier es einfach drüber.</p>`}</div>`;
}

async function updateLaden(neu) {
  if (neu) { U.updateSucht = true; render(); }
  try { U.update = await api('/api/update' + (neu ? '?neu=1' : '')); } catch { /* nur Komfort */ }
  if (neu) { U.updateSucht = false; U.updateGeprueft = true; }
  if (ansicht === 'setup' && U.schritt === 'start') render();
}

async function updaten() {
  const alt = U.ich?.version;
  U.updateLaeuft = true; U.updateText = ''; U.fehler = ''; render();
  try {
    await api('/api/update', { method: 'POST', headers: { 'X-Zeitstrahl': 'update' }, frist: 900 });
  } catch (e) {
    U.updateLaeuft = false; U.fehler = e.message; render(); return;
  }
  U.updateText = 'Installiert. Zeitstrahl startet neu …'; render();
  for (let n = 0; n < 60; n++) {
    await new Promise((r) => setTimeout(r, 1000));
    try { const v = await api('/api/version'); if (v.version !== alt) { location.reload(); return; } } catch { /* startet noch */ }
  }
  U.updateLaeuft = false;
  U.fehler = 'Zeitstrahl ist nach dem Update nicht wieder gestartet. Starte es über das Desktop-Symbol neu.';
  render();
}

// ---------- Geführte Einrichtung ----------
const EINR = [['hallo', 'Hallo'], ['app', 'Spotify-App'], ['login', 'Anmelden'], ['ton', 'Musik'], ['fertig', 'Fertig']];

function einrSchritt() {
  const i = U.ich;
  if (!i) return 'laden';
  if (W.schritt === 'hallo') return 'hallo';
  if (i.passwortNoetig) return 'zugang';
  if (!W.ohneSpotify) {
    if (!i.clientId) return 'app';
    if (!angemeldet()) return 'login';
    if (W.schritt !== 'fertig') return 'ton';
  }
  return 'fertig';
}

const kopierzeile = (text) => `<div class="kopierzeile"><code>${esc(text)}</code><button data-a="kopieren" data-text="${esc(text)}">Kopieren</button></div>`;

function vEinrichtung() {
  const i = U.ich;
  const k = einrSchritt();
  const nr = Math.max(0, EINR.findIndex(([id]) => id === (k === 'zugang' ? 'app' : k)));
  const leiste = `<ol class="einr-schritte" aria-label="Schritt ${nr + 1} von ${EINR.length}">${EINR.map(([, n], j) => `<li class="${j < nr ? 'ok' : j === nr ? 'jetzt' : ''}"><i>${j < nr ? '✓' : j + 1}</i><span>${n}</span></li>`).join('')}</ol>`;
  const ohne = '<button class="leise" data-a="ohneSpotify">Ohne Spotify spielen</button>';
  let inhalt;
  if (k === 'laden') inhalt = '<p class="mute">Verbinde mit dem Server …</p>';
  else if (k === 'hallo') {
    inhalt = `<div class="rec einr-rec">${vinyl}</div><h1>Willkommen!</h1>
    <p>In drei kurzen Schritten ist alles bereit: Spotify verbinden, festlegen wo die Musik läuft, fertig. Mitspieler brauchen später nur ihr Handy.</p>
    <label>Wie soll's aussehen?</label>${designWahl(gemerktesDesign())}
    <button class="pri full play" data-a="einrWeiter" data-k="app">Los geht's</button>`;
  } else if (k === 'zugang') {
    inhalt = `<h1>Kurz anmelden</h1>${vZugang()}`;
  } else if (k === 'app') {
    if (!i.loginMoeglich) {
      inhalt = `<h1>Am Server-Rechner weitermachen</h1>
      <p>Spotify erlaubt die Einrichtung nur direkt an dem Rechner, auf dem Zeitstrahl läuft. Öffne dort im Browser:</p>
      ${kopierzeile(i.lokaleAdresse || 'http://127.0.0.1:8080')}<p class="mute small">Danach kann jedes Gerät im WLAN das Spiel leiten oder mitspielen.</p>${ohne}`;
    } else {
      const redirect = i.redirect;
      inhalt = `<h1>Spotify-App anlegen</h1>
      <p class="mute">Einmalig, dauert zwei Minuten. Damit darf Zeitstrahl Musik über dein Konto abspielen.</p>
      <ol class="einr-liste">
        <li><a class="btn" href="https://developer.spotify.com/dashboard" target="_blank" rel="noopener">Spotify-Entwicklerseite öffnen ↗</a><span class="mute small">Mit deinem normalen Spotify-Konto einloggen, dann <b>Create app</b>.</span></li>
        <li><span>Als App-Name und Beschreibung passt alles, zum Beispiel:</span>${kopierzeile('Zeitstrahl')}</li>
        <li><span>Bei <b>Redirect URIs</b> diese Adresse einfügen und auf <b>Add</b> tippen:</span>${kopierzeile(redirect)}</li>
        <li><span><b>Web API</b> und <b>Web Playback SDK</b> anhaken, Bedingungen bestätigen, <b>Save</b>.</span></li>
        <li><span>Oben steht jetzt die <b>Client ID</b>. Kopieren und hier einfügen:</span>
          <input id="cid" placeholder="32 Zeichen, z. B. 1a2b3c…" autocomplete="off" spellcheck="false"></li>
      </ol>
      <button class="pri full" data-a="cid">Weiter</button>${ohne}`;
    }
  } else if (k === 'login') {
    inhalt = i.loginMoeglich ? `<h1>Mit Spotify anmelden</h1>
      <p>Spotify fragt gleich, ob Zeitstrahl dein Konto nutzen darf. Danach geht's hier automatisch weiter.</p>
      <p class="mute small">Premium ist Pflicht, sonst spielt Spotify nichts ab. Mitspieler brauchen kein Spotify.</p>
      <button class="pri full play" data-a="anmelden">Mit Spotify anmelden</button>
      ${i.clientIdAusConfig ? '' : '<button class="leise" data-a="cidNeu">Client ID ändern</button>'}${ohne}`
      : `<h1>Am Server-Rechner anmelden</h1><p>Spotify erlaubt den Login nur dort. Öffne:</p>${kopierzeile(i.lokaleAdresse)}<p class="mute small">Einmal reicht, das gilt dann für alle Geräte im WLAN. Danach diese Seite neu laden. Nur mitspielen? Dann einfach den QR-Code vom Spielbrett scannen.</p>${ohne}`;
  } else if (k === 'ton') {
    const kk = i.spotify;
    const sdk = modus() === 'sdk';
    const g = U.geraete;
    inhalt = `<h1>Wo läuft die Musik?</h1>
    <p class="mute">Angemeldet als <b>${esc(kk.name)}</b>.${kk.produkt && kk.produkt !== 'premium' ? ' <span class="fehler">Kein Premium: Spotify spielt so nichts ab.</span>' : ''}</p>
    <div class="karten zwei">
      ${pl.sdkMoeglich() ? `<button class="wahl ${sdk ? 'an' : ''}" data-a="einrTon" data-k="sdk" aria-pressed="${sdk}">${GRAFIK.gross}<b>Dieser Browser</b><span>Laptop oder PC hängt an der Box. Einfachste Variante.</span></button>` : ''}
      <button class="wahl ${!sdk ? 'an' : ''}" data-a="einrTon" data-k="connect" aria-pressed="${!sdk}">${GRAFIK.handy}<b>Anderes Gerät</b><span>Musikbox, Handy oder Fernseher mit Spotify. Das Spielbrett kann woanders sein.</span></button>
    </div>
    ${pl.sdkHinweis()}
    ${sdk ? '' : `<div class="box"><label for="geraet" style="margin-top:0">Gerät</label>
      ${g == null ? `<p class="mute small">${U.geraeteLaden ? 'Suche Geräte …' : 'Noch keine Geräte geladen.'}</p>`
        : g.length ? `<select id="geraet"><option value="">Gerät wählen …</option>${g.map((d) => `<option value="${esc(d.id)}" ${d.id === pl.gemerktesGeraet() ? 'selected' : ''}>${esc(d.name)} (${esc(d.type)})</option>`).join('')}</select>`
        : '<p class="fehler small">Kein Gerät gefunden.</p>'}
      <p class="hinweis">Nicht dabei? Auf dem Gerät die Spotify-App öffnen und kurz etwas abspielen, dann neu laden.</p>
      <button class="full" data-a="geraete" ${U.geraeteLaden ? 'disabled' : ''}>Geräte neu laden</button></div>`}
    <button class="pri full" data-a="einrWeiter" data-k="fertig">Weiter</button>`;
  } else {
    inhalt = `<div class="konfetti" aria-hidden="true">${JAHRE.slice(0, 9).map((y, j) => `<span style="--j:${j};background:${farbe(y)}">${y}</span>`).join('')}</div>
    <h1>Alles bereit!</h1>
    <p>${W.ohneSpotify ? 'Ohne Spotify: Die Musik spielst du selbst ab, zum Beispiel vom Handy. Zeitstrahl zeigt pro Runde, welcher Song dran ist, nur für dich.' : 'Spotify ist verbunden. Beim Spielen läuft die Musik ' + (modus() === 'sdk' ? 'hier im Browser.' : 'auf dem gewählten Gerät.')}</p>
    <p class="mute small">Ändern kannst du das jederzeit unten auf der Startseite unter „Einrichtung“.</p>
    <button class="pri full play" data-a="einrFertig" data-k="wie">Erstes Spiel starten</button>
    <button class="leise" data-a="einrFertig" data-k="start">Zur Startseite</button>`;
  }
  return `${k === 'hallo' ? '' : zurueck('start')}${leiste}${k === 'hallo' || k === 'laden' ? '' : meldungen()}<div class="einr">${inhalt}</div>`;
}

function vWie() {
  return `${zurueck('start')}<h1>Wie spielt ihr?</h1>
  <div class="karten">
    <button class="wahl" data-a="art" data-k="handy">${GRAFIK.handy}<b>Ein Handy</b><span>Das Handy geht um den Tisch.</span><i class="chip">1 Gerät</i></button>
    <button class="wahl" data-a="schritt" data-k="spiel">${GRAFIK.gross}<b>Großer Bildschirm + eigene Handys</b><span>Spielbrett und Musik auf dem Laptop oder Fernseher, alle spielen am eigenen Handy.</span><i class="chip">QR-Code scannen</i></button>
  </div>`;
}

const spielKarte = (k) => { const [name, text, wer] = SPIELE[k]; return `<button class="wahl quer" data-a="art" data-k="${k}">${GRAFIK[k]}<div><b>${name}</b><span>${text}</span><i class="chip">${wer}</i></div></button>`; };

function vSpiel() {
  return `${zurueck('wie')}<h1>Spiel wählen</h1>
  <div class="karten">${HAUPTSPIELE.map(spielKarte).join('')}</div>
  <details class="weitere" ${HAUPTSPIELE.includes(E.art) || E.art === 'handy' ? '' : 'open'}><summary>Weitere Spielarten</summary>
  <div class="karten">${Object.keys(SPIELE).filter((k) => !HAUPTSPIELE.includes(k)).map(spielKarte).join('')}</div></details>`;
}

const optionen = (werte, akt, text = (v) => v) => werte.map((v) => `<option value="${v}" ${v === akt ? 'selected' : ''}>${text(v)}</option>`).join('');

function vRaumEinstellungen() {
  const zeit = (v) => (v ? v + ' Sekunden' : 'ohne Limit');
  if (E.art === 'alle') {
    return `<div class="box"><label style="margin-top:0" for="runden">Runden</label><select id="runden">${optionen([10, 15, 20, 30], E.runden)}</select>
    <label for="zeit">Zeit pro Runde</label><select id="zeit">${optionen([0, 20, 30, 45, 60], E.zeit, zeit)}</select>
    <label class="schalter"><input type="checkbox" data-f="zeitbonus" ${E.zeitbonus ? 'checked' : ''}> Zeitbonus: bis zu 3 Punkte für schnelle Tipps</label>
    <p class="mute small">Punkte: exakt 10, ±1 7, ±2 5, ±3–5 3, ±6–10 1. Titel +3, Interpret +3.</p></div>`;
  }
  if (E.art === 'hoeher' || E.art === 'buzzer') {
    const zeiten = E.art === 'buzzer' ? [30, 45, 60, 90] : [0, 10, 15, 20, 30];
    return `<div class="box"><label style="margin-top:0" for="runden">Runden</label><select id="runden">${optionen([10, 15, 20, 30], E.runden)}</select>
    <label for="zeit">Zeit pro Runde</label><select id="zeit">${optionen(zeiten, zeiten.includes(E.zeit) ? E.zeit : zeiten[1], zeit)}</select>
    ${E.art === 'hoeher' ? `<label class="schalter"><input type="checkbox" data-f="zeitbonus" ${E.zeitbonus ? 'checked' : ''}> Schnell und richtig: +1 extra</label>
    <p class="mute small">Richtig: 1 Punkt. Gleiches Jahr zählt in beide Richtungen.</p>`
    : '<p class="mute small">Wer buzzert, hat 20 Sekunden für Titel oder Interpret: je richtig 1 Punkt. Falsch: für diese Runde raus.</p>'}</div>`;
  }
  if (E.art === 'klassik') {
    return `<div class="box"><label style="margin-top:0" for="pziel">Karten zum Sieg</label><select id="pziel">${optionen(G.ZIELE, E.pziel)}</select>
    <p class="mute small">Jeder startet mit 1 Karte und 2 Token. Die Reihenfolge wird beim Start gemischt.</p></div>`;
  }
  return `<div class="box"><label style="margin-top:0" for="pziel">Karten zum Sieg</label><select id="pziel">${optionen(G.ZIELE, E.pziel)}</select>
  <label for="zeit">Zeit pro Runde</label><select id="zeit">${optionen([0, 20, 30, 45, 60], E.zeit, zeit)}</select>
  <p class="mute small">Richtig einsortiert: Karte behalten. Wer zuerst genug hat, gewinnt.</p></div>`;
}

function vEinrichten() {
  const raum = E.art !== 'handy';
  return `${zurueck(raum ? 'spiel' : 'wie')}<h1>${esc(ART_NAME[E.art])}</h1>
  ${meldungen()}
  ${vZugang()}
  ${vSpotify()}
  ${vSongs()}
  ${raum ? vRaumEinstellungen() + `<button class="pri full play" data-a="raum" ${istHost() && !U.busy ? '' : 'disabled'}>Raum eröffnen</button>
    <p class="mute small" style="text-align:center">Dieser Bildschirm wird zum Spielbrett, alle anderen treten per QR-Code bei.</p>`
    : `<div class="box"><label style="margin-top:0">Wer spielt mit?</label>
  ${E.namen.map((n, i) => `<div class="pl"><input data-n="${i}" value="${esc(n)}" placeholder="Name ${i + 1}" autocomplete="off"><button data-a="rm" data-i="${i}" aria-label="Entfernen">×</button></div>`).join('')}
  <button data-a="add" class="full" style="margin-top:6px" ${E.namen.length >= 10 ? 'disabled' : ''}>+ Mitspieler</button>
  <label for="ziel">Karten zum Sieg</label><select id="ziel">${optionen(G.ZIELE, E.ziel)}</select></div>
  <button class="pri full play" data-a="start" ${U.busy ? 'disabled' : ''}>Los geht's</button>`}
  ${regeln()}`;
}

function vSetup() {
  return ({ start: vStart, wie: vWie, spiel: vSpiel, einrichten: vEinrichten, einrichtung: vEinrichtung })[U.schritt]?.() || vStart();
}

function regeln() {
  if (E.art === 'alle') {
    return `<div class="box small"><b>So läuft's:</b> Der Song läuft über diesen Bildschirm. Jeder tippt am eigenen Handy das Erscheinungsjahr, wer mag auch Titel und Interpret. Sind alle fertig oder ist die Zeit um, wird aufgelöst. Am Ende gibt's eine Statistik: wer am nächsten dran war, wer zu früh schätzt, welches Jahrzehnt wem liegt.</div>`;
  }
  if (E.art === 'hoeher') {
    return `<div class="box small"><b>So läuft's:</b> Der Song läuft, auf dem Bildschirm steht ein Jahr. Alle tippen am Handy: früher oder später? Ein Tipp pro Runde, wer richtig liegt, kriegt den Punkt. Gut für zwischendurch und große Runden.</div>`;
  }
  if (E.art === 'buzzer') {
    return `<div class="box small"><b>So läuft's:</b> Der Song läuft, alle haben einen Buzzer am Handy. Wer zuerst drückt, hat 20 Sekunden für Titel oder Interpret. Richtig: Punkt und nächste Runde. Falsch: raus für diese Runde, der Buzzer ist wieder frei. Die Spielleitung kann Antworten mit Tippfehlern gelten lassen.</div>`;
  }
  if (E.art === 'parallel') {
    return `<div class="box small"><b>So läuft's:</b> Jeder startet mit einer Karte im eigenen Zeitstrahl. Der Song läuft über diesen Bildschirm, alle tippen gleichzeitig am Handy die Lücke an. Richtig gelegt: Karte gehört dir. Wer zuerst die Zielzahl hat, gewinnt.</div>`;
  }
  const gegen = `<b>Gegeneinander:</b> Jeder startet mit 2 Token (max. 5). Titel und Interpret gewusst: +1 Token. Bevor aufgelöst wird, dürfen die anderen für 1 Token widersprechen und eine andere Lücke wählen. Liegt der Spieler daneben und der Widersprecher richtig, klaut der die Karte. 1 Token: Song tauschen. 3 Token: Karte kaufen.`;
  if (E.art === 'klassik') {
    return `<div class="box small"><b>So läuft's:</b> Reihum ist einer dran. Der Song läuft über diesen Bildschirm, wer dran ist, legt ihn am eigenen Handy in seinen Zeitstrahl. Die anderen sehen den Zeitstrahl auf ihrem Handy und können widersprechen.<br><br>${gegen}</div>`;
  }
  return `<div class="box small"><b>So läuft's:</b> Der Spieler, der dran ist, tippt auf „Abspielen“. Titel, Interpret und Jahr stehen nirgends. Dann tippt er die Stelle in seinem Zeitstrahl an. Gleiches Jahr zählt als richtig.<br><br>
  <b>Achtung Spoiler:</b> Läuft die Musik über die Spotify-App, zeigt die den Titel in der Benachrichtigung und auf dem Sperrbildschirm.<br><br>${gegen}</div>`;
}

// ---------- Songliste ----------
// Nur für die Spielleitung vor dem Spiel: Jahre korrigieren, Songs rauswerfen
const sk = (s) => s.uri || s.k;
const FILTER = { alle: ['Alle', () => true], unsicher: ['Jahr unsicher', (s) => s.status === 'unsicher' || s.status === 'unbekannt' || s.y == null], aus: ['Abgewählt', (s) => s.aus] };

async function listeAuf(id) {
  U.sicher = null; U.liste = null; U.bearbeiten = null; U.fehler = ''; U.info = '';
  U.suche = ''; U.filter = 'alle'; U.zeigen = 100;
  ansicht = 'liste';
  history.pushState({ schritt: U.schritt }, '', location.href);
  render();
  try {
    const d = await D.deckMitSongs(id);
    // Einmal sortieren, damit beim Ändern nichts unter dem Finger wegspringt
    const rang = { unsicher: 0, unbekannt: 1 };
    d.songs = (d.songs || []).sort((x, y) => (rang[x.status] ?? 2) - (rang[y.status] ?? 2) || (x.y || 0) - (y.y || 0));
    if (ansicht === 'liste') U.liste = d;
  } catch (err) {
    U.songFehler = err.message;
    if (ansicht === 'liste') history.back();
  }
  render();
}

function listeZu() {
  ansicht = 'setup'; U.liste = null; U.bearbeiten = null; U.fehler = '';
  decksLaden();
}

function songZeile(s, fest) {
  const k = esc(sk(s));
  const auf = U.bearbeiten === sk(s);
  return `<div class="zeile ${fest ? '' : 'mitwahl'} ${s.status === 'unsicher' ? 'unsicher' : ''} ${s.aus ? 'aus' : ''}">
    ${fest ? '' : `<input type="checkbox" class="wahlbox" id="aus-${k}" data-f="aus" data-uri="${k}" ${s.aus ? '' : 'checked'} aria-label="Song mitspielen lassen">`}
    <input type="number" inputmode="numeric" min="1900" max="2099" value="${s.y ?? ''}" id="jahr-${k}" data-f="jahr" data-uri="${k}" aria-label="Jahr">
    <div><b>${esc(s.t)}</b><span>${esc(s.a)}</span>${fest ? '' : `<br><span>Spotify ${s.sy ?? '?'} · ${s.pq === 'itunes' ? 'iTunes' : 'MusicBrainz'} ${s.mby ?? (s.status ? '–' : 'ungeprüft')}</span>`}${s.status === 'unsicher' ? '<span class="marke">unsicher</span>' : s.status === 'manuell' ? '<span class="marke grau">von Hand</span>' : s.status === 'unbekannt' ? '<span class="marke grau">nicht gefunden</span>' : ''}</div>
    <div class="knoepfe"><button data-a="textAuf" data-uri="${k}" aria-label="Titel und Interpret ändern" aria-expanded="${auf}">✎</button>
    ${fest ? '' : `<button data-a="songWeg" data-uri="${k}" aria-label="Song entfernen">×</button>`}</div>
    ${auf ? `<div class="texte"><label for="bt">Titel</label><input id="bt" maxlength="200" autocomplete="off" value="${esc(s.t)}">
      <label for="ba">Interpret</label><input id="ba" maxlength="200" autocomplete="off" value="${esc(s.a)}">
      <p class="mute">Leer lassen holt das Original zurück.</p><button class="pri" data-a="textSpeichern" data-uri="${k}">Speichern</button></div>` : ''}</div>`;
}

function vListe() {
  const d = U.liste;
  if (!d) return '<div class="top"><h2>Songs</h2><button data-a="listeZu">Fertig</button></div><p class="mute"><span class="dreher" aria-hidden="true"></span> Lade …</p>';
  const an = d.songs.filter((s) => !s.aus).length;
  const fest = d.id === 'klassiker';
  const such = U.suche.trim().toLowerCase();
  const songs = d.songs.filter((s) => FILTER[U.filter][1](s) && (!such || `${s.t} ${s.a} ${s.y}`.toLowerCase().includes(such)));
  return `<div class="top"><h2>${esc(d.name)}</h2><button data-a="listeZu">Fertig</button></div>
  <div class="listenkopf"><input id="suche" type="search" placeholder="Titel, Interpret oder Jahr suchen" autocomplete="off" aria-label="Suchen">
  ${fest ? '' : `<div class="chipwahl">${Object.entries(FILTER).map(([k, [n, f]]) => `<button data-a="filter" data-k="${k}" class="${U.filter === k ? 'pri' : ''}" aria-pressed="${U.filter === k}">${n} (${d.songs.filter(f).length})</button>`).join('')}</div>`}</div>
  ${meldungen()}
  ${fest ? '<p class="mute small">Jahr antippen und ändern, mit ✎ Titel und Interpret. Gilt für alle künftigen Spiele.</p>' : `<div class="status" style="margin:8px 0"><b>${an} von ${d.songs.length} spielen mit</b>
  <div class="row" style="flex:0 1 auto"><button data-a="alleAn">Alle an</button><button data-a="alleAus">Alle aus</button></div></div>
  <p class="mute small">Haken weg: spielt hier nicht mit. Jahr antippen und ändern, mit ✎ Titel und Interpret. × wirft den Song überall raus. Bleibt auch beim nächsten Laden gespeichert.</p>`}
  <div class="liste">${songs.slice(0, U.zeigen).map((s) => songZeile(s, fest)).join('') || '<p class="mute">Keine Songs gefunden.</p>'}</div>
  ${songs.length > U.zeigen ? `<button class="full" style="margin-top:12px" data-a="mehrZeigen">Mehr zeigen (noch ${songs.length - U.zeigen})</button>` : ''}`;
}

// ---------- Spiel (Klassik) ----------
function vVerdeckt() {
  const p = G.aktiv(S), tl = G.sortiert(S, p);
  const spotify = angemeldet();
  return `${kopf()}${chips()}
  <p style="font-size:20px;margin-top:8px"><b>${esc(p.n)}</b> ist dran</p>
  <div class="stage"><div class="rec">${vinyl}</div></div>
  ${spotify ? `<button class="pri full play" data-a="play" ${U.laeuft ? 'disabled' : ''}>${icoPlay} ${U.laeuft ? 'Starte …' : 'Abspielen'}</button>
  <div class="ctrl"><button data-a="pause">${icoPause} Pause</button><button data-a="vorn">${icoVorn} Nochmal von vorn</button></div>
  ${U.spielFehler ? `<p class="fehler" style="text-align:center">${esc(U.spielFehler)}</p>` : ''}
  ${U.nichtGefunden ? '<button class="full" data-a="ueberspringen">Song überspringen (kostenlos)</button>' : ''}`
    : '<p class="hinweis">Spotify ist nicht verbunden. Der Nachbar startet den Song woanders und dreht den Bildschirm weg.</p>'}
  <h2 style="margin-top:18px">Wo gehört er hin?</h2>
  <div class="tl">${tl.map((k, i) => `<button class="slot" data-a="legen" data-i="${i}">${esc(G.lueckenText(S, p, i))}</button>${karteK(k)}`).join('')}
  <button class="slot" data-a="legen" data-i="${tl.length}">${esc(G.lueckenText(S, p, tl.length))}</button></div>
  <div class="row" style="margin-top:14px"><button data-a="tauschen" ${p.tok < 1 ? 'disabled' : ''}>Song tauschen (1 Token)</button><button data-a="kaufen" ${p.tok < 3 ? 'disabled' : ''}>Karte kaufen (3 Token)</button></div>
  ${S.bought != null ? `<p class="mute small" style="text-align:center">Gekauft und einsortiert: ${esc(S.songs[S.bought].t)} (${S.songs[S.bought].y})</p>` : ''}
  <p class="mute small" style="text-align:center">${esc(p.n)} hat ${p.tok} Token</p>`;
}

function vWiderspruch() {
  const p = G.aktiv(S), tl = G.sortiert(S, p);
  const andere = S.players.map((q, i) => ({ q, i })).filter((o) => o.i !== S.cur);
  const wer = (i) => (i === S.slot ? p.n : S.players[S.ch.find((c) => c.slot === i)?.p]?.n ?? null);
  const luecke = (i) => {
    const w = wer(i);
    if (w) return `<div class="slot taken${i === S.slot ? ' mine' : ''}">${esc(G.lueckenText(S, p, i))}: <b>${esc(w)}</b></div>`;
    return U.picking != null ? `<button class="slot" data-a="ch" data-i="${i}">${esc(S.players[U.picking].n)} setzt hier</button>` : '<div class="slot ghost"></div>';
  };
  return `${kopf()}${chips()}
  <h2 style="margin-top:8px">Widerspruch?</h2>
  <p>${esc(p.n)} legt den Song <b>${esc(G.lueckenText(S, p, S.slot).toLowerCase())}</b>. Wer glaubt, das ist falsch, zahlt 1 Token und setzt woanders. Liegt ${esc(p.n)} daneben und du richtig, klaust du die Karte.</p>
  <div class="row">${andere.map((o) => `<button data-a="pick" data-i="${o.i}" class="${U.picking === o.i ? 'pri' : ''}" ${o.q.tok < 1 || S.ch.some((c) => c.p === o.i) ? 'disabled' : ''}>${esc(o.q.n)} (${o.q.tok})</button>`).join('')}</div>
  <div class="tl">${tl.map((k, i) => luecke(i) + karteK(k)).join('')}${luecke(tl.length)}</div>
  <button class="pri full" style="margin-top:14px" data-a="aufloesen">Auflösen</button>`;
}

function vAufgeloest() {
  const p = G.aktiv(S), s = S.songs[S.song];
  return `${kopf()}${chips()}
  <div class="verdict ${S.got != null ? 'ok' : 'bad'}">${S.ok ? 'Richtig, Karte gehört ' + esc(p.n) + '!' : S.got != null ? esc(S.players[S.got].n) + ' klaut die Karte!' : 'Daneben, Karte ist weg!'}</div>
  <div class="big">${cover(angemeldet() && s.uri ? '/api/cover/' + s.uri.split(':')[2] : '')}<div class="yr" style="background:${farbe(s.y)}">${s.y}</div><h2>${esc(s.t)}</h2><p>${esc(s.a)}</p></div>
  ${S.ch.length ? `<p class="mute small" style="text-align:center">Widerspruch: ${S.ch.map((c) => esc(S.players[c.p].n) + (c.p === S.got ? ' (richtig)' : ' (Token weg)')).join(', ')}</p>` : ''}
  <button class="full ${S.knew ? 'pri' : ''}" data-a="gewusst">${S.knew ? 'Titel & Interpret gewusst: +1 Token' : 'Titel & Interpret gewusst?'}</button>
  <button class="pri full" style="margin-top:10px" data-a="weiter">${G.gewinner(S) >= 0 ? 'Zum Sieg' : 'Weiter: ' + esc(S.players[(S.cur + 1) % S.players.length].n)}</button>
  <h2 style="margin-top:20px;font-size:20px">Zeitstrahl von ${esc(p.n)}</h2><div class="tl">${G.sortiert(S, p).map(karteK).join('')}</div>
  ${korrekturForm(s)}`;
}

function vSieg() {
  const p = S.players[S.win] || G.aktiv(S);
  return `<h1 class="sieger">${esc(p.n)} gewinnt!</h1><p class="mute">${p.cards.length} Karten richtig einsortiert.</p>
  <div class="stage"><div class="rec">${vinyl}</div></div>
  ${S.players.slice().sort((a, b) => b.cards.length - a.cards.length).map((q) => `<div class="box"><b>${esc(q.n)}</b> · ${q.cards.length} Karten<div class="tl">${G.sortiert(S, q).map(karteK).join('')}</div></div>`).join('')}
  <button class="pri full" data-a="revanche">Revanche, gleiche Leute</button><button class="full" style="margin-top:10px" data-a="neu">Neues Spiel einrichten</button>`;
}

let letzterSchluessel = '';
let letztesHtml = '';
function render() {
  // Der Seitentitel bleibt immer gleich, damit nichts im Tab-Switcher verrät, was läuft
  document.title = 'Zeitstrahl';
  let html;
  if (ansicht === 'liste') html = vListe();
  else if (ansicht === 'spiel' && S) html = ({ verdeckt: vVerdeckt, widerspruch: vWiderspruch, aufgeloest: vAufgeloest, sieg: vSieg })[S.phase]();
  else { ansicht = 'setup'; html = vSetup(); }
  // Fokus und Eingaben überleben das Neuzeichnen (Fortschrittsanzeige tickt im Hintergrund)
  // Unverändert (z. B. Fortschritt im Hintergrund): nicht neu aufbauen, sonst starten die Animationen neu
  if (html === letztesHtml) { pruefungFuellen(); return; }
  letztesHtml = html;
  const fokus = document.activeElement?.id;
  const werte = {};
  for (const id of ['pl', 'plsuche', 'suche', 'cid', 'pw']) { const el = document.getElementById(id); if (el) werte[id] = el.value; }
  const aktiv = document.activeElement;
  if (fokus && aktiv.matches('#app input:not([type=checkbox])')) werte[fokus] = aktiv.value;
  let marke = null;
  try { marke = aktiv.selectionStart; } catch { /* Zahlenfelder kennen keine */ }
  const schluessel = ansicht + U.schritt + (S ? S.phase + S.song : '');
  if (ansicht === 'spiel' && S) szene(app, [S.phase, S.song, S.cur].join('|'));
  else szene(app, ansicht);
  zeichnen(app, html, schluessel !== letzterSchluessel);
  pruefungFuellen();
  for (const [id, v] of Object.entries(werte)) { const el = document.getElementById(id); if (el) el.value = v; }
  const ziel = fokus && document.getElementById(fokus);
  if (ziel && ziel !== document.activeElement) {
    ziel.focus({ preventScroll: true });
    if (marke != null) try { ziel.setSelectionRange(marke, marke); } catch { /* s. o. */ }
  }
  if (schluessel !== letzterSchluessel) window.scrollTo(0, 0);
  letzterSchluessel = schluessel;
}

// ---------- Aktionen ----------
let ersterBesuchGeprueft = false;
async function ichLaden() {
  try { U.ich = await api('/api/ich'); } catch (e) { U.fehler = e.message; }
  if (U.update === undefined && ansicht === 'setup') { U.update = null; updateLaden(false); }
  // Frisch installiert und direkt am Server-Rechner: gleich in den Assistenten
  if (!ersterBesuchGeprueft && U.ich) {
    ersterBesuchGeprueft = true;
    const i = U.ich;
    if (ansicht === 'setup' && U.schritt === 'start' && !W.fertig && !W.ohneSpotify && !i.laufend && i.loginMoeglich && !i.clientId) {
      U.schritt = 'einrichtung';
      history.replaceState({ schritt: 'einrichtung' }, '', '/?s=einrichtung');
    }
  }
  if (U.schritt === 'einrichtung' && einrSchritt() === 'ton' && modus() === 'connect' && U.geraete == null && !U.geraeteLaden) geraeteLaden();
  render();
  if (istHost()) await Promise.all([decksLaden(), raeumeLaden()]);
  if (angemeldet() && modus() === 'connect') geraeteLaden();
}

let deckTimer = null;
async function decksLaden() {
  if (!istHost()) return;
  try { U.decks = await D.ladeDecks(); } catch { /* Anzeige ist nur Komfort */ }
  const ids = new Set(U.decks.map((d) => d.id));
  if (E.decks.some((id) => !ids.has(id))) { E.decks = E.decks.filter((id) => ids.has(id)); sichernSetup(); }
  if (ansicht === 'setup') render();
  clearTimeout(deckTimer);
  // Solange MusicBrainz prüft, Fortschritt nachladen
  if (U.decks.some((d) => d.fortschritt?.laeuft)) deckTimer = setTimeout(decksLaden, 2000);
}

async function raeumeLaden() {
  try { U.raeume = await api('/api/raeume'); } catch { U.raeume = []; }
  if (ansicht === 'setup') render();
}

async function geraeteLaden() {
  U.geraeteLaden = true; render();
  try {
    U.geraete = await pl.geraete();
    const gemerkt = pl.gemerktesGeraet();
    if (!U.geraete.some((g) => g.id === gemerkt)) {
      // Gemerktes Gerät ist weg: das Handy selbst bevorzugen, sonst das aktive
      const neu = U.geraete.find((g) => g.type === 'Smartphone') || U.geraete.find((g) => g.is_active) || U.geraete[0];
      pl.geraetMerken(neu?.id || null);
    }
  } catch (e) { U.geraete = []; U.fehler = pl.fehlerText(e); }
  U.geraeteLaden = false; render();
}

async function starten(namen) {
  U.busy = true; render();
  try {
    const songs = await D.spielSongs(E.sprachen, E.decks);
    S = G.neuesSpiel({ namen, ziel: E.ziel, songs });
    U.fehler = ''; U.info = '';
    neuerZug();
    ansicht = 'spiel';
  } catch (e) {
    U.fehler = e.message === 'Zu wenige Songs' ? 'Zu wenige Songs ausgewählt.' : e.message === '1 bis 10 Spieler' ? 'Mindestens 1 Name eintragen.' : e.message;
  }
  U.busy = false; render();
}

async function raumEroeffnen() {
  U.busy = true; U.fehler = ''; render();
  try {
    const zeitOk = E.art === 'buzzer' ? [30, 45, 60, 90].includes(E.zeit) : true;
    const einst = { modus: E.art, runden: E.runden, zeit: zeitOk ? E.zeit : 45, zeitbonus: E.zeitbonus, zufallsStart: E.zufallsStart, ziel: E.pziel, design: gemerktesDesign() };
    const { code } = await api('/api/raum', { method: 'POST', body: { sprachen: E.sprachen, decks: E.decks, einst } });
    location.assign('/h/' + code);
    return;
  } catch (e) { U.fehler = e.message; if (e.status === 409) ichLaden(); }
  U.busy = false; render();
}

// Neuer Song liegt bereit: Startposition würfeln, alte Fehler weg, laufenden Song anhalten
function neuerZug() {
  S.startMs = E.zufallsStart ? (30 + Math.floor(Math.random() * 31)) * 1000 : 0;
  U.spielFehler = ''; U.nichtGefunden = false; U.picking = null;
  sichernSpiel();
  if (angemeldet()) pl.pausieren(modus()).catch(() => {});
}

async function abspielen() {
  if (U.laeuft) return;
  U.laeuft = true; U.spielFehler = ''; U.nichtGefunden = false; render();
  try {
    const song = S.songs[S.song];
    if (!song.uri) {
      try { song.uri = await D.uriFuer(song); } catch (e) { throw e.status === 404 ? { reason: 'NOT_FOUND' } : e; }
      sichernSpiel();
    }
    await pl.abspielen(modus(), song.uri, S.startMs);
  } catch (e) {
    U.spielFehler = pl.fehlerText(e);
    U.nichtGefunden = e?.reason === 'NOT_FOUND';
  }
  U.laeuft = false; render();
}

async function importieren(eingabe, wer) {
  if (U.laedt || !eingabe?.trim()) return;
  U.laedt = wer; U.songFehler = ''; U.songInfo = ''; render();
  try {
    const d = await D.playlistImportieren(eingabe);
    if (!E.decks.includes(d.id)) E.decks.push(d.id);
    sichernSetup();
    U.songInfo = `„${d.name}“ geladen: ${d.anzahl} Songs${d.uebersprungen ? `, ${d.uebersprungen} übersprungen (lokale Dateien, Podcasts)` : ''}. Ihr könnt schon losspielen, die Jahre werden nebenbei geprüft.`;
    const feld = document.getElementById('pl');
    if (wer === 'link' && feld) feld.value = '';
  } catch (e) { U.songFehler = e.message; }
  U.laedt = null;
  await decksLaden();
  render();
}

async function playlistsHolen() {
  if (U.playlistsLaden) return;
  U.playlistsLaden = true; U.songFehler = ''; render();
  try { U.playlists = await D.meinePlaylists(); } catch (e) { U.songFehler = e.message; }
  U.playlistsLaden = false; render();
}

async function auswahl(uri, an) {
  if (!U.liste) return;
  try {
    await api('/api/decks/' + encodeURIComponent(U.liste.id) + '/auswahl', { method: 'POST', body: { schluessel: uri || '', an } });
    for (const s of U.liste?.songs || []) if (!uri || s.uri === uri) s.aus = !an;
    U.fehler = '';
  } catch (e) {
    U.fehler = e.message;
    letztesHtml = '';
  }
  render();
}

async function songAendern(uri, aenderung) {
  try {
    await D.korrigieren(uri, aenderung);
    if (U.liste) {
      if (aenderung.weg) U.liste.songs = U.liste.songs.filter((s) => s.uri !== uri);
      else for (const s of U.liste.songs) if (sk(s) === uri) Object.assign(s, { y: aenderung.jahr, status: 'manuell' });
    }
  } catch (e) { U.fehler = e.message; }
  render();
}

app.addEventListener('input', (e) => {
  const t = e.target;
  if (t.dataset.n !== undefined) { E.namen[+t.dataset.n] = t.value; sichernSetup(); }
  else if (t.id === 'plsuche') { U.plSuche = t.value; render(); }
  else if (t.id === 'suche') { U.suche = t.value; U.zeigen = 100; render(); }
});

app.addEventListener('change', (e) => {
  const t = e.target;
  if (t.id === 'ziel') { E.ziel = +t.value; sichernSetup(); render(); }
  else if (t.id === 'pziel') { E.pziel = +t.value; sichernSetup(); }
  else if (t.id === 'runden') { E.runden = +t.value; sichernSetup(); }
  else if (t.id === 'zeit') { E.zeit = +t.value; sichernSetup(); }
  else if (t.id === 'geraet') { pl.geraetMerken(t.value || null); }
  else if (t.dataset.f === 'sdk') { E.modus = t.checked ? 'sdk' : 'connect'; sichernSetup(); if (modus() === 'connect' && U.geraete == null) geraeteLaden(); render(); }
  else if (t.dataset.f === 'zufall') { E.zufallsStart = t.checked; sichernSetup(); }
  else if (t.dataset.f === 'zeitbonus') { E.zeitbonus = t.checked; sichernSetup(); }
  else if (t.dataset.f === 'deck') {
    const id = t.dataset.id;
    E.decks = t.checked ? [...new Set([...E.decks, id])] : E.decks.filter((x) => x !== id);
    sichernSetup(); render();
  } else if (t.dataset.f === 'sprache') { E.sprachen[t.dataset.l] = t.checked; sichernSetup(); render(); } else if (t.dataset.f === 'aus') {
    auswahl(t.dataset.uri, t.checked);
  } else if (t.dataset.f === 'jahr') {
    const y = parseInt(t.value, 10);
    if (y >= 1900 && y < 2100) songAendern(t.dataset.uri, { jahr: y });
  }
});

app.addEventListener('keydown', (e) => {
  if (e.key !== 'Enter') return;
  if (e.target.id === 'pl') importieren(e.target.value, 'link');
  else if (e.target.id === 'pw') app.querySelector('[data-a="pwlogin"]')?.click();
  else if (e.target.id === 'cid') app.querySelector('[data-a="cid"]')?.click();
});

app.addEventListener('click', async (e) => {
  const b = e.target.closest('[data-a]');
  if (!b || b.disabled) return;
  const a = b.dataset.a, i = +b.dataset.i, id = b.dataset.id;
  if (a !== 'ende') U.endeSicher = false;
  if (a !== 'liste' && a !== 'loeschen' && a !== 'klassikerListe' && a !== 'spielBeenden') U.sicher = null;

  switch (a) {
    // Einrichtung
    case 'anmelden': sp.anmelden(); return;
    case 'abmelden': await sp.abmelden(); U.geraete = null; U.decks = []; U.playlists = null; U.hinzu = false; ichLaden(); return;
    case 'pwlogin':
      try { await api('/api/login', { method: 'POST', body: { passwort: app.querySelector('#pw')?.value || '' } }); U.fehler = ''; ichLaden(); }
      catch (err) { U.fehler = err.message; render(); }
      return;
    case 'cid':
      try { await api('/api/einrichtung', { method: 'POST', body: { clientId: app.querySelector('#cid')?.value || '' } }); U.fehler = ''; U.info = U.schritt === 'einrichtung' ? '' : 'Gespeichert. Jetzt mit Spotify anmelden.'; ichLaden(); }
      catch (err) { U.fehler = err.message; render(); }
      return;
    case 'art': E.art = b.dataset.k; sichernSetup(); gehe('einrichten'); return;
    case 'kopieren':
      try { await navigator.clipboard.writeText(b.dataset.text); b.textContent = 'Kopiert ✓'; }
      catch { b.textContent = 'Markieren und kopieren'; }
      setTimeout(() => { b.textContent = 'Kopieren'; }, 1800);
      return;
    case 'einrWeiter':
      W.schritt = b.dataset.k; W.ohneSpotify = false; sichernEinr();
      if (W.schritt === 'ton' && modus() === 'connect' && U.geraete == null) geraeteLaden();
      U.fehler = ''; U.info = ''; render(); return;
    case 'einrTon':
      E.modus = b.dataset.k; sichernSetup();
      if (modus() === 'connect' && U.geraete == null) geraeteLaden();
      render(); return;
    case 'ohneSpotify': W.ohneSpotify = true; W.schritt = 'fertig'; sichernEinr(); U.fehler = ''; render(); return;
    case 'updaten': updaten(); return;
    case 'updateSuchen': updateLaden(true); return;
    case 'einrNeu': W.schritt = 'hallo'; W.ohneSpotify = false; sichernEinr(); gehe('einrichtung'); return;
    case 'einrFertig': W.fertig = true; W.schritt = 'fertig'; sichernEinr(); gehe(b.dataset.k); return;
    case 'cidNeu':
      try { await api('/api/einrichtung', { method: 'POST', body: { clientId: '' } }); } catch { /* Feld kommt trotzdem */ }
      ichLaden(); return;
    case 'design': designSetzen(b.dataset.skinWahl, true); render(); return;
    case 'schritt': if (b.classList.contains('zurueckknopf') && history.state?.schritt) history.back(); else gehe(b.dataset.k); return;
    case 'raum': raumEroeffnen(); return;
    case 'geraete': U.fehler = ''; geraeteLaden(); return;
    case 'add': if (E.namen.length < 10) E.namen.push(''); sichernSetup(); render(); app.querySelectorAll('[data-n]')[E.namen.length - 1]?.focus(); return;
    case 'rm': if (E.namen.length > 1) E.namen.splice(i, 1); else E.namen[0] = ''; sichernSetup(); break;
    case 'start': starten(E.namen); return;
    // Songs und Playlists
    case 'deckAuf': U.deckAuf = U.deckAuf === id ? null : id; break;
    case 'hinzu':
      U.hinzu = !U.hinzu; U.plSuche = ''; U.songInfo = ''; U.songFehler = ''; render();
      if (U.hinzu && U.playlists == null) playlistsHolen();
      return;
    case 'import': importieren(app.querySelector('#pl')?.value, 'link'); return;
    case 'importId': importieren(id, id); return;
    case 'meine': playlistsHolen(); return;
    case 'pruefen': {
      // Sofort zeigen, dass es losgeht, die Antwort vom Server kommt gleich hinterher
      const dk = U.decks.find((x) => x.id === id);
      if (!dk?.offen) { U.songInfo = 'Alle Jahre sind schon geprüft.'; break; }
      U.songInfo = ''; U.songFehler = '';
      dk.fortschritt = { laeuft: true, fertig: dk.gesamt - dk.offen, gesamt: dk.gesamt }; render();
      try { await D.deckPruefen(id); } catch (err) { U.songFehler = err.message; }
      decksLaden(); return;
    }
    case 'spielBeenden':
      if (U.sicher !== 'ende' + id) { U.sicher = 'ende' + id; break; }
      U.sicher = null; U.fehler = ''; U.info = '';
      try {
        await api('/api/raum/' + encodeURIComponent(id) + '/beenden', { method: 'POST', headers: { 'X-Zeitstrahl': 'beenden' } });
        U.info = 'Spiel beendet. Du kannst ein neues starten.';
      } catch (err) { if (err.status !== 404) U.fehler = err.message; }
      ichLaden(); return;
    case 'liste':
      if (U.sicher !== 'liste' + id) { U.sicher = 'liste' + id; break; }
      listeAuf(id); return;
    case 'loeschen':
      if (U.sicher !== 'weg' + id) { U.sicher = 'weg' + id; break; }
      U.sicher = null;
      try {
        await D.deckLoeschen(id);
        U.deckAuf = null; U.songInfo = ''; U.songFehler = '';
        U.decks = U.decks.filter((x) => x.id !== id);
        E.decks = E.decks.filter((x) => x !== id); sichernSetup();
      } catch (err) { U.songFehler = err.message; }
      decksLaden(); break;
    case 'klassikerListe':
      if (U.sicher !== 'klassiker') { U.sicher = 'klassiker'; break; }
      listeAuf('klassiker'); return;
    case 'listeZu': history.back(); return;
    case 'filter': U.filter = b.dataset.k; U.zeigen = 100; break;
    case 'mehrZeigen': U.zeigen += 200; break;
    case 'textAuf': U.bearbeiten = U.bearbeiten === b.dataset.uri ? null : b.dataset.uri; break;
    case 'textSpeichern':
      try {
        await D.korrigieren(b.dataset.uri, { titel: document.getElementById('bt').value, interpret: document.getElementById('ba').value });
        const frisch = await D.deckMitSongs(U.liste.id);
        const s = U.liste.songs.find((x) => sk(x) === b.dataset.uri);
        const n = frisch.songs.find((x) => sk(x) === b.dataset.uri);
        if (s && n) Object.assign(s, { t: n.t, a: n.a });
        U.bearbeiten = null; U.fehler = '';
      } catch (err) { U.fehler = err.message; }
      break;
    case 'korrektur': {
      const k = korrekturWerte();
      const s = S.songs[S.song];
      if (!k) return;
      try {
        await D.korrigieren(s.k || s.uri || s.a + '|' + s.t, k);
      } catch (err) { b.textContent = err.message; return; }
      G.korrigieren(S, k.jahr);
      s.t = k.titel || s.t; s.a = k.interpret || s.a;
      sichernSpiel(); break;
    }
    case 'songWeg': songAendern(b.dataset.uri, { weg: true }); return;
    case 'alleAn': auswahl('', true); return;
    case 'alleAus': auswahl('', false); return;
    // Spiel
    case 'play': abspielen(); return;
    case 'vorn': abspielen(); return;
    case 'pause': pl.pausieren(modus()).catch((err) => { U.spielFehler = pl.fehlerText(err); render(); }); return;
    case 'ueberspringen': G.naechsterSong(S); neuerZug(); break;
    case 'legen': G.legen(S, i); U.picking = null; sichernSpiel(); break;
    case 'tauschen': if (G.tauschen(S)) neuerZug(); break;
    case 'kaufen': G.kaufen(S); sichernSpiel(); break;
    case 'pick': U.picking = U.picking === i ? null : i; break;
    case 'ch': if (G.widersprechen(S, U.picking, i)) U.picking = null; sichernSpiel(); break;
    case 'aufloesen': G.aufloesen(S); sichernSpiel(); break;
    case 'gewusst': S.knew = !S.knew; sichernSpiel(); break;
    case 'weiter': if (G.weiter(S) && S.phase === 'verdeckt') neuerZug(); else sichernSpiel(); break;
    case 'ende':
      if (!U.endeSicher) { U.endeSicher = true; break; }
      U.endeSicher = false; E.namen = S.players.map((p) => p.n); sichernSetup();
      if (angemeldet()) pl.pausieren(modus()).catch(() => {});
      S = null; schreiben(SPIEL_KEY, null); ansicht = 'setup'; U.schritt = 'einrichten'; break;
    case 'revanche': starten(S.players.map((p) => p.n)); return;
    case 'neu': E.namen = S.players.map((p) => p.n); sichernSetup(); S = null; schreiben(SPIEL_KEY, null); ansicht = 'setup'; U.schritt = 'einrichten'; break;
  }
  render();
});

// ---------- Start ----------
const RUECKMELDUNG = {
  abgebrochen: 'Spotify-Anmeldung abgebrochen.',
  login: 'Spotify-Anmeldung hat nicht geklappt. Nochmal versuchen.',
  freischalten: 'Spotify lässt diesen Account nicht rein. In deiner Spotify-App unter „User Management“ freischalten (Name + E-Mail des Accounts).',
  passwort: 'Erst als Spielleitung anmelden.'
};

export function start() {
  const q = new URLSearchParams(location.search);
  if (['wie', 'spiel', 'einrichten', 'einrichtung'].includes(q.get('s'))) U.schritt = q.get('s');
  // Nach dem Spotify-Login dahin zurück, wo man herkam: Assistent oder Spiel-Einrichtung
  const imAssistent = !W.fertig && W.schritt !== 'hallo';
  if (q.get('spotify') === 'ok') { U.info = imAssistent ? '' : 'Mit Spotify verbunden.'; U.schritt = imAssistent ? 'einrichtung' : 'einrichten'; }
  if (q.get('fehler')) { U.fehler = RUECKMELDUNG[q.get('fehler')] || 'Das hat nicht geklappt.'; U.schritt = imAssistent ? 'einrichtung' : 'einrichten'; }
  if (!['handy', ...Object.keys(SPIELE)].includes(E.art)) E.art = 'handy';
  history.replaceState({ schritt: U.schritt }, '', U.schritt === 'start' ? '/' : '/?s=' + U.schritt);
  render();
  ichLaden();
}
