// Wiedergabe hinter einer Schnittstelle: Spotify Connect (Handy steuert z. B. die Spotify-App) oder
// Web Playback SDK (Desktop-Browser wird selbst zum Gerät). Zeigt nie Titel oder Cover an.
import { api, accessToken, SpotifyFehler } from './spotify.js';

const GERAET_KEY = 'zeitstrahl-geraet';

export const istHandy = () =>
  /Android|iPhone|iPad|iPod/i.test(navigator.userAgent) ||
  (navigator.maxTouchPoints > 1 && /Mac/.test(navigator.platform));

// Das SDK braucht einen sicheren Kontext: HTTPS oder 127.0.0.1, nicht http://192.168.…
export const sdkMoeglich = () => !istHandy() && window.isSecureContext;
export const sdkHinweis = () => (istHandy() || window.isSecureContext ? ''
  : '<p class="hinweis">Direkt in diesem Browser kann Spotify hier nicht spielen. Das geht nur am Server-Rechner selbst oder über HTTPS. Nimm ein Gerät mit der Spotify-App, das kann auch dieser PC sein.</p>');

export function gemerktesGeraet() {
  try { return localStorage.getItem(GERAET_KEY) || null; } catch { return null; }
}
export function geraetMerken(id) {
  try { id ? localStorage.setItem(GERAET_KEY, id) : localStorage.removeItem(GERAET_KEY); } catch { /* egal */ }
}

export async function geraete() {
  const d = await api('/me/player/devices');
  return (d?.devices || []).filter((g) => !g.is_restricted);
}

// Fehler in Texte ohne Songdaten übersetzen
export function fehlerText(e) {
  if (e?.reason === 'NOT_FOUND') return 'Diesen Song findet Spotify nicht. Überspring ihn, kostet nichts.';
  if (e?.reason === 'PREMIUM_REQUIRED' || (e?.status === 403 && /premium/i.test(e.message)))
    return 'Für das Abspielen braucht ihr Spotify Premium.';
  if (e?.reason === 'NO_ACTIVE_DEVICE' || e?.status === 404)
    return 'Kein Spotify-Gerät gefunden. Spotify-App einmal öffnen und kurz was abspielen, dann zurück und „Geräte neu laden“.';
  if (e?.status === 401) return 'Spotify-Anmeldung abgelaufen. Bitte neu anmelden.';
  if (e?.status === 429) return 'Spotify bremst gerade. Kurz warten und nochmal.';
  if (e?.reason === 'sdk') return 'Der Browser-Player startet nicht. Wechsel auf ein Spotify-Gerät.';
  return 'Abspielen hat nicht geklappt. Nochmal versuchen.';
}

// ---------- Web Playback SDK (nur Desktop) ----------
let sdkPlayer = null;
let sdkGeraet = null;
let sdkLaden = null;

function sdkSkript() {
  if (window.Spotify) return Promise.resolve();
  return new Promise((ok, fail) => {
    window.onSpotifyWebPlaybackSDKReady = ok;
    const s = document.createElement('script');
    s.src = 'https://sdk.scdn.co/spotify-player.js';
    s.onerror = () => fail(new SpotifyFehler(0, 'sdk'));
    document.head.appendChild(s);
  });
}

// Das SDK setzt Titel und Cover in die Media Session (Sperrbildschirm, Medien-Overlay).
// Wir überschreiben das bei jeder Statusänderung, so gut der Browser es zulässt.
function mediaSessionNeutral() {
  if (!('mediaSession' in navigator)) return;
  try {
    navigator.mediaSession.metadata = new MediaMetadata({ title: 'Zeitstrahl', artist: 'Wer weiß es?', album: '' });
  } catch { /* nicht überall verfügbar */ }
}

export function sdkStarten() {
  sdkLaden ??= (async () => {
    await sdkSkript();
    sdkPlayer = new window.Spotify.Player({
      name: 'Zeitstrahl',
      getOAuthToken: (cb) => accessToken().then(cb, () => cb('')),
      volume: 0.9
    });
    const bereit = new Promise((ok, fail) => {
      sdkPlayer.addListener('ready', ({ device_id }) => { sdkGeraet = device_id; ok(device_id); });
      for (const ev of ['initialization_error', 'authentication_error', 'account_error'])
        sdkPlayer.addListener(ev, ({ message }) => fail(new SpotifyFehler(ev === 'account_error' ? 403 : 0, ev === 'account_error' ? 'PREMIUM_REQUIRED' : 'sdk', message)));
      setTimeout(() => fail(new SpotifyFehler(0, 'sdk', 'Zeitüberschreitung')), 15000);
    });
    sdkPlayer.addListener('player_state_changed', mediaSessionNeutral);
    if (!(await sdkPlayer.connect())) throw new SpotifyFehler(0, 'sdk');
    return bereit;
  })();
  sdkLaden.catch(() => { sdkLaden = null; });
  return sdkLaden;
}

// ---------- gemeinsame Schnittstelle ----------
// modus: 'connect' oder 'sdk'. Bei 'connect' muss vorher ein Gerät gemerkt sein.
export async function abspielen(modus, uri, positionMs = 0) {
  let geraet;
  if (modus === 'sdk') {
    geraet = sdkGeraet || await sdkStarten();
    // Autoplay-Sperre: muss aus einem Klick heraus passieren
    try { await sdkPlayer.activateElement(); } catch { /* ältere SDK-Version */ }
  } else {
    geraet = gemerktesGeraet();
    if (!geraet) throw new SpotifyFehler(404, 'NO_ACTIVE_DEVICE');
  }
  await api('/me/player/play', { method: 'PUT', query: { device_id: geraet }, body: { uris: [uri], position_ms: Math.max(0, Math.round(positionMs)) } });
  if (modus === 'sdk') mediaSessionNeutral();
}

// Nach dem Buzzer weiterspielen, wo pausiert wurde
export async function fortsetzen(modus) {
  const geraet = modus === 'sdk' ? sdkGeraet : gemerktesGeraet();
  if (!geraet) return;
  await api('/me/player/play', { method: 'PUT', query: { device_id: geraet } });
}

export async function pausieren(modus) {
  const geraet = modus === 'sdk' ? sdkGeraet : gemerktesGeraet();
  if (!geraet) return;
  try {
    await api('/me/player/pause', { method: 'PUT', query: { device_id: geraet } });
  } catch (e) {
    // Pausieren, obwohl schon pausiert, liefert 403 – ist kein Problem
    if (e.status !== 403 && e.status !== 404) throw e;
  }
}
