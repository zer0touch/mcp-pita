BINARY := bin/mcp-pita
CMD := ./cmd/mcp-pita
GO ?= $(shell if [ -x /usr/local/bin/go ]; then echo /usr/local/bin/go; else command -v go; fi)
unexport GOROOT
UNAME_S := $(shell uname -s)

GHOSTTY_COMMIT := 45b9942a498931ac9cb2bc638f1e0608fce4d6a6
GHOSTTY_DIR := build/ghostty
GHOSTTY_PC := $(GHOSTTY_DIR)/zig-out/lib/pkgconfig/libghostty-vt-static.pc
SURREAL_DIR := build/surrealdb.c
SURREAL_LIB := $(SURREAL_DIR)/target/release/libsurrealdb_c.a

export CGO_ENABLED := 1
export PKG_CONFIG_PATH := $(CURDIR)/build/ghostty/zig-out/lib/pkgconfig
ifeq ($(UNAME_S),Darwin)
ifneq ($(wildcard /Library/Developer/CommandLineTools/usr/bin/clang),)
export CC := /Library/Developer/CommandLineTools/usr/bin/clang
endif
ifneq ($(wildcard /Library/Developer/CommandLineTools/SDKs/MacOSX.sdk),)
export SDKROOT := /Library/Developer/CommandLineTools/SDKs/MacOSX.sdk
endif
export CGO_LDFLAGS := -L$(CURDIR)/build/surrealdb.c/target/release -framework Security
ifeq ($(shell ld -no_warn_duplicate_libraries 2>&1 | grep -q 'unknown option' && echo no || echo yes),yes)
GO_LDFLAGS ?= -ldflags='-extldflags=-Wl,-no_warn_duplicate_libraries'
endif
else
export CGO_LDFLAGS := -L$(CURDIR)/build/surrealdb.c/target/release
GO_LDFLAGS ?=
endif

.PHONY: all build test test-race vet install clean clean-native lint native-libs native-ghostty native-surreal

all: build

native-libs: native-ghostty native-surreal

native-ghostty: $(GHOSTTY_PC)

$(GHOSTTY_PC):
	@if [ ! -d "$(GHOSTTY_DIR)/.git" ]; then \
		mkdir -p "$(GHOSTTY_DIR)"; \
		git init "$(GHOSTTY_DIR)"; \
		git -C "$(GHOSTTY_DIR)" remote add origin https://github.com/ghostty-org/ghostty.git; \
	fi
	@if [ "$$(git -C "$(GHOSTTY_DIR)" rev-parse HEAD 2>/dev/null)" != "$(GHOSTTY_COMMIT)" ]; then \
		git -C "$(GHOSTTY_DIR)" fetch --depth 1 origin "$(GHOSTTY_COMMIT)" && \
		git -C "$(GHOSTTY_DIR)" checkout FETCH_HEAD; \
	fi
	cd "$(GHOSTTY_DIR)" && zig build -Demit-lib-vt -Demit-xcframework=false -Doptimize=ReleaseFast

native-surreal: $(SURREAL_LIB)

$(SURREAL_LIB):
	@if [ ! -d "$(SURREAL_DIR)/.git" ]; then \
		mkdir -p "$(dir $(SURREAL_DIR))"; \
		git clone --depth 1 https://github.com/surrealdb/surrealdb.c.git "$(SURREAL_DIR)"; \
	fi
	cd "$(SURREAL_DIR)" && cargo build --release

build: native-libs
	@mkdir -p $(dir $(BINARY))
	$(GO) build $(GO_LDFLAGS) -o $(BINARY) $(CMD)

test: native-libs
	$(GO) test $(GO_LDFLAGS) -v ./...

test-race: native-libs
	$(GO) test $(GO_LDFLAGS) -race -v ./...

vet: native-libs
	$(GO) vet ./...

install: native-libs
	$(GO) install $(GO_LDFLAGS) $(CMD)

# clean removes Go build/test binaries; clean-native removes native C/Rust/Zig artifacts in build/.
clean:
	rm -rf bin/ dist/ coverage.out

clean-native:
	rm -rf build/

lint: vet
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run; \
	elif command -v staticcheck >/dev/null 2>&1; then \
		staticcheck ./...; \
	fi
