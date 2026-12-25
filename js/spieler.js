// Spieler-Handy in „Alle raten“ und „Zeitstrahl parallel“: beitreten, tippen, Ergebnis sehen.
// Vor dem Auflösen schickt der Server hierher nichts über den laufenden Song.
import { szene, zeichnen, vinyl, esc, lesen, mehrzahl, schreiben, farbe, karte, cover, api, verbinden, wachHalten, fristAb, sekundenBis, MODUS_NAME, tokenPunkte, installHinweis, spielerFarbe, designSetzen } from './ui.js';

const app = document.getElementById('app');
let code = '';
let Z = null;
let ich = null;            // { id, token }
let verbindung = null;
let verbunden = false;
let frist = null;
let fehler = '';
let zu = '';
let busy = false;
// Entwurf des Tipps, überlebt Updates vom Server
let T = { nr: null, jahr: null, slot: null, titel: '', interpret: '' };
let gerendert = '';

const key = () => 'zeitstrahl-raum-' + code;
const zahl = (x) => (x == null ? '–' : x.toLocaleString('de-DE'));

function vBeitreten() {
  const name = lesen('zeitstrahl-name') || '';
  return `<h1>Raum ${esc(code)}</h1><p class="mute">Gib deinen Namen ein, dann bist du dabei.</p>
  ${fehler ? `<p class="fehler">${esc(fehler)}</p>` : ''}
  <div class="box"><label for="name" style="margin-top:0">Dein Name</label>
  <input id="name" value="${esc(name)}" maxlength="20" autocomplete="nickname" enterkeyhint="go">
  <button class="pri full" style="margin-top:10px" data-a="beitreten" ${busy ? 'disabled' : ''}>Mitspielen</button></div>`;
}

const meineFarbe = () => spielerFarbe(Z.spieler.find((p) => p.id === Z.ich.id)?.farbe ?? Z.ich.id);
const mitKarten = () => Z.einst.modus === 'parallel' || Z.einst.modus === 'klassik';
let buzzBis = null;
const kopf = () => `<div class="top"><a class="btn heim" href="/" aria-label="Zur Startseite">‹</a><h2><i class="spdot gross" style="background:${meineFarbe()}"></i>${esc(Z.ich.name)}</h2><span class="chip">${mitKarten() ? `${Z.ich.karten.length}/${Z.einst.ziel} Karten` : mehrzahl(Z.ich.punkte, 'Punkt', 'Punkte')}${Z.einst.modus === 'klassik' ? ' ' + tokenPunkte(Z.ich.tok) : ''}</span></div>
  ${verbunden ? '' : '<p class="hinweis">Verbindung weg, versuche neu …</p>'}
  ${fehler ? `<p class="fehler">${esc(fehler)}</p>` : ''}`;

function vLobby() {
  return `${kopf()}<h1 style="margin-top:12px">Du bist drin!</h1>
  <p>${esc(MODUS_NAME[Z.einst.modus])}. Gleich geht's los, schau auf den großen Bildschirm.</p>
  <div class="chips wrapchips">${Z.spieler.map((p) => `<div class="chip ${p.id === Z.ich.id ? 'on' : ''}">${esc(p.name)}</div>`).join('')}</div>
  ${Z.einst.modus === 'hoeher' ? '<p class="mute small">Bei jedem Song steht ein Jahr auf dem großen Bildschirm. Du tippst nur: früher oder später?</p>'
    : Z.einst.modus === 'buzzer' ? '<p class="mute small">Du bekommst einen Buzzer. Wer zuerst drückt, darf Titel oder Interpret eintippen.</p>'
    : Z.einst.modus === 'klassik' ? '<p class="mute small">Reihum ist einer dran und legt den Song in seinen Zeitstrahl. Die anderen können für 1 Token widersprechen und die Karte klauen.</p>'
    : Z.einst.modus === 'parallel' ? '<p class="mute small">Du bekommst gleich eine erste Karte in deinen Zeitstrahl. Dann sortierst du jeden Song ein.</p>'
    : '<p class="mute small">Bei jedem Song tippst du das Jahr. Je näher, desto mehr Punkte. Titel und Interpret bringen extra.</p>'}
  ${installHinweis()}`;
}

function countdown() {
  const s = sekundenBis(frist);
  return s == null ? '' : `<div class="countdown klein ${s <= 5 ? 'knapp' : ''}" id="countdown">${s}</div>`;
}

