GO ?= go
PYTHON ?= python3
NODE ?= node
.PHONY: build test check release

build:
	mkdir -p bin
	$(GO) build -trimpath -buildvcs=false -o bin/pathloom-ipv4 ./cmd/pathloom-ipv4

test: build
	$(GO) test -buildvcs=false -count=1 -cover ./...
	$(GO) vet ./...
	$(PYTHON) -IBS tests/controller_test.py
	$(NODE) --test tests/sdk.test.mjs
	bash -n sync-peers.sh
	sh -n tests/check-linux.sh
	bash -n tests/controller-linux.sh
	bash -n tests/traffic-linux.sh

check: test
	$(GO) test -buildvcs=false -race -shuffle=on ./...

release: check
	$(PYTHON) -IBS package.py
