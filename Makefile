# Developer entry points. Every target is also runnable as the plain command
# shown, so make is optional (it is not installed by default on Windows).
GO ?= go
ifeq ($(OS),Windows_NT)
EXE := .exe
endif
AF := $(CURDIR)/bin/af$(EXE)

GOVULNCHECK_VERSION := v1.10.0
OSV_SCANNER_VERSION := v2.7.1
GITLEAKS_VERSION    := v8.30.1
ACTIONLINT_VERSION  := v1.7.12
LICENCES := Apache-2.0,MIT,BSD-2-Clause,BSD-3-Clause,ISC,MPL-2.0

.PHONY: all build test fmt vet lint validate check scan clean

all: check

build:
	$(GO) build -trimpath -o $(AF) ./packages/cli/af

test:
	$(GO) test -count=1 ./...

fmt:
	gofmt -w .

vet:
	$(GO) vet ./...

lint: vet
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed:"; gofmt -l .; exit 1)
	$(GO) run github.com/rhysd/actionlint/cmd/actionlint@$(ACTIONLINT_VERSION)

validate: build
	$(AF) validate
	$(AF) skills verify

check: lint test validate

scan:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...
	$(GO) run github.com/google/osv-scanner/v2/cmd/osv-scanner@$(OSV_SCANNER_VERSION) scan source --recursive --licenses="$(LICENCES)" .
	$(GO) run github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION) git --redact --no-banner .

clean:
	rm -rf bin
