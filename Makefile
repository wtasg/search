APP_NAME := search
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_DATE ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
BUILD_DIR := build
PREFIX := /usr/local

# Go build settings
# Enable FTS5 support in SQLite
CGO_CFLAGS := -DSQLITE_ENABLE_FTS5
CGO_LDFLAGS := -lm
LDFLAGS := -s -w \
	-X github.com/wtasg/search/cmd.AppVersion=$(VERSION) \
	-X github.com/wtasg/search/cmd.GitCommit=$(COMMIT) \
	-X github.com/wtasg/search/cmd.BuildDate=$(BUILD_DATE)
GOFLAGS := -ldflags="$(LDFLAGS)"
CGO_ENABLED := 1

.PHONY: all build build-react web-build clean install uninstall package-rpm package-deb package-flatpak

all: build

build:
	@echo "Building $(APP_NAME) v$(VERSION)..."
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=$(CGO_ENABLED) CGO_CFLAGS="$(CGO_CFLAGS)" CGO_LDFLAGS="$(CGO_LDFLAGS)" go build $(GOFLAGS) -o $(BUILD_DIR)/$(APP_NAME) .

web-build:
	@echo "Building React web client..."
	cd web && ( [ -d node_modules ] || npm ci ) && npm run build

build-react: web-build
	@echo "Building $(APP_NAME) v$(VERSION) with embedded React UI..."
	@rm -rf cmd/react_dist && cp -r web/dist cmd/react_dist
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=$(CGO_ENABLED) CGO_CFLAGS="$(CGO_CFLAGS)" CGO_LDFLAGS="$(CGO_LDFLAGS)" go build -tags react_ui $(GOFLAGS) -o $(BUILD_DIR)/$(APP_NAME) .

clean:
	@echo "Cleaning build artifacts..."
	@rm -rf $(BUILD_DIR) cmd/react_dist web/dist
	@rm -f $(APP_NAME)

install: build
	@echo "Installing $(APP_NAME) to $(PREFIX)/bin..."
	@mkdir -p $(PREFIX)/bin
	@install -m 755 $(BUILD_DIR)/$(APP_NAME) $(PREFIX)/bin/$(APP_NAME)
	@echo "Installation complete!"

uninstall:
	@echo "Uninstalling $(APP_NAME) from $(PREFIX)/bin..."
	@rm -f $(PREFIX)/bin/$(APP_NAME)
	@echo "Uninstallation complete!"

# Package targets
package-rpm:
	@echo "Building RPM package..."
	@./scripts/build-rpm.sh

package-deb:
	@echo "Building DEB package..."
	@./scripts/build-deb.sh

package-flatpak:
	@echo "Building Flatpak..."
	@./scripts/build-flatpak.sh

# Development helpers
test:
	@echo "Running tests..."
	CGO_ENABLED=$(CGO_ENABLED) CGO_CFLAGS="$(CGO_CFLAGS)" CGO_LDFLAGS="$(CGO_LDFLAGS)" go test -v ./...

fmt:
	@go fmt ./...

vet:
	@go vet ./...

# Show help
help:
	@echo "$(APP_NAME) v$(VERSION) - Makefile targets:"
	@echo ""
	@echo "  build          - Build the application"
	@echo "  clean          - Remove build artifacts"
	@echo "  install        - Install to $(PREFIX)/bin"
	@echo "  uninstall      - Remove from $(PREFIX)/bin"
	@echo "  package-rpm    - Build RPM package"
	@echo "  package-deb    - Build DEB package"
	@echo "  package-flatpak- Build Flatpak"
	@echo "  test           - Run tests"
	@echo "  fmt            - Format code"
	@echo "  vet            - Run go vet"
	@echo ""
	@echo "Variables:"
	@echo "  PREFIX=$(PREFIX) - Installation prefix"