function wissenFelder() {
  const lohn = { klassik: '(beides: +1 Token)', alle: '(+3 je)' }[Z.einst.modus];
  return `<details class="box wissen" ${T.titel || T.interpret ? 'open' : ''}><summary>Titel oder Interpret gewusst? ${lohn}</summary>
  <label for="titel">Titel</label><input id="titel" value="${esc(T.titel)}" maxlength="80" autocomplete="off" autocorrect="off" spellcheck="false">
  <label for="interpret">Interpret</label><input id="interpret" value="${esc(T.interpret)}" maxlength="80" autocomplete="off" autocorrect="off" spellcheck="false"></details>`;
}

function vRundeAlle() {
  const r = Z.runde;
  if (r.tipp) {
    return `${kopf()}<div class="rundenkopf"><h2><span class="rec minirec">${vinyl}</span>Runde ${r.nr}</h2>${countdown()}</div>
    <div class="big"><span class="mute">Dein Tipp</span><div class="yr" style="background:${farbe(r.tipp.jahr)}">${r.tipp.jahr}</div>
    ${r.tipp.titel || r.tipp.interpret ? `<p class="small">${esc(r.tipp.titel)}${r.tipp.titel && r.tipp.interpret ? ' · ' : ''}${esc(r.tipp.interpret)}</p>` : ''}</div>
    <p style="text-align:center" id="abgabe">Warte auf die anderen (${r.abgegeben}/${Z.spieler.length})</p>`;
  }
  const mitte = Math.round((Z.jahrMin + Z.jahrMax) / 2 / 5) * 5;
  const j = T.jahr ?? mitte;
  return `${kopf()}<div class="rundenkopf"><h2><span class="rec minirec">${vinyl}</span>Runde ${r.nr}</h2>${countdown()}</div>
  <p class="mute" style="text-align:center">Aus welchem Jahr ist der Song?</p>
  <div class="jahrwahl">
    <div class="yr jahranzeige" id="jahranzeige" style="background:${farbe(j)}">${j}</div>
    <input type="range" id="jahr" min="${Z.jahrMin}" max="${Z.jahrMax}" step="1" value="${j}" aria-label="Jahr">
    <div class="schritte4"><button data-a="plus" data-d="-10">−10</button><button data-a="plus" data-d="-1">−1</button><button data-a="plus" data-d="1">+1</button><button data-a="plus" data-d="10">+10</button></div>
  </div>
  ${wissenFelder()}
  <button class="pri full play" data-a="abgeben" ${T.jahr == null ? 'disabled' : ''}>${T.jahr == null ? 'Erst Jahr wählen' : 'Abgeben: ' + j}</button>
  <p class="mute small" style="text-align:center" id="abgabe">${r.abgegeben}/${Z.spieler.length} haben getippt</p>`;
}

function lueckenText(tl, i) {
  if (!tl.length) return 'Hier';
  if (i === 0) return 'Früher als ' + tl[0].y;
  if (i === tl.length) return 'Später als ' + tl[tl.length - 1].y;
  return 'Zwischen ' + tl[i - 1].y + ' und ' + tl[i].y;
}

function vRundeParallel() {
  const r = Z.runde;
  const tl = Z.ich.karten;
  if (r.tipp) {
    return `${kopf()}<div class="rundenkopf"><h2><span class="rec minirec">${vinyl}</span>Runde ${r.nr}</h2>${countdown()}</div>
    <div class="big"><span class="mute">Gelegt</span><h2>${esc(lueckenText(tl, r.tipp.slot))}</h2></div>
    <p style="text-align:center" id="abgabe">Warte auf die anderen (${r.abgegeben}/${Z.spieler.length})</p>`;
  }
  const slot = (i) => `<button class="slot ${T.slot === i ? 'mine' : ''}" data-a="slot" data-i="${i}">${esc(lueckenText(tl, i))}</button>`;
  return `${kopf()}<div class="rundenkopf"><h2><span class="rec minirec">${vinyl}</span>Runde ${r.nr}</h2>${countdown()}</div>
  <p class="mute">Wo gehört der Song in deinen Zeitstrahl?</p>
  <div class="tl">${tl.map((k, i) => slot(i) + karte(k)).join('')}${slot(tl.length)}</div>
  <button class="pri full play" data-a="abgeben" ${T.slot == null ? 'disabled' : ''}>${T.slot == null ? 'Erst Lücke wählen' : 'Abgeben'}</button>
  <p class="mute small" style="text-align:center" id="abgabe">${r.abgegeben}/${Z.spieler.length} haben getippt</p>`;
}

