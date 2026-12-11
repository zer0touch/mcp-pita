BINARY := bin/mcp-pita
CMD := ./cmd/mcp-pita
GO ?= $(shell if [ -x /usr/local/bin/go ]; then echo /usr/local/bin/go; else command -v go; fi)
ZIG ?= $(shell if command -v zig >/dev/null 2>&1; then command -v zig; elif [ -x $(HOME)/.local/bin/zig ]; then echo $(HOME)/.local/bin/zig; else echo zig; fi)
CARGO ?= $(shell if command -v cargo >/dev/null 2>&1; then command -v cargo; elif [ -x $(HOME)/.cargo/bin/cargo ]; then echo $(HOME)/.cargo/bin/cargo; else echo cargo; fi)
RUSTUP ?= $(shell if command -v rustup >/dev/null 2>&1; then command -v rustup; elif [ -x $(HOME)/.cargo/bin/rustup ]; then echo $(HOME)/.cargo/bin/rustup; else echo rustup; fi)
unexport GOROOT
UNAME_S := $(shell uname -s)

GHOSTTY_COMMIT := 45b9942a498931ac9cb2bc638f1e0608fce4d6a6
GHOSTTY_DIR := build/ghostty
GHOSTTY_PC := $(GHOSTTY_DIR)/zig-out/lib/pkgconfig/libghostty-vt-static.pc
GHOSTTY_ARM64_DIR := build/ghostty-darwin-arm64
GHOSTTY_ARM64_PC := $(GHOSTTY_ARM64_DIR)/lib/pkgconfig/libghostty-vt-static.pc
GHOSTTY_AMD64_DIR := build/ghostty-darwin-amd64
GHOSTTY_AMD64_PC := $(GHOSTTY_AMD64_DIR)/lib/pkgconfig/libghostty-vt-static.pc

SURREAL_DIR := build/surrealdb.c
SURREAL_CARGO_HOST_LIB := $(SURREAL_DIR)/target/release/libsurrealdb_c.a
SURREAL_CARGO_ARM64_LIB := $(SURREAL_DIR)/target/aarch64-apple-darwin/release/libsurrealdb_c.a
SURREAL_CARGO_AMD64_LIB := $(SURREAL_DIR)/target/x86_64-apple-darwin/release/libsurrealdb_c.a
SURREAL_STATIC_HOST_DIR := build/surreal-static/host
SURREAL_STATIC_ARM64_DIR := build/surreal-static/darwin-arm64
SURREAL_STATIC_AMD64_DIR := build/surreal-static/darwin-amd64
SURREAL_LIB := $(SURREAL_STATIC_HOST_DIR)/libsurrealdb_c.a
SURREAL_ARM64_LIB := $(SURREAL_STATIC_ARM64_DIR)/libsurrealdb_c.a
SURREAL_AMD64_LIB := $(SURREAL_STATIC_AMD64_DIR)/libsurrealdb_c.a

export CGO_ENABLED := 1
export PKG_CONFIG_PATH := $(CURDIR)/build/ghostty/zig-out/lib/pkgconfig
ifeq ($(UNAME_S),Darwin)
ifneq ($(wildcard /Library/Developer/CommandLineTools/usr/bin/clang),)
APPLE_CC := /Library/Developer/CommandLineTools/usr/bin/clang
APPLE_CXX := /Library/Developer/CommandLineTools/usr/bin/clang++
export CC := $(APPLE_CC)
else
APPLE_CC := clang
APPLE_CXX := clang++
endif
ifneq ($(wildcard /Library/Developer/CommandLineTools/SDKs/MacOSX.sdk),)
export SDKROOT := /Library/Developer/CommandLineTools/SDKs/MacOSX.sdk
endif
DARWIN_SURREAL_LIBS := -framework Security -framework SystemConfiguration -framework IOKit -lobjc
export CGO_LDFLAGS := -L$(CURDIR)/$(SURREAL_STATIC_HOST_DIR) $(DARWIN_SURREAL_LIBS)
ifeq ($(shell ld -no_warn_duplicate_libraries 2>&1 | grep -q 'unknown option' && echo no || echo yes),yes)
GO_LDFLAGS ?= -ldflags='-extldflags=-Wl,-no_warn_duplicate_libraries'
endif
else
export CGO_LDFLAGS := -L$(CURDIR)/$(SURREAL_STATIC_HOST_DIR)
GO_LDFLAGS ?=
endif

