.PHONY: download build format test vet validate run-server run-client run-showcase run-bot run-test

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

run-showcase:
	@go run ./cmd/showcase $(SHOWCASE_ARGS)

run-bot:
	@go run ./cmd/bot $(BOT_ARGS)

run-test: test