function vAufloesung() {
  const s = Z.song;
  const t = Z.runde?.tipp;
  const parallel = Z.einst.modus === 'parallel';
  let ergebnis;
  if (Z.einst.modus === 'buzzer') {
    const w = Z.buzzer?.versuche.find((x) => x.ok);
    ergebnis = t ? `<div class="verdict ok">Erkannt! +${t.punkte}</div>` : `<div class="verdict ${w ? '' : 'bad'}">${w ? esc(w.name) + ' hat\'s erkannt' : 'Keiner hat\'s erkannt'}</div>`;
  } else if (Z.einst.modus === 'hoeher') {
    ergebnis = !t ? '<div class="verdict bad">Kein Tipp abgegeben</div>'
      : `<div class="verdict ${t.richtig ? 'ok' : 'bad'}">${t.richtig ? 'Richtig! +' + t.punkte : 'Daneben'}</div><p style="text-align:center">Vergleich war ${Z.runde.ref}, du hast ${t.wahl === 'frueher' ? 'früher' : 'später'} gesagt.</p>`;
  } else if (!t) ergebnis = '<div class="verdict bad">Kein Tipp abgegeben</div>';
  else if (parallel) ergebnis = `<div class="verdict ${t.richtig ? 'ok' : 'bad'}">${t.richtig ? 'Richtig! Karte gehört dir.' : 'Daneben.'}</div>`;
  else {
    const abw = Math.abs(t.abw);
    ergebnis = `<div class="verdict ${t.punkte >= 5 ? 'ok' : t.punkte ? '' : 'bad'}">+${t.punkte} Punkte</div>
    <p style="text-align:center">Du: ${t.jahr} · ${abw === 0 ? 'exakt!' : abw + (abw === 1 ? ' Jahr' : ' Jahre') + ' daneben'}</p>`;
  }
  const wissen = t && Z.einst.modus !== 'buzzer' && (t.titelOk || t.interpretOk) ? `<p style="text-align:center">${t.titelOk ? '<span class="marke">Titel richtig</span>' : ''}${t.interpretOk ? '<span class="marke">Interpret richtig</span>' : ''}</p>` : '';
  return `${kopf()}${ergebnis}${wissen}
  <div class="big">${cover(s.cover)}<div class="yr" style="background:${farbe(s.y)}">${s.y}</div><h2>${esc(s.t)}</h2><p>${esc(s.a)}</p></div>
  ${rangliste()}
  ${parallel ? `<h2 style="font-size:20px;margin-top:16px">Dein Zeitstrahl</h2><div class="tl">${Z.ich.karten.map(karte).join('')}</div>` : ''}`;
}

function rangliste() {
  const parallel = mitKarten();
  return `<ol class="stand">${Z.spieler.map((p) => `<li class="${p.id === Z.ich.id ? 'ich' : ''}"><span class="platz">${p.platz}.</span> <b>${esc(p.name)}</b> <span>${parallel ? mehrzahl(p.karten, 'Karte', 'Karten') : p.punkte}</span></li>`).join('')}</ol>`;
}

function vEnde() {
  const st = Z.stat;
  const s = st?.spieler.find((x) => x.id === Z.ich.id);
  const parallel = mitKarten();
  const sieger = Z.sieger || [];
  const gewonnen = sieger.includes(Z.ich.name);
  const zeilen = [];
  if (s) {
    if (parallel) zeilen.push(['Karten', s.karten], ['Richtig gelegt', `${s.richtig} von ${s.runden}`]);
    if (Z.einst.modus === 'klassik') zeilen.push(['Geklaut', s.geklaut], ['Widersprochen', s.widersprochen], ['Token übrig', s.tok]);
    if (Z.einst.modus === 'hoeher') { zeilen.length = 0; zeilen.push(['Punkte', s.punkte], ['Richtig', `${s.richtig} von ${s.runden}`]); }
    if (Z.einst.modus === 'buzzer') { zeilen.length = 0; zeilen.push(['Punkte', s.punkte], ['Runden gewonnen', s.richtig]); }
    if (Z.einst.modus === 'alle') {
      zeilen.push(['Punkte', s.punkte], ['Exakt', s.exakt], ['Höchstens 2 daneben', s.nah]);
      if (s.avgAbw != null) zeilen.push(['Ø daneben', zahl(s.avgAbw) + ' Jahre']);
      if (s.tendenz != null && Math.abs(s.tendenz) >= 0.5) zeilen.push(['Tendenz', `du schätzt ${zahl(Math.abs(s.tendenz))} Jahre zu ${s.tendenz < 0 ? 'früh' : 'spät'}`]);
    }
    if (s.bestesJz != null) zeilen.push(['Liegt dir', s.bestesJz + 'er']);
    if (s.schwachJz != null) zeilen.push(['Liegt dir nicht', s.schwachJz + 'er']);
    if (s.serie > 1) zeilen.push(['Beste Serie', s.serie + ' in Folge']);
  }
  return `${kopf()}<h1 class="sieger" style="margin:12px 0">${gewonnen ? 'Gewonnen!' : sieger.length ? esc(sieger.join(' & ')) + ' gewinnt' : 'Vorbei'}</h1>
  ${s ? `<div class="box statkarte"><b>Platz ${s.platz}</b><dl>${zeilen.map(([k, v]) => `<dt>${k}</dt><dd>${v}</dd>`).join('')}</dl></div>` : ''}
  ${rangliste()}
  <p class="mute small" style="text-align:center">Nochmal? Bleib einfach hier, die Spielleitung startet am großen Bildschirm.</p>
  <a class="btn full" href="/">Zur Startseite</a>`;
}