.PHONY: all build test test-race vet install clean clean-native lint \
	native-libs native-ghostty native-surreal ghostty-src surreal-src \
	native-ghostty-darwin-arm64 native-surreal-darwin-arm64 \
	native-ghostty-darwin-amd64 native-surreal-darwin-amd64 \
	build-darwin-arm64 build-darwin-amd64 build-darwin-universal

all: build

ghostty-src:
	@if [ ! -d "$(GHOSTTY_DIR)/.git" ]; then \
		mkdir -p "$(GHOSTTY_DIR)"; \
		git init "$(GHOSTTY_DIR)"; \
		git -C "$(GHOSTTY_DIR)" remote add origin https://github.com/ghostty-org/ghostty.git; \
	fi
	@if [ "$$(git -C "$(GHOSTTY_DIR)" rev-parse HEAD 2>/dev/null)" != "$(GHOSTTY_COMMIT)" ]; then \
		git -C "$(GHOSTTY_DIR)" fetch --depth 1 origin "$(GHOSTTY_COMMIT)" && \
		git -C "$(GHOSTTY_DIR)" checkout FETCH_HEAD; \
	fi

surreal-src:
	@if [ ! -d "$(SURREAL_DIR)/.git" ]; then \
		mkdir -p "$(dir $(SURREAL_DIR))"; \
		git clone --depth 1 https://github.com/surrealdb/surrealdb.c.git "$(SURREAL_DIR)"; \
	fi

native-libs: native-ghostty native-surreal

native-ghostty: $(GHOSTTY_PC)

$(GHOSTTY_PC): ghostty-src
	cd "$(GHOSTTY_DIR)" && "$(ZIG)" build -Demit-lib-vt -Demit-xcframework=false -Doptimize=ReleaseFast

native-surreal: $(SURREAL_LIB)

$(SURREAL_CARGO_HOST_LIB): surreal-src
	cd "$(SURREAL_DIR)" && "$(CARGO)" build --release

$(SURREAL_LIB): $(SURREAL_CARGO_HOST_LIB)
	@mkdir -p "$(SURREAL_STATIC_HOST_DIR)"
	cp -f "$(SURREAL_CARGO_HOST_LIB)" "$(SURREAL_LIB)"

native-ghostty-darwin-arm64: $(GHOSTTY_ARM64_PC)

$(GHOSTTY_ARM64_PC): ghostty-src
	cd "$(GHOSTTY_DIR)" && "$(ZIG)" build -Demit-lib-vt -Demit-xcframework=false -Doptimize=ReleaseFast -Dtarget=aarch64-macos --prefix "$(CURDIR)/$(GHOSTTY_ARM64_DIR)"

native-ghostty-darwin-amd64: $(GHOSTTY_AMD64_PC)

$(GHOSTTY_AMD64_PC): ghostty-src
	cd "$(GHOSTTY_DIR)" && "$(ZIG)" build -Demit-lib-vt -Demit-xcframework=false -Doptimize=ReleaseFast -Dtarget=x86_64-macos --prefix "$(CURDIR)/$(GHOSTTY_AMD64_DIR)"

native-surreal-darwin-arm64: $(SURREAL_ARM64_LIB)

$(SURREAL_CARGO_ARM64_LIB): surreal-src
	@"$(RUSTUP)" target list --installed | grep -qx aarch64-apple-darwin || "$(RUSTUP)" target add aarch64-apple-darwin
	cd "$(SURREAL_DIR)" && \
	CC_aarch64_apple_darwin="$(APPLE_CC)" \
	CXX_aarch64_apple_darwin="$(APPLE_CXX)" \
	CFLAGS_aarch64_apple_darwin="-arch arm64" \
	CXXFLAGS_aarch64_apple_darwin="-arch arm64" \
	CMAKE_OSX_ARCHITECTURES="arm64" \
	"$(CARGO)" build --release --target aarch64-apple-darwin

