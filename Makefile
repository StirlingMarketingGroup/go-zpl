.PHONY: all test lint fmt vet build clean coverage test-coverage patch-coverage patch-coverage-check fuzz help setup hooks wasm site site-dev

# Default target
all: lint test build

# Run all tests
test:
	go test -v -race ./...

# The packages whose lines must be covered: all but the commands, whose main
# functions no test can run, and the examples.
COVER_PKGS = $$(go list ./... | grep -v -e /cmd/ -e /examples/)

# Run tests and write coverage.out. CI runs this.
test-coverage:
	go test -v -race -coverprofile=coverage.out -covermode=atomic $(COVER_PKGS)

# Run tests with coverage report
coverage: test-coverage
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report generated: coverage.html"

# The commit a change is compared with: where the branch left master.
BASE ?= $(shell git merge-base origin/master HEAD)

# Check that every Go line changed since BASE is covered by a test
patch-coverage: test-coverage patch-coverage-check

# The same check, on a coverage.out that is already there. CI runs this after its tests.
# The diff options keep a person's own git settings out of the diff's shape.
patch-coverage-check:
	@test -n "$(BASE)" || { echo "BASE is empty: fetch origin/master, or pass BASE=<commit>" >&2; exit 1; }
	git diff -U0 --inter-hunk-context=0 --no-color --no-ext-diff --src-prefix=a/ --dst-prefix=b/ "$(BASE)" -- '*.go' > patch.diff
	PATCH_PROFILE="$(CURDIR)/coverage.out" PATCH_DIFF="$(CURDIR)/patch.diff" PATCH_MODULE="$$(go list -m)" \
		go test ./internal/patchcover -run '^TestPatchIsCovered$$' -count=1

# Run linter
lint:
	golangci-lint run

# Format code
fmt:
	gofmt -s -w .
	goimports -w -local github.com/StirlingMarketingGroup/go-zpl .

# Run go vet
vet:
	go vet ./...

# Build the package
build:
	go build -v ./...

# How long each fuzz test fuzzes.
FUZZTIME ?= 30s

# Fuzz every fuzz test of every package. CI runs this.
# Each fuzz test gets its own go test call, because go test takes -fuzz for
# one fuzz test in one package. -run '^$' leaves out the package's other
# tests, which "make test" runs. The first fuzz test that fails stops the
# run, and go test saves the input it found in the package's
# testdata/fuzz/<test>/.
# -fuzzminimizetime 1s: go test tries to shrink each input it finds that
# reaches new code, not only one that fails, and a run that starts from the
# seeds finds hundreds. This is the time it may spend on one of them. Go's
# own limit is 60 seconds, and with it a 30 second run spends its time
# shrinking. The same limit holds for a failing input, so a saved one can be
# far longer than it needs to be: AGENTS.md says how to shrink it.
# Each list goes through a variable, so that set -e stops the run when the
# go command that makes it fails: in a for list, that failure is lost.
fuzz:
	@set -e; \
	fuzzed=; \
	pkgs=$$(go list ./...); \
	for pkg in $$pkgs; do \
		names=$$(go test -list '^Fuzz' "$$pkg"); \
		for name in $$(echo "$$names" | grep '^Fuzz'); do \
			echo "Fuzzing $$name in $$pkg for $(FUZZTIME)"; \
			go test -run '^$$' -fuzz "^$${name}$$" -fuzztime $(FUZZTIME) -fuzzminimizetime 1s "$$pkg"; \
			fuzzed=yes; \
		done; \
	done; \
	test -n "$$fuzzed" || { echo "make fuzz: found no fuzz test" >&2; exit 1; }

# Clean build artifacts
clean:
	rm -f coverage.out coverage.html patch.diff
	go clean -testcache

# Install development tools
tools:
	go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	go install golang.org/x/tools/cmd/goimports@latest

# Install git hooks
hooks:
	git config core.hooksPath .githooks
	@echo "Git hooks installed from .githooks/"

# Full development setup (tools + hooks)
setup: tools hooks
	@echo "Development environment ready!"

# Run example
example:
	go run ./examples/...

# Benchmark tests
bench:
	go test -bench=. -benchmem ./...

# Generate documentation
docs:
	@echo "View documentation at: https://pkg.go.dev/github.com/StirlingMarketingGroup/go-zpl"
	go doc -all .

# Build WebAssembly for the site
wasm:
	cd site/assets/go && GOOS=js GOARCH=wasm go build -o ../../static/lib.wasm .

node_modules: package.json package-lock.json
	npm ci
	touch node_modules

# Build the Hugo site
site: wasm node_modules
	cd site && hugo --minify

# Run Hugo dev server
site-dev: node_modules
	cd site && hugo server --bind 0.0.0.0

# Run full dev environment (requires npm install first)
dev:
	npm run dev

help:
	@echo "Available targets:"
	@echo "  all       - Run lint, test, and build (default)"
	@echo "  test      - Run all tests with race detection"
	@echo "  coverage  - Run tests with coverage report"
	@echo "  test-coverage  - Run tests and write coverage.out"
	@echo "  patch-coverage - Check that every changed Go line is covered by a test"
	@echo "  lint      - Run golangci-lint"
	@echo "  fmt       - Format code with gofmt and goimports"
	@echo "  vet       - Run go vet"
	@echo "  build     - Build the package"
	@echo "  fuzz      - Fuzz each fuzz test for FUZZTIME (30s)"
	@echo "  clean     - Clean build artifacts"
	@echo "  tools     - Install development tools"
	@echo "  hooks     - Install git pre-commit hooks"
	@echo "  setup     - Full dev setup (tools + hooks)"
	@echo "  bench     - Run benchmarks"
	@echo "  docs      - View package documentation"
	@echo "  wasm      - Build WebAssembly for the site"
	@echo "  site      - Build the Hugo site (includes wasm)"
	@echo "  site-dev  - Run Hugo dev server"
	@echo "  dev       - Run full dev environment (Hugo + wasm watch)"
	@echo "  help      - Show this help message"