// ---------- Höher oder tiefer ----------
function vRundeHoeher() {
  const r = Z.runde;
  if (r.tipp) {
    return `${kopf()}<div class="rundenkopf"><h2><span class="rec minirec">${vinyl}</span>Runde ${r.nr}</h2>${countdown()}</div>
    <div class="big"><span class="mute">Du sagst</span><h2>${r.tipp.wahl === 'frueher' ? 'Früher' : 'Später'} als ${r.ref}</h2></div>
    <p style="text-align:center" id="abgabe">Warte auf die anderen (${r.abgegeben}/${Z.spieler.length})</p>`;
  }
  return `${kopf()}<div class="rundenkopf"><h2><span class="rec minirec">${vinyl}</span>Runde ${r.nr}</h2>${countdown()}</div>
  <p class="mute" style="text-align:center">Ist der Song früher oder später erschienen als</p>
  <div class="jahrwahl"><div class="yr jahranzeige" style="background:${farbe(r.ref)}">${r.ref}</div></div>
  <div class="hoeherwahl"><button class="pri" data-a="wahl" data-w="frueher">↓ Früher</button><button class="pri" data-a="wahl" data-w="spaeter">↑ Später</button></div>
  <p class="mute small" style="text-align:center" id="abgabe">${r.abgegeben}/${Z.spieler.length} haben getippt</p>`;
}

// ---------- Buzzer ----------
function vRundeBuzzer() {
  const r = Z.runde;
  const b = Z.buzzer;
  const ich = Z.ich.id;
  let mitte;
  if (b.gesperrt.includes(ich)) mitte = '<div class="big"><h2>Diese Runde bist du raus.</h2><p class="mute">Nächste Runde wieder.</p></div>';
  else if (b.buzz?.id === ich) {
    mitte = `<h1 class="dran">Du bist dran!</h1><p>Titel oder Interpret, eins reicht. Noch <b id="buzzrest">${sekundenBis(buzzBis)}</b> Sekunden.</p>
    <div class="box"><label for="titel" style="margin-top:0">Titel</label><input id="titel" value="${esc(T.titel)}" maxlength="80" autocomplete="off" autocorrect="off" spellcheck="false" enterkeyhint="send">
    <label for="interpret">Interpret</label><input id="interpret" value="${esc(T.interpret)}" maxlength="80" autocomplete="off" autocorrect="off" spellcheck="false" enterkeyhint="send"></div>
    <button class="pri full play" data-a="antwort">Abschicken</button>`;
  } else if (b.buzz) mitte = `<div class="big"><h2>${esc(b.buzz.name)} antwortet …</h2><p class="mute">Liegt ${esc(b.buzz.name)} daneben, ist der Buzzer wieder frei.</p></div>`;
  else mitte = '<button class="buzzer" data-a="buzz" aria-label="Buzzer drücken">Buzz!</button><p class="mute" style="text-align:center">Drück, sobald du Titel oder Interpret weißt.</p>';
  return `${kopf()}<div class="rundenkopf"><h2><span class="rec minirec">${vinyl}</span>Runde ${r.nr}</h2>${countdown()}</div>${mitte}
  ${b.versuche.length ? `<ul class="versuche">${b.versuche.map((x) => `<li>${esc(x.name)}: ${x.zeit ? 'Zeit abgelaufen' : `„${esc([x.titel, x.interpret].filter(Boolean).join(' – '))}“ ✗`}</li>`).join('')}</ul>` : ''}`;
}

