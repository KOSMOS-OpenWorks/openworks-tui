#!/bin/bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TAG="${TAG:-$(date +%Y%m%d-%H%M)}"
OWNER="${PUSH_OWNER:-kosmos-eu}"
PACKAGE="openworks-tui"

echo "=== Build openworks-tui ==="

# Build binaries via Dockerfile (Go not required on host).
# Uses buildah bud or podman build — both work inside the build-worker container.
if command -v buildah &>/dev/null; then
    buildah bud --network=host --security-opt label=disable \
        -f Dockerfile.build -t openworks-tui-build "$SCRIPT_DIR"
    CTR=$(buildah from openworks-tui-build)
    MNT=$(buildah mount "$CTR")
    mkdir -p "$SCRIPT_DIR/dist"
    cp "$MNT"/*.zip "$SCRIPT_DIR/dist/"
    buildah rm "$CTR"
else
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
