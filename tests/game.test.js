import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  neuesSpiel, legen, widersprechen, aufloesen, weiter, tauschen, kaufen,
  passt, auffuellen, gewinner, sortiert, lueckenText, korrigieren, MAX_TOKEN
} from '../js/game.js';

const songs = (jahre) => jahre.map((y, i) => ({ t: 'Song ' + i, a: 'X', y }));
const fest = () => 0.5;

// Baut einen Spielstand ohne Zufall: Spieler bekommen feste Karten, S.song ist gesetzt
function stand({ jahre, karten, song, tok = [2, 2, 2], ziel = 10 }) {
  const S = neuesSpiel({ namen: karten.map((_, i) => 'P' + i), ziel, songs: songs(jahre), rng: fest });
  S.players = karten.map((c, i) => ({ n: 'P' + i, cards: c.slice(), tok: tok[i] }));
  S.cur = 0;
  S.song = song;
  S.deck = jahre.map((_, i) => i).filter((i) => i !== song && !karten.flat().includes(i));
  S.phase = 'verdeckt';
  return S;
}

const viele = [1960, 1970, 1980, 1990, 2000, 1975, 1985, 1995, 2005, 2010, 2015, 2020, 1965, 1999];

test('neues Spiel: jeder hat 1 Karte und 2 Token, ein Song liegt bereit', () => {
  const S = neuesSpiel({ namen: ['A', 'B', ' ', 'C'], songs: songs(viele) });
  assert.equal(S.players.length, 3);
  for (const p of S.players) { assert.equal(p.cards.length, 1); assert.equal(p.tok, 2); }
  assert.notEqual(S.song, null);
  assert.equal(S.phase, 'verdeckt');
});

test('zu wenige Songs oder Spieler werden abgelehnt', () => {
  assert.throws(() => neuesSpiel({ namen: ['A', 'B'], songs: songs([1, 2, 3]) }));
  assert.throws(() => neuesSpiel({ namen: [], songs: songs(viele) }));
});

test('einsortieren: richtig, falsch, gleiches Jahr zählt', () => {
  // P0 hat 1970 und 1990, Song ist 1980
  const S = stand({ jahre: viele, karten: [[1, 3], [0]], song: 2 });
  assert.equal(passt(S, 0), false);
  assert.equal(passt(S, 1), true);
  assert.equal(passt(S, 2), false);
  S.songs[S.song].y = 1990;
  assert.equal(passt(S, 1), true, 'gleiches Jahr rechts');
  assert.equal(passt(S, 2), true, 'gleiches Jahr links');
});

test('richtig gelegt: Karte gehört dem aktiven Spieler', () => {
  const S = stand({ jahre: viele, karten: [[1, 3], [0]], song: 2 });
  legen(S, 1); aufloesen(S);
  assert.equal(S.ok, true);
  assert.equal(S.got, 0);
  assert.deepEqual(sortiert(S, S.players[0]), [1, 2, 3]);
});

test('Widerspruch: kostet 1 Token, Widersprecher mit richtiger Lücke klaut', () => {
  const S = stand({ jahre: viele, karten: [[1, 3], [0], [4]], song: 2 });
  legen(S, 0);
  assert.equal(widersprechen(S, 1, 1), true);
  assert.equal(S.players[1].tok, 1);
  aufloesen(S);
  assert.equal(S.ok, false);
  assert.equal(S.got, 1);
  assert.ok(S.players[1].cards.includes(2));
  assert.equal(S.players[0].cards.length, 2);
});

test('Widerspruch: jede Lücke nur einmal, nicht die des Aktiven, nicht ohne Token, nicht selbst', () => {
  const S = stand({ jahre: viele, karten: [[1, 3], [0], [4]], song: 2, tok: [2, 2, 0] });
  legen(S, 0);
  assert.equal(widersprechen(S, 1, 0), false, 'Lücke des Aktiven');
  assert.equal(widersprechen(S, 0, 1), false, 'aktiver Spieler selbst');
  assert.equal(widersprechen(S, 2, 1), false, 'kein Token');
  assert.equal(widersprechen(S, 1, 2), true);
  assert.equal(widersprechen(S, 1, 1), false, 'zweimal derselbe Spieler');
  S.players[2].tok = 1;
  assert.equal(widersprechen(S, 2, 2), false, 'Lücke schon besetzt');
});