// ---------- Zeitstrahl klassisch: einer legt, die anderen widersprechen ----------
function vKlassik() {
  const k = Z.klassik;
  const tl = k.zeitstrahl;
  const ichDran = k.aktiv === Z.ich.id;
  const gekauft = k.gekauft ? `<p class="hinweis">Gekauft und einsortiert: <b>${esc(k.gekauft.t)}</b> (${k.gekauft.y})</p>` : '';
  if (k.schritt === 'legen') {
    if (ichDran) {
      const slot = (i) => `<button class="slot ${T.slot === i ? 'mine' : ''}" data-a="slot" data-i="${i}">${esc(lueckenText(tl, i))}</button>`;
      return `${kopf()}<h1 class="dran">Du bist dran!</h1><p class="mute">Hör zu und tipp an, wo der Song in deinen Zeitstrahl gehört.</p>${gekauft}
      <div class="tl">${tl.map((c, i) => slot(i) + karte(c)).join('')}${slot(tl.length)}</div>
      ${wissenFelder()}
      <button class="pri full play" data-a="legen" ${T.slot == null ? 'disabled' : ''}>${T.slot == null ? 'Erst Lücke wählen' : 'Hier legen'}</button>
      <div class="row" style="margin-top:10px"><button data-a="tauschen" ${Z.ich.tok < 1 ? 'disabled' : ''}>Song tauschen (1 Token)</button><button data-a="kaufen" ${Z.ich.tok < 3 ? 'disabled' : ''}>Karte kaufen (3 Token)</button></div>`;
    }
    return `${kopf()}<h2 style="margin-top:14px">${esc(k.name)} ist dran</h2><p class="mute">… und legt gerade. Gleich darfst du widersprechen.</p>${gekauft}
    <p class="small" style="margin-top:12px"><b>Zeitstrahl von ${esc(k.name)}</b></p><div class="tl">${tl.map(karte).join('')}</div>`;
  }
  const wer = (i) => (i === k.slot ? k.name : k.ch.find((c) => c.slot === i)?.name);
  const meins = k.ch.find((c) => c.id === Z.ich.id);
  const markiert = (i) => `<div class="slot taken ${i === k.slot ? 'mine' : ''}">${esc(lueckenText(tl, i))}: <b>${esc(wer(i))}</b></div>`;
  if (ichDran) {
    return `${kopf()}<h2 style="margin-top:14px">Gelegt: ${esc(lueckenText(tl, k.slot))}</h2>
    <p class="mute">Die anderen können jetzt widersprechen. Aufgelöst wird am großen Bildschirm.</p>
    <div class="tl">${tl.map((c, i) => (wer(i) ? markiert(i) : '<div class="slot ghost"></div>') + karte(c)).join('')}${wer(tl.length) ? markiert(tl.length) : ''}</div>`;
  }
  const kann = !meins && Z.ich.tok >= 1;
  const luecke = (i) => {
    if (wer(i)) return markiert(i);
    return kann ? `<button class="slot ${T.slot === i ? 'mine' : ''}" data-a="slot" data-i="${i}">${esc(lueckenText(tl, i))}</button>` : '<div class="slot ghost"></div>';
  };
  return `${kopf()}<h2 style="margin-top:14px">${esc(k.name)} legt ${esc(lueckenText(tl, k.slot).toLowerCase())}</h2>
  ${meins ? `<p class="hinweis">Du hast widersprochen: ${esc(lueckenText(tl, meins.slot))}</p>`
    : kann ? `<p>Glaubst du, das ist falsch? Wähl eine andere Lücke, kostet 1 Token. Liegt ${esc(k.name)} daneben und du richtig, gehört die Karte dir.</p>`
      : '<p class="mute">Du hast keine Token zum Widersprechen.</p>'}
  <div class="tl">${tl.map((c, i) => luecke(i) + karte(c)).join('')}${luecke(tl.length)}</div>
  ${kann ? `<button class="pri full play" data-a="widerspruch" ${T.slot == null ? 'disabled' : ''}>${T.slot == null ? 'Lücke wählen' : 'Widersprechen (1 Token)'}</button>` : ''}
  <p class="mute small" style="text-align:center">Aufgelöst wird am großen Bildschirm.</p>`;
}

