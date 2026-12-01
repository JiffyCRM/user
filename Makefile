.PHONY: generate migrate test run build build-cli docker-build version

VERSION ?= $(shell cat VERSION)
LDFLAGS := -X github.com/JiffyCRM/user/internal/version.Version=$(VERSION)
DATABASE_URL ?= postgres://user:user@localhost:5435/user?sslmode=disable
IDENTITY_LINK_ADDR ?= localhost:50051

generate:
	./scripts/generate.sh

migrate:
	DATABASE_URL="$(DATABASE_URL)" go run ./cmd/migrate up

test:
	go test ./...

run:
	DATABASE_URL="$(DATABASE_URL)" IDENTITY_LINK_ADDR="$(IDENTITY_LINK_ADDR)" go run -ldflags "$(LDFLAGS)" ./cmd/server

build:
	go build -ldflags "$(LDFLAGS)" -o bin/user ./cmd/server

build-cli:
	go build -ldflags "$(LDFLAGS)" -o bin/user-cli ./cmd/cli

docker-build:
	docker build --build-arg VERSION="$(VERSION)" -t user:$(VERSION) .

version:
	@echo "$(VERSION)"