# Thin dispatcher. Every target is a 1–3-line wrapper over a real tool;
# anything with logic lives in scripts/.

.PHONY: build build-noconsole test test-netns test-console lint vulncheck openapi proto sqlc console-api console ui dev seed reset drift tools migrate

build:
	CGO_ENABLED=0 go build -trimpath -o bin/ ./cmd/nolateral
	CGO_ENABLED=0 go build -trimpath -o bin/ ./cmd/nolateral-agent

build-noconsole:
	CGO_ENABLED=0 go build -trimpath -tags noconsole -o bin/ ./cmd/nolateral
	CGO_ENABLED=0 go build -trimpath -tags noconsole -o bin/ ./cmd/nolateral-agent

test:
	go test -race ./...
	go test -tags noconsole ./ui/

test-console:
	npm --prefix ui run test

test-netns:
	scripts/test-netns.sh

lint:
	scripts/lint-go.sh
	buf lint
	npm --prefix ui run lint

vulncheck:
	go run golang.org/x/vuln/cmd/govulncheck@v1.7.0 ./...

openapi:
	scripts/check-openapi.sh

proto:
	buf generate

sqlc:
	sqlc generate

console-api:
	npm --prefix ui run generate:api

console:
	npm --prefix ui ci --no-audit --no-fund
	npm --prefix ui run build

ui: console

dev:
	scripts/dev.sh

seed:
	go run -tags dev ./cmd/nolateral dev seed

reset:
	go run -tags dev ./cmd/nolateral dev reset

migrate:
	go run ./cmd/nolateral migrate

drift:
	scripts/check-drift.sh

tools:
	scripts/install-tools.sh