function vKlassikAufl() {
  const k = Z.klassik;
  const s = Z.song;
  const ichDran = k.aktiv === Z.ich.id;
  let text, gut = false;
  if (k.got === Z.ich.id) { text = ichDran ? 'Richtig! Die Karte gehört dir.' : 'Geklaut! Die Karte gehört dir.'; gut = true; }
  else if (k.ok) text = `Richtig, die Karte gehört ${k.name}.`;
  else if (k.gotName) text = `${k.gotName} klaut die Karte!`;
  else text = 'Daneben, die Karte ist weg!';
  const meins = k.ch.find((c) => c.id === Z.ich.id);
  return `${kopf()}<div class="verdict ${gut ? 'ok' : k.got ? '' : 'bad'}">${esc(text)}</div>
  ${meins && k.got !== Z.ich.id ? '<p style="text-align:center">Dein Widerspruch lag daneben, der Token ist weg.</p>' : ''}
  ${ichDran && k.knew ? '<p style="text-align:center"><span class="marke">Titel & Interpret gewusst: +1 Token</span></p>' : ''}
  <div class="big">${cover(s.cover)}<div class="yr" style="background:${farbe(s.y)}">${s.y}</div><h2>${esc(s.t)}</h2><p>${esc(s.a)}</p></div>
  ${rangliste()}
  <p class="small" style="margin-top:14px"><b>Dein Zeitstrahl</b></p><div class="tl">${Z.ich.karten.map(karte).join('')}</div>`;
}

function render(erzwingen = false) {
  document.title = 'Zeitstrahl';
  let html;
  if (zu) html = `<h1>Raum ${esc(code)}</h1><p>${esc(zu)}</p><a class="btn full" href="/">Zur Startseite</a>`;
  else if (!ich) html = vBeitreten();
  else if (!Z) html = `<h1>Raum ${esc(code)}</h1><p class="mute">Verbinde …</p>`;
  else if (Z.einst.modus === 'klassik' && Z.klassik && Z.phase === 'runde') html = vKlassik();
  else if (Z.einst.modus === 'klassik' && Z.klassik && Z.phase === 'aufloesung') html = vKlassikAufl();
  else html = ({ lobby: vLobby, runde: { parallel: vRundeParallel, hoeher: vRundeHoeher, buzzer: vRundeBuzzer }[Z.einst.modus] || vRundeAlle, aufloesung: vAufloesung, ende: vEnde })[Z.phase]?.() || '';
  if (html === gerendert && !erzwingen) return;
  gerendert = html;
  const fokus = document.activeElement?.id;
  const sel = fokus && document.activeElement.selectionStart != null ? [document.activeElement.selectionStart, document.activeElement.selectionEnd] : null;
  const offen = document.querySelector('details.wissen')?.open;
  const wechsel = szene(app, Z && !zu ? [Z.phase, Z.runde?.nr, Z.klassik?.schritt, Z.klassik?.aktiv, Z.buzzer?.buzz?.id].join('|') : 'start');
  zeichnen(app, html, wechsel);
  if (offen && document.querySelector('details.wissen')) document.querySelector('details.wissen').open = true;
  if (fokus) {
    const el = document.getElementById(fokus);
    if (el && el !== document.activeElement) { el.focus(); if (sel && el.setSelectionRange) try { el.setSelectionRange(...sel); } catch { /* range */ } }
  }
}

function nachStand(neu) {
  const alt = Z;
  Z = neu;
  designSetzen(neu.einst?.design, true);
  fehler = '';
  if (neu.phase === 'runde' && neu.runde?.rest != null) frist = fristAb(neu.runde.rest);
  else if (neu.phase !== 'runde') frist = null;
  const tkey = neu.phase === 'runde' ? neu.runde.nr + '|' + (neu.klassik?.schritt || '') + '|' + (neu.klassik?.aktiv || '') : null;
  if (tkey && T.nr !== tkey) {
    T = { nr: tkey, jahr: null, slot: null, titel: '', interpret: '' };
    if (!neu.klassik || neu.klassik.aktiv === neu.ich.id || neu.klassik.schritt === 'widerspruch') navigator.vibrate?.(60);
  }
  if (!alt || alt.phase !== neu.phase || alt.runde?.nr !== neu.runde?.nr) window.scrollTo(0, 0);
  wachHalten(neu.phase !== 'ende');
  // Während jemand am Schieberegler zieht oder tippt, nur die Zähler aktualisieren statt neu zu zeichnen
  buzzBis = neu.buzzer?.buzz ? fristAb(neu.buzzer.buzz.rest) : null;
  if (neu.buzzer?.buzz?.id === neu.ich.id && alt?.buzzer?.buzz?.id !== neu.ich.id) { T.titel = ''; T.interpret = ''; }
  const tippt = (neu.einst.modus === 'alle' || neu.einst.modus === 'parallel') && neu.phase === 'runde' && !neu.runde?.tipp && alt?.phase === 'runde' && alt.runde?.nr === neu.runde.nr && !alt.runde?.tipp;
  if (tippt) {
    const el = document.getElementById('abgabe');
    if (el) el.textContent = `${neu.runde.abgegeben}/${neu.spieler.length} haben getippt`;
    return;
  }
  render();
}

