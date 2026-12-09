BINARY := bin/mcp-pita
CMD := ./cmd/mcp-pita

.PHONY: all build test test-race vet install clean lint

all: build

build:
	@mkdir -p $(dir $(BINARY))
	CGO_ENABLED=0 go build -o $(BINARY) $(CMD)

test:
	CGO_ENABLED=0 go test -v ./...

test-race:
	go test -race -v ./...

vet:
	go vet ./...

install:
	CGO_ENABLED=0 go install $(CMD)

clean:
	rm -rf bin/ dist/ coverage.out

lint: vet
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run; \
	elif command -v staticcheck >/dev/null 2>&1; then \
		staticcheck ./...; \
	fi
