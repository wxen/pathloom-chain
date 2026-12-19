GO ?= go
PYTHON ?= python3
.PHONY: build test smoke check clean linux

build:
	mkdir -p bin
	$(GO) build -trimpath -buildvcs=false -o bin/pathloom ./cmd/pathloom

test:
	$(GO) test -count=1 ./...
	$(GO) vet ./...

check: test
	$(GO) mod verify
	$(GO) test -race -shuffle=on ./...

smoke: build
	./scripts/smoke.sh
	$(PYTHON) -I -B scripts/web_smoke.py

linux:
	mkdir -p bin
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -buildvcs=false -o bin/pathloom-linux-amd64 ./cmd/pathloom
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath -buildvcs=false -o bin/pathloom-linux-arm64 ./cmd/pathloom

clean:
	rm -f bin/pathloom bin/pathloom-linux-amd64 bin/pathloom-linux-arm64