setInterval(() => {
  const br = document.getElementById('buzzrest');
  if (br && buzzBis != null) br.textContent = sekundenBis(buzzBis);
  const el = document.getElementById('countdown');
  if (el && frist != null) {
    const s = sekundenBis(frist);
    el.textContent = s;
    el.classList.toggle('knapp', s <= 5);
  }
}, 250);

function jahrSetzen(y) {
  y = Math.max(Z.jahrMin, Math.min(Z.jahrMax, y));
  T.jahr = y;
  const anz = document.getElementById('jahranzeige');
  const r = document.getElementById('jahr');
  const btn = app.querySelector('[data-a="abgeben"]');
  if (anz) { anz.textContent = y; anz.style.background = farbe(y); }
  if (r && +r.value !== y) r.value = y;
  if (btn) { btn.disabled = false; btn.textContent = 'Abgeben: ' + y; }
}

app.addEventListener('input', (e) => {
  const t = e.target;
  if (t.id === 'jahr') jahrSetzen(+t.value);
  else if (t.id === 'titel') T.titel = t.value;
  else if (t.id === 'interpret') T.interpret = t.value;
});

app.addEventListener('keydown', (e) => {
  if (e.key === 'Enter' && e.target.id === 'name') app.querySelector('[data-a="beitreten"]')?.click();
  if (e.key === 'Enter' && (e.target.id === 'titel' || e.target.id === 'interpret')) app.querySelector('[data-a="antwort"]')?.click();
});

async function beitreten(name, token) {
  busy = true; fehler = ''; render();
  try {
    const d = await api('/api/raum/' + code + '/beitreten', { method: 'POST', body: { name, token } });
    ich = d;
    schreiben(key(), d);
    if (name) schreiben('zeitstrahl-name', name);
    busy = false;
    verbindungAuf();
    return true;
  } catch (e) {
    busy = false;
    if (e.status === 404) zu = e.message;
    else fehler = e.message;
    render();
    return false;
  }
}

app.addEventListener('click', (e) => {
  const b = e.target.closest('[data-a]');
  if (!b || b.disabled) return;
  switch (b.dataset.a) {
    case 'beitreten': beitreten(document.getElementById('name')?.value || '', ''); return;
    case 'plus': jahrSetzen((T.jahr ?? +document.getElementById('jahr').value) + +b.dataset.d); return;
    case 'slot': T.slot = +b.dataset.i; render(true); return;
    case 'legen':
      if (!verbindung?.senden({ a: 'legen', slot: T.slot, titel: T.titel, interpret: T.interpret })) { fehler = 'Keine Verbindung. Gleich nochmal.'; render(true); }
      return;
    case 'widerspruch':
      if (!verbindung?.senden({ a: 'widerspruch', slot: T.slot })) { fehler = 'Keine Verbindung. Gleich nochmal.'; render(true); }
      return;
    case 'wahl':
      if (!verbindung?.senden({ a: 'tipp', wahl: b.dataset.w })) { fehler = 'Keine Verbindung. Gleich nochmal.'; render(true); }
      return;
    case 'buzz':
      navigator.vibrate?.(40);
      verbindung?.senden({ a: 'buzz' });
      return;
    case 'antwort':
      verbindung?.senden({ a: 'antwort', titel: T.titel, interpret: T.interpret });
      return;
    case 'tauschen': case 'kaufen':
      verbindung?.senden({ a: b.dataset.a });
      return;
    case 'abgeben': {
      const m = { a: 'tipp', titel: T.titel, interpret: T.interpret };
      if (Z.einst.modus === 'parallel') m.slot = T.slot; else m.jahr = T.jahr;
      if (!verbindung?.senden(m)) { fehler = 'Keine Verbindung. Gleich nochmal.'; render(true); }
      return;
    }
  }
});

