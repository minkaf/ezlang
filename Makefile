# Run these inside `nix-shell`.

.PHONY: build runtimes test check fmt lint update run

build:
	go build -o ezlang .

# ezlang for every OS, so `ezlang build --for windows` (and mac, linux) works
# from here. CGO_ENABLED=0: no C compiler is needed for any of them.
runtimes:
	mkdir -p runtimes
	CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -o runtimes/ezlang-linux-amd64 .
	CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -o runtimes/ezlang-linux-arm64 .
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o runtimes/ezlang-windows-amd64.exe .
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -o runtimes/ezlang-windows-arm64.exe .
	CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -o runtimes/ezlang-mac-amd64 .
	CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -o runtimes/ezlang-mac-arm64 .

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
