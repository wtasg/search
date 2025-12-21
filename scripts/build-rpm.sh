#!/bin/bash

# Build RPM package for search
set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"
APP_NAME="search"
VERSION="1.0.0"

echo "==> Building RPM package for $APP_NAME v$VERSION"

# Check for rpmbuild
if ! command -v rpmbuild &> /dev/null; then
    echo "Error: rpmbuild is required. Install with:"
    echo "  Fedora/RHEL: sudo dnf install rpm-build"
    echo "  CentOS: sudo yum install rpm-build"
    echo "  Debian/Ubuntu: sudo apt install rpm rpmlint rpm-i18n"
    exit 1
fi

# Build the binary first
echo "==> Building binary..."
cd "$PROJECT_DIR"
make build

# Create RPM build directories
RPMBUILD_DIR="$PROJECT_DIR/build/rpmbuild"
mkdir -p "$RPMBUILD_DIR"/{BUILD,RPMS,SOURCES,SPECS,SRPMS}

# Copy binary to SOURCES
cp "$PROJECT_DIR/build/$APP_NAME" "$RPMBUILD_DIR/SOURCES/"

# Copy spec file
cp "$PROJECT_DIR/packaging/rpm/search.spec" "$RPMBUILD_DIR/SPECS/"

# Build RPM (binary package only, no source rebuild)
echo "==> Building RPM..."
rpmbuild --define "_topdir $RPMBUILD_DIR" -bb "$RPMBUILD_DIR/SPECS/search.spec"

# Move RPM to build directory
echo "==> Package built successfully!"
find "$RPMBUILD_DIR/RPMS" -name "*.rpm" -exec cp {} "$PROJECT_DIR/build/" \;

echo "==> RPM package available at: $PROJECT_DIR/build/"
ls -la "$PROJECT_DIR/build/"*.rpm 2>/dev/null || echo "Note: RPM files may be in $RPMBUILD_DIR/RPMS/"
