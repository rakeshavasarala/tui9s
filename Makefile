.PHONY: test lint vet forbid

GO ?= go

test:
	$(GO) test -race ./...

vet:
	$(GO) vet ./...

forbid:
	bash scripts/forbid-imports.sh

lint: vet forbid
	golangci-lint run ./...
	$(GO) build -o bin/safetylint ./cmd/safetylint
	$(GO) vet -vettool=$(PWD)/bin/safetylint ./resource