test('erster Widersprecher mit richtiger Lücke gewinnt, falscher verliert nur den Token', () => {
  const S = stand({ jahre: viele, karten: [[1, 3], [0], [4]], song: 2 });
  legen(S, 2);
  widersprechen(S, 1, 0);
  widersprechen(S, 2, 1);
  aufloesen(S);
  assert.equal(S.got, 2);
  assert.equal(S.players[1].tok, 1);
});

test('keiner richtig: Karte ist weg', () => {
  const S = stand({ jahre: viele, karten: [[1, 3], [0]], song: 2 });
  legen(S, 0); widersprechen(S, 1, 2); aufloesen(S);
  assert.equal(S.got, null);
  assert.equal(S.players[0].cards.length + S.players[1].cards.length, 3);
});

test('Titel gewusst: +1 Token, höchstens 5', () => {
  const S = stand({ jahre: viele, karten: [[1], [0]], song: 2, tok: [MAX_TOKEN, 2] });
  legen(S, 1); aufloesen(S); S.knew = true; weiter(S, fest);
  assert.equal(S.players[0].tok, MAX_TOKEN);
  assert.equal(S.cur, 1);
  assert.equal(S.phase, 'verdeckt');
});

test('Song tauschen kostet 1 Token und gibt einen neuen Song', () => {
  const S = stand({ jahre: viele, karten: [[1], [0]], song: 2, tok: [1, 2] });
  assert.equal(tauschen(S, fest), true);
  assert.equal(S.players[0].tok, 0);
  assert.notEqual(S.song, 2);
  assert.equal(tauschen(S, fest), false);
});

test('Karte kaufen: 3 Token, wird einsortiert, kann zum Sieg führen', () => {
  const S = stand({ jahre: viele, karten: [[1, 3], [0]], song: 2, tok: [3, 2], ziel: 3 });
  assert.equal(kaufen(S, fest), true);
  assert.equal(S.players[0].tok, 0);
  assert.equal(S.players[0].cards.length, 3);
  assert.equal(S.phase, 'sieg');
  assert.equal(S.win, 0);
});

test('Sieg auch durch geklaute Karte', () => {
  const S = stand({ jahre: viele, karten: [[1, 3], [0, 4]], song: 2, ziel: 3 });
  legen(S, 0); widersprechen(S, 1, 1); aufloesen(S); weiter(S, fest);
  assert.equal(S.phase, 'sieg');
  assert.equal(S.win, 1);
  assert.equal(gewinner(S), 1);
});

test('Deck leer: nicht vergebene Songs werden neu gemischt', () => {
  const S = stand({ jahre: viele, karten: [[1, 3], [0]], song: 2 });
  S.deck = [];
  auffuellen(S, fest);
  const vergeben = new Set([0, 1, 2, 3]);
  assert.equal(S.deck.length, viele.length - 4);
  assert.ok(S.deck.every((k) => !vergeben.has(k)));
});

test('Lückentexte', () => {
  const S = stand({ jahre: viele, karten: [[1, 3], [0]], song: 2 });
  const p = S.players[0];
  assert.equal(lueckenText(S, p, 0), 'Früher als 1970');
  assert.equal(lueckenText(S, p, 1), 'Zwischen 1970 und 1990');
  assert.equal(lueckenText(S, p, 2), 'Später als 1990');
});

test('Jahr korrigiert: Karte wird zurückgenommen und neu gewertet', () => {
  const S = {
    phase: 'verdeckt', ziel: 10, cur: 0, song: 2, slot: null, ok: null, knew: false, ch: [], got: null, deck: [],
    songs: [{ y: 1980 }, { y: 1990 }, { y: 2000 }],
    players: [{ n: 'A', cards: [0], tok: 2 }, { n: 'B', cards: [1], tok: 2 }]
  };
  legen(S, 1); widersprechen(S, 1, 0); aufloesen(S);
  assert.deepEqual([S.got, S.players[0].cards.length], [0, 2]);
  korrigieren(S, 1970);
  assert.deepEqual([S.ok, S.got, S.players[0].cards.length, S.players[1].cards.length], [false, 1, 1, 2]);
  assert.equal(S.phase, 'aufgeloest');
});
