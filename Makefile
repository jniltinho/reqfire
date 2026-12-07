# reqfire — build, test and package.
APP     := reqfire
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/jniltinho/reqfire/internal/server.Version=$(VERSION)
IMAGE   ?= ghcr.io/jniltinho/reqfire:latest
DATA    ?= data-local/data
PKG     := github.com/jniltinho/reqfire
# the desktop window is compiled in with a tag, and needs no CGO: GTK 4 and WebKitGTK 6.0 are loaded at run time on
# Linux (purego), WebView2 on Windows. Without the tag the binary has no window and is static.
DESKTOP_LINUX   := desktop production purego
DESKTOP_WINDOWS := desktop production

.PHONY: help deps frontend build build-desktop build-prod dist dist-docker-dados archives test check check-layers check-desktop docker run

help: ## this list
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-12s %s\n", $$1, $$2}'

deps: ## Go modules and the frontend's packages
	go mod download
	cd frontend && npm ci --no-audit --no-fund

frontend: ## build the console into web/dist (embedded in the binary)
	cd frontend && npx vp build

build: ## bin/reqfire for this machine (uses the web/dist already built)
	CGO_ENABLED=0 go build -ldflags "-X github.com/jniltinho/reqfire/internal/server.Version=$(VERSION)" -o bin/$(APP) .

build-desktop: ## bin/reqfire with the desktop window (Linux amd64; opening it needs GTK 4 and WebKitGTK 6.0)
	CGO_ENABLED=0 go build -tags "$(DESKTOP_LINUX)" -ldflags "-X $(PKG)/internal/server.Version=$(VERSION)" -o bin/$(APP) .

build-prod: frontend ## the release binary: console embedded, stripped, reproducible paths
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(APP) .

dist: ## release archives (Linux amd64/arm64, Windows amd64) in dist/, built inside Docker (no Go or Node needed here)
	docker build -f Dockerfile.build --build-arg VERSION=$(VERSION) --output dist .

dist-docker-dados: ## private Docker package: the image saved, the local database and key in data/, compose and subir.sh, in data-local/dist/ (never publish)
	bash scripts/dist-docker-data.sh $(VERSION) $(DATA) data-local/dist

archives: ## the same archives with the local Go, from an already built web/dist (what Dockerfile.build runs)
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags "$(DESKTOP_LINUX)" -trimpath -ldflags "$(LDFLAGS)" -o dist/$(APP) .
	tar -czf dist/$(APP)_$(VERSION:v%=%)_linux_amd64.tar.gz -C dist $(APP) -C .. README.md README.pt-BR.md -C desktop/linux reqfire.desktop reqfire.png
	if [ -n "$(APPIMAGE_RUNTIME)" ]; then sh desktop/linux/appimage.sh dist/$(APP) "$(APPIMAGE_RUNTIME)" dist/$(APP)-$(VERSION:v%=%)-x86_64.AppImage; fi
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/$(APP) .
	tar -czf dist/$(APP)_$(VERSION:v%=%)_linux_arm64.tar.gz -C dist $(APP) -C .. README.md README.pt-BR.md
	rm -f dist/$(APP)
	go run ./desktop/windows/winicon -icon desktop/linux/reqfire.png -manifest desktop/windows/reqfire.exe.manifest -out rsrc_windows_amd64.syso
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags "$(DESKTOP_WINDOWS)" -trimpath -ldflags "$(LDFLAGS)" -o dist/$(APP).exe .
	cd dist && cp ../README.md ../README.pt-BR.md . && zip -q $(APP)_$(VERSION:v%=%)_windows_amd64.zip $(APP).exe README.md README.pt-BR.md && rm -f $(APP).exe README.md README.pt-BR.md
	cd dist && sha256sum $$(ls *.tar.gz *.zip *.AppImage 2>/dev/null) > checksums.txt

test: ## Go unit tests
	go test ./...

check: ## what CI checks: format, vet, frontend lint/format, tests
	@test -z "$$(gofmt -l cmd internal desktop main.go web)" || { gofmt -l cmd internal desktop main.go web; echo "gofmt: files above need formatting"; exit 1; }
	go vet ./...
	GOOS=windows go vet -tags "$(DESKTOP_WINDOWS)" ./cmd/... ./internal/...
	$(MAKE) check-layers
	cd frontend && npx vp check
	$(MAKE) test

check-layers: ## the window toolkit stays behind internal/desktop: no other package may import Wails, purego or D-Bus
	@bad=$$(go list -tags desktop -f '{{.ImportPath}}: {{join .Imports " "}}' . ./cmd/... ./internal/... \
		| grep -E 'wailsapp/wails|ebitengine/purego|godbus/dbus' | grep -v '^$(PKG)/internal/desktop: ' | cut -d: -f1); \
	test -z "$$bad" || { echo "only internal/desktop may import the window toolkit; these do too:"; echo "$$bad"; exit 1; }

check-desktop: build-desktop ## the window opens and signs in (Docker: Debian 13 and Ubuntu 24.04 with GTK, WebKitGTK, Xvfb), and the same binary serves where there is no GTK
	sh desktop/qa/linux.sh bin/$(APP)
	QA_BASE=ubuntu:24.04 sh desktop/qa/linux.sh bin/$(APP)

docker: ## the container image (the console; no desktop window)
	docker build --build-arg VERSION=$(VERSION) -t $(IMAGE) .

run: docker ## build the image and start it on http://localhost:8080
	docker compose up -d
