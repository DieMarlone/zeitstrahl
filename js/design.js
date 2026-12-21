// Läuft vor dem ersten Zeichnen, damit das gewählte Design nicht erst nach dem Laden umspringt
try { const d = JSON.parse(localStorage.getItem('zeitstrahl-design')); if (['platte', 'kassette', 'disco'].includes(d)) document.documentElement.dataset.skin = d; } catch { /* egal */ }
