// Einstieg: je nach Adresse Startseite/Klassik, Host-Bildschirm, Spieler-Handy oder Statistik
const p = location.pathname;
let m;
if (/^\/j\/?$/.test(p)) import('./spieler.js').then((x) => x.startJ());
else if ((m = /^\/r\/([A-Za-z]{4})\/?$/.exec(p))) import('./spieler.js').then((x) => x.start(m[1].toUpperCase()));
else if ((m = /^\/h\/([A-Za-z]{4})\/?$/.exec(p))) import('./host.js').then((x) => x.start(m[1].toUpperCase()));
else if (/^\/statistik\/?$/.test(p)) import('./statistik.js').then((x) => x.start());
else import('./main.js').then((x) => x.start());
