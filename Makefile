.PHONY: run test lint image

DATA ?= .data

run: ## The app is read from disk, so a reload shows changes to it
	mkdir -p $(DATA)
	APP_DIR=web/app DATA_DIR=$(DATA) go run ./cmd/vesta

test:
	go test -race ./...
	for f in web/app/*.js; do node --check "$$f" || exit 1; done
	node --test web/test/*.test.js
	sh .github/scripts/next-version.test.sh

lint:
	golangci-lint run

image:
	docker build -t vesta:dev .