function verbindungAuf() {
  verbindung?.schliessen();
  verbindung = verbinden('/ws/' + code + '?token=' + encodeURIComponent(ich.token), {
    onNachricht: (m) => {
      if (m.typ === 'zustand') nachStand(m);
      else if (m.typ === 'fehler') { fehler = m.text; render(true); }
      else if (m.typ === 'entfernt') { zu = 'Die Spielleitung hat dich aus dem Raum genommen.'; schreiben(key(), null); verbindung.schliessen(); render(); }
      else if (m.typ === 'geschlossen') { zu = 'Der Raum ist geschlossen. Danke fürs Mitspielen!'; schreiben(key(), null); verbindung.schliessen(); render(); }
    },
    onStatus: (s) => { verbunden = s; if (Z) render(true); },
    // Token nicht mehr gültig (z. B. Raum neu) → neu beitreten lassen
    onAbgelehnt: async () => {
      try {
        await api('/api/raum/' + code + '/beitreten', { method: 'POST', body: { name: '', token: ich.token } });
        return true;
      } catch (e) {
        // Nur bei „Raum weg“ oder „Token ungültig“ raus, nicht bei Rate-Limit oder Serverfehler
        if (e.status !== 404 && e.status !== 400) return true;
        verbindung.schliessen();
        schreiben(key(), null);
        ich = null; Z = null;
        if (e.status === 404) zu = 'Diesen Raum gibt es nicht mehr.';
        render();
        return false;
      }
    }
  });
}

// ---------- /j: Code und Name auf einer Seite ----------
function vJ() {
  const name = lesen('zeitstrahl-name') || '';
  const c = new URLSearchParams(location.search).get('c') || '';
  return `<h1>Beim Spiel mitmachen</h1><p class="mute">Gib den Code vom großen Bildschirm ein. Klappt am Handy, Tablet oder Laptop.</p>
  ${fehler ? `<p class="fehler">${esc(fehler)}</p>` : ''}
  <div class="box"><label for="jcode" style="margin-top:0">Raumcode</label>
  <input id="jcode" class="codefeld" value="${esc(c)}" maxlength="4" autocomplete="off" autocapitalize="characters" autocorrect="off" spellcheck="false" inputmode="text" enterkeyhint="next" placeholder="ABCD">
  <label for="jname">Dein Name</label><input id="jname" value="${esc(name)}" maxlength="20" autocomplete="nickname" enterkeyhint="go">
  <button class="pri full play" style="margin-top:14px" data-a="jlos" ${busy ? 'disabled' : ''}>Beitreten</button></div>
  ${installHinweis()}
  <p style="text-align:center"><a href="/">Selbst ein Spiel leiten</a></p>`;
}

async function jLos() {
  const c = (document.getElementById('jcode')?.value || '').trim().toUpperCase();
  const name = (document.getElementById('jname')?.value || '').trim();
  if (!/^[A-Z]{4}$/.test(c)) { fehler = 'Der Code hat 4 Buchstaben.'; app.innerHTML = vJ(); return; }
  if (!name) { fehler = 'Wie heißt du?'; app.innerHTML = vJ(); document.getElementById('jname')?.focus(); return; }
  code = c;
  const alt = lesen(key());
  busy = true; fehler = ''; app.innerHTML = vJ();
  try {
    const d = await api('/api/raum/' + c + '/beitreten', { method: 'POST', body: { name, token: alt?.token || '' } });
    schreiben(key(), d);
    schreiben('zeitstrahl-name', name);
    location.assign('/r/' + c);
    return;
  } catch (e) {
    fehler = e.status === 404 ? 'Diesen Raum gibt es nicht. Code richtig?' : e.message;
  }
  busy = false;
  app.innerHTML = vJ();
}

export function startJ() {
  document.title = 'Zeitstrahl';
  app.innerHTML = vJ();
  const feld = document.getElementById('jcode');
  app.addEventListener('input', (e) => { if (e.target.id === 'jcode') e.target.value = e.target.value.toUpperCase().replace(/[^A-Z]/g, ''); });
  app.addEventListener('click', (e) => { if (e.target.closest('[data-a="jlos"]')) jLos(); });
  app.addEventListener('keydown', (e) => {
    if (e.key !== 'Enter') return;
    if (e.target.id === 'jcode') document.getElementById('jname')?.focus();
    else if (e.target.id === 'jname') jLos();
  });
  setTimeout(() => (feld.value ? document.getElementById('jname') : feld)?.focus(), 50);
}

export function start(c) {
  code = c;
  ich = lesen(key());
  render();
  if (ich?.token) verbindungAuf();
  else {
    api('/api/raum/' + code).catch((e) => { if (e.status === 404) { zu = 'Diesen Raum gibt es nicht. Code richtig?'; render(); } });
    setTimeout(() => document.getElementById('name')?.focus(), 50);
  }
}
