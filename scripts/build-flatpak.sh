#!/bin/bash

# Build Flatpak for search
set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"
APP_ID="com.wtasg.Search"
VERSION="1.0.0"

echo "==> Building Flatpak for $APP_ID v$VERSION"

# Check for flatpak-builder
if ! command -v flatpak-builder &> /dev/null; then
    echo "Error: flatpak-builder is required. Install with:"
    echo "  Fedora: sudo dnf install flatpak-builder"
    echo "  Debian/Ubuntu: sudo apt install flatpak-builder"
    exit 1
fi

# Build the binary first (Flatpak sandbox can't access network)
echo "==> Building binary..."
cd "$PROJECT_DIR"
make build

# Check for required runtime
echo "==> Checking Flatpak runtime..."
if ! flatpak info org.freedesktop.Platform//23.08 &>/dev/null; then
    echo "Installing Freedesktop Platform runtime..."
    flatpak install -y flathub org.freedesktop.Platform//23.08 org.freedesktop.Sdk//23.08
fi

# Create build directory
BUILD_DIR="$PROJECT_DIR/build/flatpak"
mkdir -p "$BUILD_DIR"

# Build Flatpak
echo "==> Building Flatpak..."
cd "$PROJECT_DIR/packaging/flatpak"
flatpak-builder --force-clean --repo="$BUILD_DIR/repo" "$BUILD_DIR/build" "$APP_ID.yaml"

# Create bundle
echo "==> Creating Flatpak bundle..."
flatpak build-bundle "$BUILD_DIR/repo" "$PROJECT_DIR/build/$APP_ID-$VERSION.flatpak" $APP_ID

echo "==> Flatpak built successfully!"
echo "==> Bundle available at: $PROJECT_DIR/build/$APP_ID-$VERSION.flatpak"
echo ""
echo "To install locally:"
echo "  flatpak install --user $PROJECT_DIR/build/$APP_ID-$VERSION.flatpak"
echo ""
echo "To run:"
echo "  flatpak run $APP_ID"
