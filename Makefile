VERSION ?= $(shell date +%Y.%m.%d)
LDFLAGS := -s -w -X main.version=$(VERSION)
ZIELE := linux/amd64 linux/arm64 windows/amd64 darwin/arm64
GO ?= go

.PHONY: build release veroeffentlichen test run

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o dist/zeitstrahl .

release: test
	rm -rf dist
	mkdir -p dist
	@for z in $(ZIELE); do \
		os=$${z%/*}; arch=$${z#*/}; ext=; [ $$os = windows ] && ext=.exe; \
		echo "→ $$os/$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o dist/zeitstrahl-$$os-$$arch$$ext . || exit 1; \
	done
	cp dist/zeitstrahl-windows-amd64.exe dist/Zeitstrahl-Setup-windows-amd64.exe
	cp dist/zeitstrahl-linux-amd64 dist/Zeitstrahl-Setup-linux-amd64
	cp dist/zeitstrahl-linux-arm64 dist/Zeitstrahl-Setup-linux-arm64
	cd dist && sha256sum zeitstrahl-*-* Zeitstrahl-Setup-* > SHA256SUMS
	@ls -lh dist

# GitHub-Release anlegen, daraus holen sich laufende Installationen ihr Update. Notizen: NOTIZEN="- Neu: …"
veroeffentlichen: release
	@if command -v gh >/dev/null; then \
		gh release create v$(VERSION) dist/zeitstrahl-*-* dist/Zeitstrahl-Setup-* dist/SHA256SUMS \
			--title "Zeitstrahl $(VERSION)" --notes "$(NOTIZEN)"; \
	else ./release.sh $(VERSION) "$(NOTIZEN)"; fi

test:
	$(GO) vet ./...
	$(GO) test ./...
	node --test

run:
	$(GO) run . --web-dir . --kein-browser
