#!/bin/bash

set -e

APP_NAME="hfhub"
BUILD_DIR="build"
DIST_DIR="dist"
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

log_info()    { echo -e "${GREEN}[INFO]${NC} $1"; }
log_warn()    { echo -e "${YELLOW}[WARN]${NC} $1"; }
log_error()   { echo -e "${RED}[ERROR]${NC} $1"; }

check_dependencies() {
    local missing=0
    for cmd in go zip tar; do
        if ! command -v "$cmd" &>/dev/null; then
            log_error "not found: ${cmd}"
            missing=1
        fi
    done

    if [ "$missing" -eq 1 ]; then
        log_error "first you need to install the missing dependencies!"
        exit 1
    fi
}

check_dependencies

log_info "preparing directories..."

if [ -d "$BUILD_DIR" ]; then
    log_warn "cleaning folder '$BUILD_DIR'..."
    rm -rf "$BUILD_DIR"
fi

if [ -d "$DIST_DIR" ]; then
    log_warn "cleaning folder '$DIST_DIR'..."
    rm -rf "$DIST_DIR"
fi

mkdir -p \
    "$BUILD_DIR/linux/arm" \
    "$BUILD_DIR/linux/x64" \
    "$BUILD_DIR/macos/arm" \
    "$BUILD_DIR/macos/intel" \
    "$BUILD_DIR/windows/arm" \
    "$BUILD_DIR/windows/x64" \
    "$DIST_DIR"

log_info "the directory structure ./'$BUILD_DIR'/ and ./'$DIST_DIR'/ has been created"

declare -a TARGETS=(
    "linux   arm   linux/arm    "
    "linux   amd64 linux/x64    "
    "darwin  arm64 macos/arm    "
    "darwin  amd64 macos/intel    "
    "windows arm64  windows/arm  .exe"
    "windows amd64 windows/x64  .exe"
)

log_info "app compiling: ${APP_NAME}"
echo "-------------------------------------------"
go mod tidy
for target in "${TARGETS[@]}"; do
    read -r GOOS GOARCH SUB_DIR EXT <<< "$target"

    BINARY_NAME="${APP_NAME}${EXT}"
    OUTPUT_PATH="${BUILD_DIR}/${SUB_DIR}/${BINARY_NAME}"
    ARCH_LABEL=$(basename "$SUB_DIR")
    OS_LABEL=$(echo "$SUB_DIR" | cut -d'/' -f1)

    ARCHIVE_NAME="${APP_NAME}-${OS_LABEL}-${ARCH_LABEL}"

    log_info "building: GOOS=${GOOS} GOARCH=${GOARCH}  ->  ${OUTPUT_PATH}"

    GOOS="$GOOS" GOARCH="$GOARCH" go build -ldflags="-s -w -extldflags '-static'" -trimpath -o "$OUTPUT_PATH" ./cli

    # packaging for archives
    if [ "$GOOS" = "windows" ]; then
        # windows: zip
        ARCHIVE_FILE="${DIST_DIR}/${ARCHIVE_NAME}.zip"
        log_info "archiving -> ${ARCHIVE_FILE}"
        zip -j "$ARCHIVE_FILE" "$OUTPUT_PATH"
    else
        # Linux / macOS: tar.gz
        ARCHIVE_FILE="${DIST_DIR}/${ARCHIVE_NAME}.tar.gz"
        log_info "archiving -> ${ARCHIVE_FILE}"
        tar -czf "$ARCHIVE_FILE" -C "${BUILD_DIR}/${SUB_DIR}" "$BINARY_NAME"
    fi

    echo "-------------------------------------------"
done

# ---------------------------------------------------------------------------

log_info "done!"
log_info "archives - '${DIST_DIR}':"
ls -lh "$DIST_DIR"
log_info "binaries - '${BUILD_DIR}'"