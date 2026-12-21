#!/usr/bin/env bash
# GitHub-Release ohne gh anlegen und die Dateien aus dist/ hochladen.
# Aufruf: ./release.sh 2026.12.21 "- Neu: …"
# Das Token (Fine-grained, Contents: Read and write) wird abgefragt und nirgends gespeichert.
set -euo pipefail

REPO="DieMarlone/zeitstrahl"
VERSION="${1:?Version fehlt, z. B. ./release.sh 2026.12.21}"
NOTIZEN="${2:-}"
TAG="v$VERSION"

cd "$(dirname "$0")"
[ -f dist/SHA256SUMS ] && grep -q . dist/SHA256SUMS || { echo "dist/ ist leer, erst make release VERSION=$VERSION"; exit 1; }
if [ "$(dist/zeitstrahl-linux-amd64 version 2>/dev/null)" != "zeitstrahl $VERSION" ]; then
	echo "dist/ ist nicht Version $VERSION, erst make release VERSION=$VERSION"; exit 1
fi

if [ -z "${GITHUB_TOKEN:-}" ]; then
	read -rsp "GitHub-Token: " GITHUB_TOKEN; echo
fi
AUTH=(-H "Authorization: Bearer $GITHUB_TOKEN" -H "Accept: application/vnd.github+json" -H "X-GitHub-Api-Version: 2022-11-28")

json() { python3 -c 'import json,sys; print(json.dumps(sys.argv[1]))' "$1"; }
feld() { python3 -c 'import json,sys; d=json.load(sys.stdin); print(d.get(sys.argv[1]) or "")' "$1"; }

echo "Lege Release $TAG an …"
ANTWORT=$(curl -sS "${AUTH[@]}" -X POST "https://api.github.com/repos/$REPO/releases" \
	-d "{\"tag_name\":$(json "$TAG"),\"target_commitish\":\"main\",\"name\":$(json "Zeitstrahl $VERSION"),\"body\":$(json "$NOTIZEN")}")
ID=$(echo "$ANTWORT" | feld id)
if [ -z "$ID" ]; then
	echo "Release ging nicht: $(echo "$ANTWORT" | feld message)"; exit 1
fi

for f in dist/zeitstrahl-*-* dist/Zeitstrahl-Setup-* dist/SHA256SUMS; do
	name=$(basename "$f")
	printf '  %-40s' "$name"
	code=$(curl -sS -o /dev/null -w '%{http_code}' "${AUTH[@]}" -H "Content-Type: application/octet-stream" \
		--data-binary @"$f" "https://uploads.github.com/repos/$REPO/releases/$ID/assets?name=$name")
	[ "$code" = 201 ] && echo "ok" || { echo "Fehler $code"; exit 1; }
done
echo "Fertig: https://github.com/$REPO/releases/tag/$TAG"
