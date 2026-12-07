# reqfire — build, test and package.
APP     := reqfire
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/jniltinho/reqfire/internal/server.Version=$(VERSION)
IMAGE   ?= ghcr.io/jniltinho/reqfire:latest
DATA    ?= data-local/data

.PHONY: help deps frontend build build-prod dist dist-docker-dados archives test check docker run

help: ## this list
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-12s %s\n", $$1, $$2}'

deps: ## Go modules and the frontend's packages
	go mod download
	cd frontend && npm ci --no-audit --no-fund

frontend: ## build the console into web/dist (embedded in the binary)
	cd frontend && npx vp build

build: ## bin/reqfire for this machine (uses the web/dist already built)
	CGO_ENABLED=0 go build -ldflags "-X github.com/jniltinho/reqfire/internal/server.Version=$(VERSION)" -o bin/$(APP) .

build-prod: frontend ## the release binary: console embedded, stripped, reproducible paths
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(APP) .

dist: ## release archives (Linux amd64/arm64, Windows amd64) in dist/, built inside Docker (no Go or Node needed here)
	docker build -f Dockerfile.build --build-arg VERSION=$(VERSION) --output dist .

dist-docker-dados: ## private Docker package: the image saved, the local database and key in data/, compose and subir.sh, in data-local/dist/ (never publish)
	bash scripts/dist-docker-data.sh $(VERSION) $(DATA) data-local/dist

archives: ## the same archives with the local Go, from an already built web/dist (what Dockerfile.build runs)
	mkdir -p dist
	for arch in amd64 arm64; do \
		CGO_ENABLED=0 GOOS=linux GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" -o dist/$(APP) . && \
		tar -czf dist/$(APP)_$(VERSION:v%=%)_linux_$$arch.tar.gz -C dist $(APP) -C .. README.md README.pt-BR.md || exit 1; \
		rm -f dist/$(APP); \
	done
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/$(APP).exe .
	cd dist && cp ../README.md ../README.pt-BR.md . && zip -q $(APP)_$(VERSION:v%=%)_windows_amd64.zip $(APP).exe README.md README.pt-BR.md && rm -f $(APP).exe README.md README.pt-BR.md
	cd dist && sha256sum *.tar.gz *.zip > checksums.txt

test: ## Go unit tests
	go test ./...

check: ## what CI checks: format, vet, frontend lint/format, tests
	@test -z "$$(gofmt -l cmd internal main.go web)" || { gofmt -l cmd internal main.go web; echo "gofmt: files above need formatting"; exit 1; }
	go vet ./...
	cd frontend && npx vp check
	$(MAKE) test

docker: ## the all-in-one image (console + worker + Redis)
	docker build --build-arg VERSION=$(VERSION) -t $(IMAGE) .

run: docker ## build the image and start it on http://localhost:8080
	docker compose up -d
