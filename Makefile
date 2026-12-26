.DEFAULT_GOAL := help

.PHONY: help dev audit web-install build-web web-dev client client-check build cover cover-html fmt lint pre-commit run test bench tidy update-deps docker-build docker-run compose-up compose-down

# Explicit paths keep the Go tooling out of web/node_modules. Some JS packages
# ship Go files of their own, and ./... would compile them.
GO_PKGS := ./cmd/... ./internal/... ./web

GOTESTSUM := go run gotest.tools/gotestsum@v1.13.0 -f testname -- $(GO_PKGS) -race -count=1
TESTFLAGS := -shuffle=on
COVERFLAGS := -covermode=atomic
GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
GOVULNCHECK := go run golang.org/x/vuln/cmd/govulncheck@v1.11.0
GOFUMPT := go run mvdan.cc/gofumpt@v0.12.0 -w

# gofumpt takes files or directories. web only has embed.go at the top level;
# excluding web/node_modules is what matters.
FMT_PATHS := ./cmd ./internal ./web/embed.go

# npm ci writes this hidden lockfile. Using it as a stamp installs SPA
# dependencies only when node_modules is missing or package files changed.
WEB_STAMP := web/node_modules/.package-lock.json

help:
	@echo "make dev"
	@echo "	setup development environment"
	@echo "make audit"
	@echo "	conduct quality checks"
	@echo "make web-install"
	@echo "	reinstall SPA dependencies (web targets install them when missing)"
	@echo "make build-web"
	@echo "	typecheck and build the SPA into web/dist"
	@echo "make web-dev"
	@echo "	run the Vite dev server (proxies /api to the Go server)"
	@echo "make client"
	@echo "	regenerate the TypeScript client from the OpenAPI document"
	@echo "make client-check"
	@echo "	verify the committed TypeScript client is current"
	@echo "make build"
	@echo "	typecheck and build the SPA, then the Go binary"
	@echo "make cover"
	@echo "	generate coverage report"
	@echo "make cover-html"
	@echo "	generate coverage HTML report"
	@echo "make fmt"
	@echo "	fix code format issues"
	@echo "make lint"
	@echo "	run lint checks"
	@echo "make pre-commit"
	@echo "	run pre-commit hooks"
	@echo "make run"
	@echo "	run the Go server (builds the SPA first if needed)"
	@echo "make test"
	@echo "	run all tests"
	@echo "make bench"
	@echo "	run all benchmarks"
	@echo "make tidy"
	@echo "	clean and tidy dependencies"
	@echo "make update-deps"
	@echo "	update dependencies"
	@echo "make docker-build"
	@echo "	build docker image"
	@echo "make docker-run"
	@echo "	run docker image in demo mode"
	@echo "make compose-up"
	@echo "	run the app and Redis with docker compose"
	@echo "make compose-down"
	@echo "	stop the compose stack"

check-pre-commit:
ifeq (, $(shell which pre-commit))
	$(error "pre-commit not in $(PATH), pre-commit (https://pre-commit.com) is required")
endif

dev: check-pre-commit
	pre-commit install

audit:
	go mod verify
	$(GOVULNCHECK) $(GO_PKGS)

$(WEB_STAMP): web/package.json web/package-lock.json
	cd web && npm ci

web-install:
	cd web && npm ci

build-web: $(WEB_STAMP)
	cd web && npm run build

web-dev: $(WEB_STAMP)
	cd web && npm run dev

client:
	go run ./cmd/genclient

client-check:
	go run ./cmd/genclient -check

# The Go build embeds web/dist, so build the SPA first.
build: build-web
	go build -o bin/server ./cmd/api

cover:
	$(GOTESTSUM) $(TESTFLAGS) $(COVERFLAGS)

cover-html:
	$(GOTESTSUM) $(TESTFLAGS) $(COVERFLAGS) -coverprofile=coverage.out
	go tool cover -html=coverage.out

fmt: $(WEB_STAMP)
	$(GOFUMPT) $(FMT_PATHS)
	cd web && npm run lint:fix

lint: $(WEB_STAMP)
	$(GOLANGCI_LINT) run $(GO_PKGS)
	cd web && npm run lint

pre-commit: check-pre-commit
	pre-commit run --all-files

run: build-web
	go run ./cmd/api

test: $(WEB_STAMP)
	$(GOTESTSUM) $(TESTFLAGS)
	cd web && npm run test -- --run

bench:
	go test -bench=. -benchmem -run=^$$ $(GO_PKGS)

tidy:
	go mod tidy -v

update-deps: tidy $(WEB_STAMP)
	go get -u $(GO_PKGS)
	cd web && npm update

docker-build:
	docker build -t zerohttp-example-fullstack .

# The image refuses to start without FULLSTACK_AUTH_JWT_SECRET/FULLSTACK_AUTH_CSRF_KEY unless FULLSTACK_SERVER_DEV_MODE=true.
# This target runs the demo with the development defaults.
docker-run:
	docker run --name zerohttp-example-fullstack -p 8080:8080 --rm -e FULLSTACK_SERVER_DEV_MODE=true zerohttp-example-fullstack

# Demo stack with Redis-backed revocation and rate limiting.
compose-up:
	docker compose up --build

compose-down:
	docker compose down
