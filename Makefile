VERSION ?= $(shell date +%Y.%m.%d)
LDFLAGS := -s -w -X main.version=$(VERSION)
ZIELE := linux/amd64 linux/arm64 windows/amd64 darwin/arm64
GO ?= go

.PHONY: build release test run

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o dist/zeitstrahl .

release: test
	mkdir -p dist
	@for z in $(ZIELE); do \
		os=$${z%/*}; arch=$${z#*/}; ext=; [ $$os = windows ] && ext=.exe; \
		echo "→ $$os/$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o dist/zeitstrahl-$$os-$$arch$$ext . || exit 1; \
	done
	cd dist && sha256sum zeitstrahl-*-* > SHA256SUMS
	@ls -lh dist

test:
	$(GO) vet ./...
	$(GO) test ./...
	node --test

run:
	$(GO) run . --web-dir . --kein-browser
