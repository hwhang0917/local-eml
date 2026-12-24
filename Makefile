BINARY      := local-eml
PKG         := ./cmd/local-eml
DIST_DIR    := dist
VERSION     := $(shell cat VERSION 2>/dev/null | tr -d '[:space:]')
COMMIT      := $(shell git rev-parse HEAD 2>/dev/null)
BUILD_DATE  := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
# Settings → About and `local-eml version` show the commit and build date.
LDFLAGS     := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildDate=$(BUILD_DATE)
# Google sign-in's client secret is never committed (see
# internal/mailauth/providers.go); a build bakes it in from the environment.
ifneq ($(LOCAL_EML_GOOGLE_CLIENT_SECRET),)
LDFLAGS     += -X github.com/hwhang0917/local-eml/internal/mailauth.GoogleClientSecret=$(LOCAL_EML_GOOGLE_CLIENT_SECRET)
endif
# wails: app mode opens in a window of its own (cmd/local-eml/window_wails.go).
# production: Wails without its dev tooling. purego: Wails' CGO-free backend
# on macOS and Linux, so the build stays pure Go. Without the tags the binary
# still builds, and app mode opens a browser window.
TAGS        := wails,production,purego
GOFLAGS     := -trimpath -tags $(TAGS)
PORT        ?= 7878
INTRO_PORT  ?= 8000
DOCS_PORT   ?= 5173

# Pure-Go build (modernc.org/sqlite needs no CGO) — enables clean cross-compile.
export CGO_ENABLED := 0

PLATFORMS := \
	linux/amd64 \
	linux/arm64 \
	darwin/amd64 \
	darwin/arm64 \
	windows/amd64

.PHONY: help install build go-build web-build web-dev run test layout-test preview-docs bench cover tidy fmt vet check clean cross sync-version icons

help:
	@echo "Targets:"
	@echo "  install        npm ci (web/, exact lockfile) + go module download/verify"
	@echo "  build          sync-version + web-build + go-build (single binary)"
	@echo "  go-build       Go binary only (assumes web/dist/ is up to date)"
	@echo "  web-build      Build the Vue SPA into web/dist/"
	@echo "  web-dev        Run Vite dev server (proxies /api to the Go server)"
	@echo "  preview-docs   Serve the landing page on INTRO_PORT=$(INTRO_PORT) and the guide (live reload) on DOCS_PORT=$(DOCS_PORT)"
	@echo "  sync-version   Propagate VERSION file into web/package.json"
	@echo "  icons          Regenerate the Windows icon/version resources (cmd/local-eml/rsrc_*.syso)"
	@echo "  run            Run the server on PORT=$(PORT) (default 7878)"
	@echo "  test           Run unit tests"
	@echo "  layout-test    Check UI text wraps cleanly in en/ko/ja/zh from 360px up (Playwright; builds web + binary)"
	@echo "  bench          Benchmark in Docker on generated mail: SIZES=\"10k 100k\" (add 1m, 2m...), results in BENCH_OUT=$(BENCH_OUT)"
	@echo "  cover          Run unit tests with coverage; open the report with go tool cover -html=coverage.out"
	@echo "  check          fmt + vet + test"
	@echo "  tidy           go mod tidy"
	@echo "  fmt            gofmt -s -w"
	@echo "  vet            go vet ./..."
	@echo "  cross          Cross-compile binaries for all platforms into $(DIST_DIR)/"
	@echo "  clean          Remove built binaries"

install:
	cd web && npm ci
	go mod download
	go mod verify

build: sync-version web-build go-build

sync-version:
	@if [ -z "$(VERSION)" ]; then echo "VERSION file missing or empty" >&2; exit 1; fi
	@jq --arg v "$(VERSION)" '.version = $$v' web/package.json > web/package.json.tmp \
		&& mv web/package.json.tmp web/package.json
	@echo "VERSION=$(VERSION) synced into web/package.json"

go-build:
	go build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $(BINARY) $(PKG)

# Windows-only: the Go linker embeds rsrc_windows_*.syso from the package dir
# (icon, version info, DPI-aware manifest). Other targets ignore them. The
# generated files are committed so plain `go build` has the icon; rerun this
# when the icon changes, and release.yml reruns it so the version is current.
WINRES := go run github.com/tc-hib/go-winres@v0.3.3
icons:
	@if [ -z "$(VERSION)" ]; then echo "VERSION file missing or empty" >&2; exit 1; fi
	$(WINRES) make --in $(PKG)/winres/winres.json --out $(PKG)/rsrc --arch amd64,arm64 \
		--product-version $(VERSION) --file-version $(VERSION)

web-build:
	cd web && npm run build
	@touch web/dist/.gitkeep

web-dev:
	cd web && npm run dev

# Two servers because the landing page is plain files and the guide is
# VitePress. Ctrl-C stops both.
preview-docs:
	@echo "landing page: http://127.0.0.1:$(INTRO_PORT)/"
	@trap 'kill 0' EXIT; \
	python3 -m http.server $(INTRO_PORT) --bind 127.0.0.1 -d docs/intro & \
	(cd docs/site && npm run dev -- --port $(DOCS_PORT) --strictPort) & \
	wait

run:
	go run $(PKG) serve --port $(PORT)

test:
	CGO_ENABLED=1 go test ./... -race -count=1
	cd internal/updater/sigstoreoracle && go test ./... -count=1

# Renders every page in en/ko/ja/zh at window widths from 360px up and fails on
# labels that break inside a word ("다운로" / "드"), wrapped buttons and
# sideways scrolling. Needs Chromium: `cd web && npx playwright install chromium`.
layout-test: web-build go-build
	cd web && LOCAL_EML_BIN=$(CURDIR)/$(BINARY) npx playwright test

# Generates mock mail inside a container, imports it through the HTTP API,
# times pages and searches, and runs the store micro-benchmarks; see
# bench/README.md. `make bench SIZES="10k 100k 1m"` adds a million-email run.
SIZES     ?= 10k 100k
BENCH_OUT ?= $(CURDIR)/bench-results
BENCH_ENV ?=
bench:
	docker build -f bench/Dockerfile --build-arg COMMIT=$(COMMIT) -t local-eml-bench .
	mkdir -p $(BENCH_OUT)
	docker run --rm -v $(BENCH_OUT):/results $(foreach e,$(BENCH_ENV),-e $(e)) local-eml-bench $(SIZES)

cover:
	CGO_ENABLED=1 go test ./... -race -count=1 -covermode=atomic -coverprofile=coverage.out
	@go tool cover -func=coverage.out | tail -1

tidy:
	go mod tidy

fmt:
	gofmt -s -w .

vet:
	go vet ./...

check: fmt vet test

cross: sync-version web-build $(DIST_DIR)
	@for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; \
		ext=""; [ "$$os" = "windows" ] && ext=".exe"; \
		out=$(DIST_DIR)/$(BINARY)-$$os-$$arch$$ext; \
		echo "  -> $$out"; \
		GOOS=$$os GOARCH=$$arch go build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $$out $(PKG) || exit 1; \
	done

$(DIST_DIR):
	mkdir -p $(DIST_DIR)

clean:
	rm -f $(BINARY) $(BINARY).exe
	rm -rf $(DIST_DIR)
