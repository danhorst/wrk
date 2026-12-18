.PHONY: build test integration

build:
	go build -o wrk ./cmd/wrk

test: build
	go test ./...
	go vet ./...
	bats tests
	ruby tests/workspaces_test.rb

integration: test
	ruby tests/beads_integration.rb
