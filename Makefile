APP_DIR ?= $(HOME)/Applications
BIN_DIR ?= $(HOME)/.local/bin
VERSION ?= 0.1.0
export GOPATH := $(CURDIR)/.cache/go
export GOCACHE := $(CURDIR)/.cache/go-build
export GOMODCACHE := $(CURDIR)/.cache/go-mod
export MACOSX_DEPLOYMENT_TARGET := 13.0
export CGO_ENABLED := 1
export CGO_CFLAGS := -mmacosx-version-min=13.0
export CGO_LDFLAGS := -mmacosx-version-min=13.0

.PHONY: all build test race fuzz check install package clean
all: build
build:
	@VERSION="$(VERSION)" ./scripts/build.sh
test:
	go test ./...
race:
	go test -race ./internal/app ./internal/watch ./internal/fountain ./internal/render ./internal/follow
fuzz:
	go test ./internal/fountain -run='^$$' -fuzz=FuzzParse -fuzztime=10s
check:
	@mkdir -p build
	@go build -o build/kof-check ./cmd/kof-check
	@./build/kof-check
install: build
	@APP_DIR="$(APP_DIR)" BIN_DIR="$(BIN_DIR)" ./scripts/install.sh
package: build
	@VERSION="$(VERSION)" ./scripts/package.sh
clean:
	rm -rf build dist
