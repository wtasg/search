#!/bin/bash

# Universal installer for search
# Works on most Linux distributions
set -e

APP_NAME="search"
VERSION="1.0.0"
REPO_URL="https://github.com/wtasg/search"

# Default installation prefix
PREFIX="${PREFIX:-$HOME/.local}"
BINDIR="$PREFIX/bin"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

print_info() { echo -e "${GREEN}[INFO]${NC} $1"; }
print_warn() { echo -e "${YELLOW}[WARN]${NC} $1"; }
print_error() { echo -e "${RED}[ERROR]${NC} $1"; }

usage() {
    echo "Usage: $0 [OPTIONS]"
    echo ""
    echo "Install $APP_NAME v$VERSION"
    echo ""
    echo "Options:"
    echo "  --prefix=PATH    Installation prefix (default: ~/.local)"
    echo "  --system         Install system-wide to /usr/local (requires sudo)"
    echo "  --uninstall      Remove the application"
    echo "  --help           Show this help message"
    echo ""
    echo "Examples:"
    echo "  $0                        # Install to ~/.local/bin"
    echo "  $0 --system               # Install to /usr/local/bin"
    echo "  $0 --prefix=/opt/search   # Install to /opt/search/bin"
}

# Parse arguments
UNINSTALL=false
SYSTEM_INSTALL=false

for arg in "$@"; do
    case $arg in
        --prefix=*)
            PREFIX="${arg#*=}"
            BINDIR="$PREFIX/bin"
            ;;
        --system)
            SYSTEM_INSTALL=true
            PREFIX="/usr/local"
            BINDIR="$PREFIX/bin"
            ;;
        --uninstall)
            UNINSTALL=true
            ;;
        --help)
            usage
            exit 0
            ;;
        *)
            print_error "Unknown option: $arg"
            usage
            exit 1
            ;;
    esac
done

# Uninstall
if [ "$UNINSTALL" = true ]; then
    print_info "Uninstalling $APP_NAME..."

    if [ "$SYSTEM_INSTALL" = true ]; then
        sudo rm -f "$BINDIR/$APP_NAME"
    else
        rm -f "$BINDIR/$APP_NAME"
    fi

    print_info "Uninstall complete!"
    exit 0
fi

# Check if we need sudo for system install
SUDO=""
if [ "$SYSTEM_INSTALL" = true ]; then
    if [ "$EUID" -ne 0 ]; then
        SUDO="sudo"
        print_info "System install requires sudo privileges"
    fi
fi

# Determine installation method
install_from_source() {
    print_info "Building from source..."

    # Check for Go
    if ! command -v go &> /dev/null; then
        print_error "Go is required to build from source"
        print_info "Install Go from: https://go.dev/dl/"
        exit 1
    fi

    # Create temp directory
    TMPDIR=$(mktemp -d)
    trap "rm -rf $TMPDIR" EXIT

    # Check if we're in the source directory
    if [ -f "main.go" ] && [ -f "go.mod" ]; then
        print_info "Building from local source..."
    else
        print_info "Cloning repository..."
        git clone --depth 1 "$REPO_URL" "$TMPDIR/src"
        cd "$TMPDIR/src"
    fi
    BUILD_VERSION="$(git describe --tags --always --dirty 2>/dev/null || echo "$VERSION")"
    COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
    BUILD_DATE="$(date -u +"%Y-%m-%dT%H:%M:%SZ")"
    LDFLAGS="-s -w -X github.com/wtasg/search/cmd.AppVersion=$BUILD_VERSION -X github.com/wtasg/search/cmd.GitCommit=$COMMIT -X github.com/wtasg/search/cmd.BuildDate=$BUILD_DATE"
    CGO_ENABLED=1 CGO_CFLAGS="-DSQLITE_ENABLE_FTS5" CGO_LDFLAGS="-lm" go build -ldflags="$LDFLAGS" -o "$TMPDIR/$APP_NAME" .

    # Install binary
    print_info "Installing to $BINDIR..."
    $SUDO mkdir -p "$BINDIR"
    $SUDO install -m 755 "$TMPDIR/$APP_NAME" "$BINDIR/$APP_NAME"
}

install_prebuilt() {
    # This function can be expanded to download pre-built binaries
    # For now, fall back to source
    print_warn "Pre-built binaries not available, building from source..."
    install_from_source
}

# Main installation
print_info "Installing $APP_NAME v$VERSION"
print_info "Installation prefix: $PREFIX"

# Create bin directory if it doesn't exist
$SUDO mkdir -p "$BINDIR"

# Try to install
if command -v go &> /dev/null; then
    install_from_source
else
    install_prebuilt
fi

# Update PATH reminder for user installs
if [ "$SYSTEM_INSTALL" = false ]; then
    # Check if ~/.local/bin is in PATH
    if [[ ":$PATH:" != *":$BINDIR:"* ]]; then
        print_warn "$BINDIR is not in your PATH"
        print_info "Add the following to your ~/.bashrc or ~/.zshrc:"
        echo ""
        echo "    export PATH=\"\$PATH:$BINDIR\""
        echo ""
    fi
fi

# Verify installation
if [ -x "$BINDIR/$APP_NAME" ]; then
    print_info "Installation successful!"
    echo ""
    "$BINDIR/$APP_NAME" version 2>/dev/null || "$BINDIR/$APP_NAME" --help | head -5
    echo ""
    print_info "Run '$APP_NAME --help' to get started"
else
    print_error "Installation failed"
    exit 1
fi
