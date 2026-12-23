# Run these inside `nix-shell`.

.PHONY: build test check fmt lint update run

build:
	go build -o ezlang .

test:
	go test ./...

# Run before every commit.
check: fmt lint test

# Fails if any file isn't gofmt-formatted. Run `gofmt -w .` to fix.
fmt:
	@unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then echo "not gofmt-formatted:"; echo "$$unformatted"; exit 1; fi
	go vet ./...

lint:
	golangci-lint run

# Rewrite the expected output (.out) of every script test from the actual output.
# Review the result with `git diff` before committing.
update:
	go test . -update

run:
	go run . $(FILE)
