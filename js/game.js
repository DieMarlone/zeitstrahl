// Reine Spiellogik ohne DOM. Alle Funktionen verändern den übergebenen State direkt.
// Ein Song ist { t, a, y, ... }; Karten und Deck speichern nur Indizes in S.songs.

export const MAX_TOKEN = 5;
export const START_TOKEN = 2;
export const ZIELE = [5, 8, 10, 12, 15];

export function mischen(arr, rng = Math.random) {
  for (let i = arr.length - 1; i > 0; i--) {
    const j = Math.floor(rng() * (i + 1));
    [arr[i], arr[j]] = [arr[j], arr[i]];
  }
  return arr;
}

export function neuesSpiel({ namen, ziel = 10, songs, rng = Math.random }) {
  const spieler = namen.map((n) => n.trim()).filter(Boolean);
  if (spieler.length < 1 || spieler.length > 10) throw new Error('1 bis 10 Spieler');
  if (songs.length < spieler.length * 2 + 5) throw new Error('Zu wenige Songs');
  const S = {
    phase: 'verdeckt', ziel, songs, cur: 0, song: null, slot: null, ok: null,
    knew: false, ch: [], got: null, bought: null, win: null
  };
  S.deck = mischen(songs.map((_, i) => i), rng);
  S.players = mischen(spieler.slice(), rng).map((n) => ({ n, cards: [S.deck.pop()], tok: START_TOKEN }));
  naechsterSong(S, rng);
  return S;
}

export const aktiv = (S) => S.players[S.cur];
export const jahr = (S, k) => S.songs[k].y;
export const sortiert = (S, p) => p.cards.slice().sort((x, y) => jahr(S, x) - jahr(S, y));

// Deck leer → alle Songs, die gerade niemand hat, neu mischen
export function auffuellen(S, rng = Math.random) {
  if (S.deck.length) return;
  const belegt = new Set(S.players.flatMap((p) => p.cards));
  if (S.song != null) belegt.add(S.song);
  S.deck = mischen(S.songs.map((_, i) => i).filter((i) => !belegt.has(i)), rng);
}

export function naechsterSong(S, rng = Math.random) {
  S.song = null;
  auffuellen(S, rng);
  S.song = S.deck.length ? S.deck.pop() : null;
  S.slot = null; S.ok = null; S.knew = false; S.ch = []; S.got = null; S.bought = null;
}

// Lücke i im Zeitstrahl von Spieler p: 0 = ganz vorn, cards.length = ganz hinten.
// Gleiches Jahr links oder rechts zählt als richtig.
export function passt(S, i, p = aktiv(S)) {
  const tl = sortiert(S, p).map((k) => jahr(S, k));
  const y = jahr(S, S.song);
  return (i === 0 || tl[i - 1] <= y) && (i === tl.length || tl[i] >= y);
}

export function legen(S, i) {
  if (S.phase !== 'verdeckt') return false;
  if (i < 0 || i > aktiv(S).cards.length) return false;
  S.slot = i; S.ch = []; S.phase = 'widerspruch';
  return true;
}

export function widersprechen(S, wer, i) {
  if (S.phase !== 'widerspruch' || wer === S.cur) return false;
  const q = S.players[wer];
  if (!q || q.tok < 1) return false;
  if (i < 0 || i > aktiv(S).cards.length || i === S.slot) return false;
  if (S.ch.some((c) => c.slot === i || c.p === wer)) return false;
  q.tok--;
  S.ch.push({ p: wer, slot: i });
  return true;
}

export function aufloesen(S) {
  if (S.phase !== 'widerspruch') return false;
  S.ok = passt(S, S.slot);
  S.got = null;
  if (S.ok) {
    aktiv(S).cards.push(S.song);
    S.got = S.cur;
  } else {
    const c = S.ch.find((c) => passt(S, c.slot));
    if (c) { S.players[c.p].cards.push(S.song); S.got = c.p; }
  }
  S.phase = 'aufgeloest';
  return true;
}

// Jahr stimmte nicht: Karte zurücknehmen und die Runde mit dem neuen Jahr nochmal werten
export function korrigieren(S, y) {
  if (S.phase !== 'aufgeloest') return false;
  if (S.got != null) { const p = S.players[S.got]; p.cards = p.cards.filter((k) => k !== S.song); }
  S.songs[S.song].y = y;
  S.phase = 'widerspruch';
  return aufloesen(S);
}

export function gewinner(S) {
  return S.players.findIndex((p) => p.cards.length >= S.ziel);
}

export function weiter(S, rng = Math.random) {
  if (S.phase !== 'aufgeloest') return false;
  if (S.knew) aktiv(S).tok = Math.min(MAX_TOKEN, aktiv(S).tok + 1);
  const w = gewinner(S);
  if (w >= 0) { S.win = w; S.phase = 'sieg'; return true; }
  S.cur = (S.cur + 1) % S.players.length;
  naechsterSong(S, rng);
  S.phase = 'verdeckt';
  return true;
}

export function tauschen(S, rng = Math.random) {
  if (S.phase !== 'verdeckt' || aktiv(S).tok < 1) return false;
  aktiv(S).tok--;
  naechsterSong(S, rng);
  return true;
}

// 3 Token: oberste Karte vom Deck, landet automatisch richtig im Zeitstrahl
export function kaufen(S, rng = Math.random) {
  if (S.phase !== 'verdeckt' || aktiv(S).tok < 3) return false;
  auffuellen(S, rng);
  if (!S.deck.length) return false;
  aktiv(S).tok -= 3;
  const k = S.deck.pop();
  aktiv(S).cards.push(k);
  S.bought = k;
  const w = gewinner(S);
  if (w >= 0) { S.win = w; S.phase = 'sieg'; }
  return true;
}

export function lueckenText(S, p, i) {
  const tl = sortiert(S, p);
  if (!tl.length) return 'Hier';
  if (i === 0) return 'Früher als ' + jahr(S, tl[0]);
  if (i === tl.length) return 'Später als ' + jahr(S, tl[tl.length - 1]);
  return 'Zwischen ' + jahr(S, tl[i - 1]) + ' und ' + jahr(S, tl[i]);
}
