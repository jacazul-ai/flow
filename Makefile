.DEFAULT_GOAL := help

BINARY := bin/jacazul-flow

.PHONY: build check clean fmt help skill test tidy vet

## Display this help message
help:
	@echo "Usage: make [target]"
	@echo ""
	@awk '/^[a-zA-Z0-9_-]+:/ { \
		helpMessage = match(lastLine, /^## (.*)/); \
		if (helpMessage) { \
			helpCommand = substr($$1, 1, index($$1, ":")-1); \
			helpMessage = substr(lastLine, RSTART + 3, RLENGTH); \
			printf "  %-15s %s\n", helpCommand, helpMessage; \
		} \
	} \
	{ lastLine = $$0 }' $(MAKEFILE_LIST)

## Build the standalone executable without cgo
build:
	CGO_ENABLED=0 go build -o $(BINARY) ./cmd/jacazul-flow

## Report unformatted files and go.mod drift without changing them
check:
	@files="$$(gofmt -l .)"; if [ -n "$$files" ]; then \
		echo "ERROR: files need gofmt:"; echo "$$files"; \
		echo "ACTION: Run 'make fmt'."; exit 1; fi
	go mod tidy -diff

## Remove build artifacts and test cache
clean:
	go clean -testcache
	rm -rf bin/

## Format with gofmt, then organize imports when goimports is installed
fmt:
	gofmt -w .
	@command -v goimports >/dev/null 2>&1 && goimports -w . \
		|| echo "goimports unavailable: import organization skipped"

## Render the agent skill into SKILLS/
skill:
	go run ./cmd/jacazul-flow skill --out SKILLS/jacazul-flow

## Run unit tests with race detection and no cache
test:
	go clean -testcache && go test -race -v ./...

## Add missing and remove unused modules
tidy:
	go mod tidy

## Report suspicious constructs
vet:
	go vet ./...
