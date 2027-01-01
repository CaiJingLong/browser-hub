.PHONY: build test check mcp
build:
	go build -trimpath -o bin/bh ./cmd/bh
mcp:
	go -C mcp build -trimpath -o ../bin/bh-mcp ./cmd/bh-mcp
test:
	go test -race ./...
check: build
	go vet ./...
	go test -race ./...
