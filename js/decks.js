// Decks liegen jetzt auf dem Server: Import, Jahresprüfung (MusicBrainz) und Korrekturen laufen dort.
import { api } from './ui.js';

export const ladeDecks = () => api('/api/decks');
export const deckMitSongs = (id) => id === 'klassiker' ? api('/api/klassiker') : api('/api/decks/' + encodeURIComponent(id));
export const playlistImportieren = (eingabe) => api('/api/import', { method: 'POST', body: { eingabe }, frist: 130 });
export const meinePlaylists = () => api('/api/playlists');
export const deckLoeschen = (id) => api('/api/decks/' + encodeURIComponent(id), { method: 'DELETE' });
export const deckPruefen = (id) => api('/api/decks/' + encodeURIComponent(id) + '/pruefen', { method: 'POST' });

// { jahr } = Jahr von Hand gesetzt, { weg: true } = rausgeworfen. Gilt dauerhaft, auch beim nächsten Import.
export const korrigieren = (schluessel, aenderung) => api('/api/korrektur', { method: 'POST', body: { schluessel, ...aenderung } });

export const spielSongs = (sprachen, decks) => api('/api/songs', { method: 'POST', body: { sprachen, decks } });

export async function uriFuer(song) {
  if (song.uri) return song.uri;
  return (await api('/api/uri', { method: 'POST', body: { t: song.t, a: song.a } })).uri;
}
