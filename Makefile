.PHONY: download build format test vet validate run-server run-client run-two-clients run-showcase run-bot run-test

SERVER_ARGS ?=
CLIENT_ARGS ?=
SHOWCASE_ARGS ?=
BOT_ARGS ?=

download:
	@go mod download

build:
	@go build ./cmd/server ./cmd/client ./cmd/showcase ./cmd/bot

format:
	@gofmt -w cmd internal

test:
	@go test ./...

vet:
	@go vet ./...

validate: format test vet build

run-server:
	@go run ./cmd/server $(SERVER_ARGS)

run-client:
	@go run ./cmd/client $(CLIENT_ARGS)

run-two-clients:
	@go build -o /tmp/spaceminer-client ./cmd/client
	@trap 'kill $$first $$second 2>/dev/null || true' INT TERM EXIT; \
		/tmp/spaceminer-client -identity local-player-1 -window-width 640 -window-height 720 -window-x 0 -window-y 0 $(CLIENT_ARGS) & first=$$!; \
		/tmp/spaceminer-client -identity local-player-2 -window-width 640 -window-height 720 -window-x 640 -window-y 0 $(CLIENT_ARGS) & second=$$!; \
		wait $$first $$second

run-showcase:
	@go run ./cmd/showcase $(SHOWCASE_ARGS)

run-bot:
	@go run ./cmd/bot $(BOT_ARGS)

run-test: test
