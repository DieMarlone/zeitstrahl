// Spotify im Browser: Der Login läuft über den Server, der die Token des Hosts verwahrt.
// Der Browser holt sich nur ein kurzlebiges Access-Token für Wiedergabe und Geräteliste.
const API = 'https://api.spotify.com/v1';

export class SpotifyFehler extends Error {
  constructor(status, reason, message) {
    super(message || 'Spotify-Fehler ' + status);
    this.status = status;
    this.reason = reason || '';
  }
}

let token = null;
let holen = null;

export const anmelden = () => location.assign('/auth/spotify');
export async function abmelden() {
  token = null;
  await fetch('/api/abmelden', { method: 'POST', credentials: 'same-origin' }).catch(() => {});
}

export async function accessToken(erzwingen = false) {
  if (!erzwingen && token && token.ablauf - 60000 > Date.now()) return token.access;
  holen ??= fetch('/api/spotify/token' + (erzwingen ? '?neu=1' : ''), { credentials: 'same-origin' })
    .then(async (res) => {
      const d = await res.json().catch(() => ({}));
      if (!res.ok) throw new SpotifyFehler(res.status, res.status === 401 ? 'login' : '', d.fehler);
      token = d;
      return d;
    })
    .finally(() => { holen = null; });
  return (await holen).access;
}

const warte = (ms) => new Promise((r) => setTimeout(r, ms));

export async function api(pfad, { method = 'GET', query, body } = {}) {
  const url = new URL(pfad.startsWith('http') ? pfad : API + pfad);
  if (query) for (const [k, v] of Object.entries(query)) if (v != null) url.searchParams.set(k, v);
  for (let versuch = 0; versuch < 4; versuch++) {
    const res = await fetch(url, {
      method,
      headers: { Authorization: 'Bearer ' + await accessToken(), ...(body ? { 'Content-Type': 'application/json' } : {}) },
      body: body ? JSON.stringify(body) : undefined
    });
    if (res.status === 401 && versuch === 0) { await accessToken(true); continue; }
    if (res.status === 429) { await warte(Math.min(10, +res.headers.get('Retry-After') || 2) * 1000); continue; }
    if (res.status === 204 || res.status === 202) return null;
    const text = await res.text();
    let d = null;
    try { d = text ? JSON.parse(text) : null; } catch { /* manche Player-Antworten sind leer oder Text */ }
    if (!res.ok) throw new SpotifyFehler(res.status, d?.error?.reason, d?.error?.message);
    return d;
  }
  throw new SpotifyFehler(429, 'rate', 'Spotify bremst gerade, kurz warten');
}
