BINARY    := agentic
BUILD_DIR := dist
# build/install are local dev targets - VERSION defaults to "dev" so the proxy
# image compiles from local source instead of installing a published module
# that may not have the code being developed yet. dist/docker-dist produce
# distributable artifacts, so they override VERSION to the real tag below.
VERSION    ?= dev
COMMIT     ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "")
BUILD_DATE ?= $(shell date -u +%Y-%m-%d)
INSTALL_METHOD ?=
LDFLAGS     = -s -w \
              -X github.com/dylanvgils/agentic-cli/internal/infra/buildinfo.Version=$(VERSION) \
              -X github.com/dylanvgils/agentic-cli/internal/infra/buildinfo.Commit=$(COMMIT) \
              -X github.com/dylanvgils/agentic-cli/internal/infra/buildinfo.BuildDate=$(BUILD_DATE) \
              $(if $(INSTALL_METHOD),-X github.com/dylanvgils/agentic-cli/internal/infra/buildinfo.InstallMethod=$(INSTALL_METHOD))
GOFLAGS   := CGO_ENABLED=0
GOVULNCHECK_VERSION ?= v1.11.0
GOVULNCHECK := go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)

.PHONY: build install uninstall dist docker-dist test test-coverage bench-proxy-e2e test-integration test-integration-sandbox lint audit audit-json clean verify-checksums fix-checksums verify-checksums-all fix-checksums-all

build:
	$(GOFLAGS) go build -trimpath -ldflags="$(LDFLAGS)" -o bin/$(BINARY) ./cmd/cli

install: INSTALL_METHOD = make
install:
	$(GOFLAGS) go build -trimpath -ldflags="$(LDFLAGS)" -o bin/$(BINARY) ./cmd/cli
	@mkdir -p ~/.local/bin
	@# Rename into place: overwriting a running binary breaks it
	cp bin/$(BINARY) ~/.local/bin/.$(BINARY).new
	mv -f ~/.local/bin/.$(BINARY).new ~/.local/bin/$(BINARY)
	@if ! echo "$$PATH" | grep -q "$$HOME/.local/bin"; then \
		echo "Note: add ~/.local/bin to your PATH (e.g. export PATH=\"\$$HOME/.local/bin:\$$PATH\")"; \
	fi

uninstall:
	rm -f ~/.local/bin/$(BINARY)

dist: VERSION = $(shell git describe --tags --abbrev=0 2>/dev/null || echo "dev")
dist:
	@mkdir -p $(BUILD_DIR)
	GOOS=linux   GOARCH=amd64 $(GOFLAGS) go build -trimpath -ldflags="$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY)-linux-amd64 ./cmd/cli
	GOOS=linux   GOARCH=arm64 $(GOFLAGS) go build -trimpath -ldflags="$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY)-linux-arm64 ./cmd/cli
	GOOS=darwin  GOARCH=arm64 $(GOFLAGS) go build -trimpath -ldflags="$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY)-darwin-arm64 ./cmd/cli
	GOOS=windows GOARCH=amd64 $(GOFLAGS) go build -trimpath -ldflags="$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY)-windows-amd64.exe ./cmd/cli

docker-dist:
	docker buildx build --file build/Dockerfile --target export --output $(BUILD_DIR)/ .

test:
	go test ./...

test-coverage:
	go test -cover -coverprofile=coverage.out ./...

# Needs Docker: request latency direct vs through agentic-proxy (and msb native vs agentic with MSB=1), as tables.
bench-proxy-e2e:
	go run -tags integration ./test/integration/cmd/buildimages perf
	AGENTIC_ITEST_IMAGES_BUILT=1 AGENTIC_ITEST_MICROSANDBOX=$(MSB) AGENTIC_ITEST_PERF=1 go test -tags integration -count=1 -timeout 30m -v -run 'TestPerf' ./test/integration/perf; \
		status=$$?; go run -tags integration ./test/integration/cmd/cleanup --all; exit $$status

# Needs Docker. PKGS="egress proxy" picks packages, MSB=1 requires msb; removes the test images after, except on CI.
test-integration:
	go run -tags integration ./test/integration/cmd/buildimages $(PKGS)
	@echo
	go build -tags integration -o bin/testlog ./test/integration/cmd/testlog
	AGENTIC_ITEST_IMAGES_BUILT=1 AGENTIC_ITEST_MICROSANDBOX=$(MSB) go test -tags integration -count=1 -timeout 20m -json \
		$(or $(addprefix ./test/integration/,$(PKGS)),./test/integration/...) 2>&1 | bin/testlog $(if $(GITHUB_ACTIONS),--groups); \
		status=$$?; echo; go run -tags integration ./test/integration/cmd/cleanup $(if $(CI),,--all); exit $$status

# The packages that pass inside an agentic run: images needs every tool's download hosts, microsandbox
# needs KVM and dind a sidecar that can create user namespaces.
test-integration-sandbox:
	$(MAKE) test-integration PKGS="$(filter-out cmd platform images microsandbox dind,$(notdir $(wildcard test/integration/*)))"

lint:
	golangci-lint run ./...

# Dependency integrity + known vulnerabilities; also run nightly by the audit workflow.
audit:
	go mod verify
	$(GOVULNCHECK) ./...

# Findings as JSON for the audit workflow's issue report; exits 0 even when vulnerable.
audit-json:
	@$(GOVULNCHECK) -format json ./...

# Pinned checksums only (nvm and aqua) - safe to run on every PR, since these
# only change when this repo bumps the pinned version itself. Fixing them needs cosign.
verify-checksums:
	.github/scripts/verify-script-checksums.sh --pinned-only

fix-checksums:
	.github/scripts/update-signed-checksums.sh

# All checksums, including the tools' installer scripts that track a
# stable "latest" URL and can drift upstream at any time - used by the daily
# scheduled refresh workflow, not per-PR CI.
verify-checksums-all:
	.github/scripts/verify-script-checksums.sh

fix-checksums-all:
	.github/scripts/verify-script-checksums.sh --fix
	.github/scripts/update-signed-checksums.sh

clean:
	rm -rf bin/ $(BUILD_DIR)
