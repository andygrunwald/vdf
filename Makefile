.DEFAULT_GOAL := help

# renovate: datasource=github-releases depName=dominikh/go-tools
STATICCHECK_VERSION := 2026.2.2

.PHONY: help
help: ## Outputs the help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-30s\033[0m %s\n", $$1, $$2}'

.PHONY: staticcheck
staticcheck: ## Runs static code analyzer staticcheck
	go install honnef.co/go/tools/cmd/staticcheck@$(STATICCHECK_VERSION)
	staticcheck ./...

.PHONY: vet
vet: ## Runs go vet
	go vet ./...

.PHONY: test
test: ## Runs all unit tests
	go test -v -race ./...

.PHONY: test-coverage
test-coverage: ## Runs all unit tests + gathers code coverage
	go test -v -race -coverprofile coverage.txt ./...

.PHONY: test-coverage-html
test-coverage-html: test-coverage ## Runs all unit tests + gathers code coverage + displays them in your default browser
	go tool cover -html=coverage.txt

# Total time budget for `make fuzz` in minutes, split evenly across all fuzz tests.
FUZZ_MINUTES ?= 3

.PHONY: fuzz
fuzz: ## Runs all fuzz tests for FUZZ_MINUTES minutes in total (default: 3) and stores new corpus entries in testdata/fuzz
	@targets=$$(go test -list '^Fuzz' . | grep '^Fuzz'); \
	count=$$(echo "$$targets" | wc -l | tr -d ' '); \
	seconds=$$(( $(FUZZ_MINUTES) * 60 / count )); \
	[ "$$seconds" -gt 0 ] || seconds=1; \
	cache="$$(go env GOCACHE)/fuzz/$$(go list -m)"; \
	for t in $$targets; do \
		echo "==> Fuzzing $$t for $${seconds}s"; \
		go test -run='^$$' -fuzz="^$${t}$$" -fuzztime="$${seconds}s" . || exit 1; \
		if [ -d "$$cache/$$t" ]; then \
			mkdir -p "testdata/fuzz/$$t"; \
			cp -n "$$cache/$$t"/* "testdata/fuzz/$$t/" 2>/dev/null || true; \
		fi; \
	done; \
	echo "==> Done. Commit new files in testdata/fuzz to keep them in the corpus."

.PHONY: clean-fuzzing
clean-fuzzing: ## Cleans up the go test + fuzzing cache
	go clean -cache -testcache -fuzzcache