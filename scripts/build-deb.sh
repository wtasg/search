#!/bin/bash

# Build DEB package for search
set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"
APP_NAME="search"
VERSION="1.0.0"
ARCH="amd64"

echo "==> Building DEB package for $APP_NAME v$VERSION"

# Check for dpkg-deb
if ! command -v dpkg-deb &> /dev/null; then
    echo "Error: dpkg-deb is required. Install with:"
    echo "  Debian/Ubuntu: sudo apt install dpkg-dev"
    exit 1
fi

# Build the binary first
echo "==> Building binary..."
cd "$PROJECT_DIR"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
BUILD_DATE="$(date -u +"%Y-%m-%dT%H:%M:%SZ")"
LDFLAGS="-s -w -X github.com/wtasg/search/cmd.AppVersion=$VERSION -X github.com/wtasg/search/cmd.GitCommit=$COMMIT -X github.com/wtasg/search/cmd.BuildDate=$BUILD_DATE"
CGO_ENABLED=1 CGO_CFLAGS="-DSQLITE_ENABLE_FTS5" CGO_LDFLAGS="-lm" go build -ldflags="$LDFLAGS" -o "$APP_NAME" .

# Create DEB package structure
DEB_DIR="$PROJECT_DIR/build/deb/${APP_NAME}_${VERSION}_${ARCH}"
mkdir -p "$DEB_DIR/DEBIAN"
mkdir -p "$DEB_DIR/usr/bin"

# Copy binary
install -m 755 "$PROJECT_DIR/$APP_NAME" "$DEB_DIR/usr/bin/$APP_NAME"

# Copy control file and update version
sed "s/Version: .*/Version: $VERSION/" \
    "$PROJECT_DIR/packaging/deb/DEBIAN/control" > "$DEB_DIR/DEBIAN/control"

# Set proper permissions
chmod 755 "$DEB_DIR/DEBIAN"
chmod 644 "$DEB_DIR/DEBIAN/control"

# Build DEB package
echo "==> Creating DEB package..."
dpkg-deb --build "$DEB_DIR"

# Move to build directory
mv "$DEB_DIR.deb" "$PROJECT_DIR/build/"

# Cleanup
rm -rf "$DEB_DIR"
rm -f "$PROJECT_DIR/$APP_NAME"

echo "==> DEB package built successfully!"
echo "==> Package available at: $PROJECT_DIR/build/${APP_NAME}_${VERSION}_${ARCH}.deb"
