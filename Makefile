.PHONY: download build format test vet validate run-server run-client run-two-clients run-two-clients-macos run-showcase run-html-ui run-sim run-bot load-test performance-gate release-server release-smoke run-test

SERVER_ARGS ?=
CLIENT_ARGS ?=
CLIENT_ASSETS ?= ./assets
SHOWCASE_ARGS ?= -assets ./assets
HTML_UI_ARGS ?=
BOT_ARGS ?=
LOAD_LISTEN ?= 127.0.0.1:18080
LOAD_METRICS_LISTEN ?= 127.0.0.1:18081
LOAD_ARGS ?=

download:
	@go mod download

build:
	@go build ./cmd/server ./cmd/client ./cmd/showcase ./cmd/sim ./cmd/bot ./cmd/clientbench

format:
	@gofmt -w cmd internal

test:
	@go test ./...
	@scripts/test-macos-dev-clients.sh

vet:
	@go vet ./...

validate: format test vet build

run-server:
	@go run ./cmd/server $(SERVER_ARGS)

run-client:
	@go run ./cmd/client -assets $(CLIENT_ASSETS) $(CLIENT_ARGS)

run-two-clients:
	@go build -o /tmp/spaceminer-client ./cmd/client
	@trap 'kill $$first $$second 2>/dev/null || true' INT TERM EXIT; \
		/tmp/spaceminer-client -assets $(CLIENT_ASSETS) -identity local-player-1 -window-width 640 -window-height 720 -window-x 0 -window-y 0 $(CLIENT_ARGS) & first=$$!; \
		/tmp/spaceminer-client -assets $(CLIENT_ASSETS) -identity local-player-2 -window-width 640 -window-height 720 -window-x 640 -window-y 0 $(CLIENT_ARGS) & second=$$!; \
		wait $$first $$second

run-two-clients-macos:
	@scripts/run-macos-dev-clients.sh $(CLIENT_ARGS)

run-showcase:
	@go run ./cmd/showcase $(SHOWCASE_ARGS)

run-html-ui:
	@go run ./cmd/htmluiprototype $(HTML_UI_ARGS)

run-sim:
	@go run ./cmd/sim $(SIM_ARGS)

run-bot:
	@go run ./cmd/bot $(BOT_ARGS)

load-test:
	@go build -o /tmp/spaceminer-load-server ./cmd/server
	@go build -o /tmp/spaceminer-load-bot ./cmd/bot
	@trap 'kill $$server_pid 2>/dev/null || true; wait $$server_pid 2>/dev/null || true' INT TERM EXIT; \
		/tmp/spaceminer-load-server -listen $(LOAD_LISTEN) -metrics-listen $(LOAD_METRICS_LISTEN) 1>&2 & server_pid=$$!; \
		/tmp/spaceminer-load-bot -server ws://$(LOAD_LISTEN) -metrics http://$(LOAD_METRICS_LISTEN)/debug/load-metrics $(LOAD_ARGS)

performance-gate:
	@scripts/run-performance-gate.sh

release-server:
	@scripts/build-linux-server.sh
	@scripts/verify-release.sh linux-server dist/linux-server

release-smoke:
	@scripts/run-release-smoke.sh

run-test: test
