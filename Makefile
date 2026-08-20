.PHONY: build test vet lint tidy clean assets third-party-notices build-release run install uninstall

GO ?= go
VERSION ?= 0.0.0-dev
LDFLAGS := -ldflags "-X main.version=$(VERSION)"



export TMPDIR ?= $(HOME)/.cache/gocoon-agent-tmp
$(shell mkdir -p $(TMPDIR))

build:
	$(GO) build $(LDFLAGS) -o dist/gocoon-agent ./cmd/gocoon-agent

test:
	$(GO) test ./... -race -count=1

vet:
	$(GO) vet ./...

lint:
	@which golangci-lint >/dev/null || { echo "golangci-lint not installed"; exit 1; }
	@out=$$(gofmt -l internal/ cmd/); if [ -n "$$out" ]; then echo "gofmt dirty:"; echo "$$out"; exit 1; fi
	golangci-lint run ./...

tidy:
	$(GO) mod tidy

clean:
	rm -rf dist
	find internal/runner/assets -type f ! -name '.keep' -delete 2>/dev/null || true
	mkdir -p internal/runner/assets && touch internal/runner/assets/.keep

run: build
	./dist/gocoon-agent start

assets:
	./scripts/fetch-gocoon-assets.sh





third-party-notices:
	node scripts/generate-third-party-notices.mjs

build-release: assets
	$(GO) build $(LDFLAGS) -o dist/gocoon-agent ./cmd/gocoon-agent



INSTALL_DIR ?= $(HOME)/.local/bin
install: build-release
	@mkdir -p $(INSTALL_DIR)
	install -m 0755 dist/gocoon-agent $(INSTALL_DIR)/gocoon-agent
	@echo "installed to $(INSTALL_DIR)/gocoon-agent"
	@command -v gocoon-agent >/dev/null 2>&1 || \
	  echo "warning: $(INSTALL_DIR) is not on PATH — add it to your shell profile"

uninstall:
	rm -f $(INSTALL_DIR)/gocoon-agent
	@echo "removed $(INSTALL_DIR)/gocoon-agent"