$(SURREAL_ARM64_LIB): $(SURREAL_CARGO_ARM64_LIB)
	@mkdir -p "$(SURREAL_STATIC_ARM64_DIR)"
	cp -f "$(SURREAL_CARGO_ARM64_LIB)" "$(SURREAL_ARM64_LIB)"

native-surreal-darwin-amd64: $(SURREAL_AMD64_LIB)

$(SURREAL_CARGO_AMD64_LIB): surreal-src
	@"$(RUSTUP)" target list --installed | grep -qx x86_64-apple-darwin || "$(RUSTUP)" target add x86_64-apple-darwin
	cd "$(SURREAL_DIR)" && \
	CC_x86_64_apple_darwin="$(APPLE_CC)" \
	CXX_x86_64_apple_darwin="$(APPLE_CXX)" \
	CFLAGS_x86_64_apple_darwin="-arch x86_64" \
	CXXFLAGS_x86_64_apple_darwin="-arch x86_64" \
	CMAKE_OSX_ARCHITECTURES="x86_64" \
	"$(CARGO)" build --release --target x86_64-apple-darwin

$(SURREAL_AMD64_LIB): $(SURREAL_CARGO_AMD64_LIB)
	@mkdir -p "$(SURREAL_STATIC_AMD64_DIR)"
	cp -f "$(SURREAL_CARGO_AMD64_LIB)" "$(SURREAL_AMD64_LIB)"

build: native-libs
	@mkdir -p $(dir $(BINARY))
	rm -f $(BINARY)
	$(GO) build $(GO_LDFLAGS) -o $(BINARY) $(CMD)
ifeq ($(UNAME_S),Darwin)
	@if command -v codesign >/dev/null 2>&1; then codesign --force --sign - --identifier com.zer0touch.mcp-pita $(BINARY); fi
endif

build-darwin-arm64: native-ghostty-darwin-arm64 native-surreal-darwin-arm64
	@mkdir -p bin
	rm -f bin/mcp-pita-darwin-arm64
	GOOS=darwin GOARCH=arm64 \
	CC="$(APPLE_CC) -arch arm64" \
	CXX="$(APPLE_CXX) -arch arm64" \
	PKG_CONFIG_PATH="$(CURDIR)/$(GHOSTTY_ARM64_DIR)/lib/pkgconfig" \
	CGO_LDFLAGS="-L$(CURDIR)/$(SURREAL_STATIC_ARM64_DIR) $(DARWIN_SURREAL_LIBS)" \
	$(GO) build $(GO_LDFLAGS) -o bin/mcp-pita-darwin-arm64 $(CMD)
	@if command -v codesign >/dev/null 2>&1; then codesign --force --sign - --identifier com.zer0touch.mcp-pita bin/mcp-pita-darwin-arm64; fi

build-darwin-amd64: native-ghostty-darwin-amd64 native-surreal-darwin-amd64
	@mkdir -p bin
	rm -f bin/mcp-pita-darwin-amd64
	GOOS=darwin GOARCH=amd64 \
	CC="$(APPLE_CC) -arch x86_64" \
	CXX="$(APPLE_CXX) -arch x86_64" \
	PKG_CONFIG_PATH="$(CURDIR)/$(GHOSTTY_AMD64_DIR)/lib/pkgconfig" \
	CGO_LDFLAGS="-L$(CURDIR)/$(SURREAL_STATIC_AMD64_DIR) $(DARWIN_SURREAL_LIBS)" \
	$(GO) build $(GO_LDFLAGS) -o bin/mcp-pita-darwin-amd64 $(CMD)
	@if command -v codesign >/dev/null 2>&1; then codesign --force --sign - --identifier com.zer0touch.mcp-pita bin/mcp-pita-darwin-amd64; fi

build-darwin-universal: build-darwin-arm64 build-darwin-amd64
	rm -f bin/mcp-pita-darwin-universal
	lipo -create -output bin/mcp-pita-darwin-universal bin/mcp-pita-darwin-arm64 bin/mcp-pita-darwin-amd64
	@if command -v codesign >/dev/null 2>&1; then codesign --force --sign - --identifier com.zer0touch.mcp-pita bin/mcp-pita-darwin-universal; fi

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
