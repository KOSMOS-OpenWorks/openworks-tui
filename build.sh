#!/bin/bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TAG="${TAG:-$(date +%Y%m%d-%H%M)}"
OWNER="${PUSH_OWNER:-kosmos-eu}"
PACKAGE="openworks-tui"

echo "=== Build openworks-tui ==="

# Build binaries via container (Go not required on host)
if command -v buildah &>/dev/null; then
    BUILD_CTR=$(buildah from golang:1.23-alpine)
    buildah run "$BUILD_CTR" apk add --no-cache git zip
    buildah copy "$BUILD_CTR" "$SCRIPT_DIR" /src
    buildah config --workingdir /src "$BUILD_CTR"
    buildah run "$BUILD_CTR" sh -c '
        go mod download &&
        GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" -o /out/openworks-tui-linux-amd64 . &&
        GOOS=windows GOARCH=amd64 go build -ldflags "-s -w" -o /out/openworks-tui-windows-amd64.exe . &&
        cd /out &&
        zip openworks-tui-linux-amd64.zip openworks-tui-linux-amd64 &&
        zip openworks-tui-windows-amd64.zip openworks-tui-windows-amd64.exe
    '
    MNT=$(buildah mount "$BUILD_CTR")
    mkdir -p "$SCRIPT_DIR/dist"
    cp "$MNT"/out/*.zip "$SCRIPT_DIR/dist/"
    buildah rm "$BUILD_CTR"
else
    # Fallback: podman multi-stage build, extract from image
    podman build --network=host -f Dockerfile.build -t openworks-tui-build "$SCRIPT_DIR"
    CTR=$(podman create openworks-tui-build)
    mkdir -p "$SCRIPT_DIR/dist"
    podman cp "$CTR:/openworks-tui-linux-amd64.zip" "$SCRIPT_DIR/dist/"
    podman cp "$CTR:/openworks-tui-windows-amd64.zip" "$SCRIPT_DIR/dist/"
    podman rm "$CTR"
fi

echo "=== Built: dist/ ==="
ls -lh "$SCRIPT_DIR/dist/"*.zip

# Push to Codeberg Generic Packages if PUSH_TOKEN is set
if [ -n "${PUSH_TOKEN:-}" ]; then
    echo "=== Pushing to Codeberg ==="
    for f in "$SCRIPT_DIR/dist/"*.zip; do
        NAME=$(basename "$f")
        curl -sf -X PUT \
            "https://codeberg.org/api/packages/${OWNER}/generic/${PACKAGE}/${TAG}/${NAME}" \
            -H "Authorization: token ${PUSH_TOKEN}" \
            --upload-file "$f"
        echo "  pushed: ${OWNER}/${PACKAGE}/${TAG}/${NAME}"
    done
fi

echo "=== Done ==="
