GO ?= go
GOLANGCI_LINT ?= golangci-lint
GOHAWK ?= gohawk
GOVULNCHECK ?= govulncheck
FUZZTIME ?= 30s
# Go minimizes each new input for up to 60s by default, which would use up a short FUZZTIME.
FUZZMINIMIZETIME ?= 1s
export CGO_ENABLED ?= 0

.PHONY: fmt fmt-check lint hawk test test-race coverage vuln verify build check fuzz

fmt:
	$(GOLANGCI_LINT) fmt ./...

fmt-check:
	$(GOLANGCI_LINT) fmt --diff ./...

lint:
	$(GOLANGCI_LINT) run ./...

hawk:
	$(GOHAWK) -enable-all ./...

test:
	$(GO) test ./...

# The race detector needs cgo.
test-race:
	CGO_ENABLED=1 $(GO) test -race ./...

coverage:
	$(GO) test -coverprofile=coverage.out ./...

vuln:
	$(GOVULNCHECK) ./...

verify:
	$(GO) mod verify

build:
	$(GO) build -trimpath -o bin/ ./cmd/mailnook

check: fmt-check lint hawk verify test vuln

# go test fuzzes one target at a time, so each target runs on its own for FUZZTIME.
fuzz:
	@set -e; for pkg in $$($(GO) list ./...); do \
		for target in $$($(GO) test -list '^Fuzz' $$pkg | grep '^Fuzz' || true); do \
			echo "$$pkg $$target"; \
			$(GO) test $$pkg -run '^$$' -fuzz "^$$target$$" -fuzztime $(FUZZTIME) -fuzzminimizetime $(FUZZMINIMIZETIME); \
		done; \
	done
