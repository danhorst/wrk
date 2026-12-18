.PHONY: build test integration integration-aoe

build:
	go build -o wrk ./cmd/wrk

test: build
	go test ./...
	go vet ./...
	bats tests
	ruby tests/workspaces_test.rb
	ruby tests/harness_test.rb

integration: test
	ruby tests/beads_integration.rb

integration-aoe: build
	ruby tests/aoe_integration.rb
