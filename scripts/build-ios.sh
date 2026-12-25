#!/bin/bash
set -euo pipefail

export PATH="/opt/homebrew/bin:/usr/local/bin:/usr/local/go/bin:$PATH"
if ! command -v go >/dev/null; then
    echo "error: Install Go 1.23 or newer on the Mac (brew install go)."
    exit 1
fi

cd "$SRCROOT"
export GOOS=ios CGO_ENABLED=1
export CC="$(xcrun --sdk "$PLATFORM_NAME" --find clang)"
export SDKROOT="$(xcrun --sdk "$PLATFORM_NAME" --show-sdk-path)"
case "$PLATFORM_NAME" in
    iphoneos) suffix="" ;;
    iphonesimulator) suffix="-simulator" ;;
    *) echo "error: Unsupported platform $PLATFORM_NAME"; exit 1 ;;
esac

out="$DERIVED_FILE_DIR/VolnaGo"
mkdir -p "$out"
archives=()
for arch in $ARCHS; do
    case "$arch" in
        arm64) export GOARCH=arm64 ;;
        x86_64) export GOARCH=amd64 ;;
        *) echo "error: Unsupported architecture $arch"; exit 1 ;;
    esac
    target="$arch-apple-ios$IPHONEOS_DEPLOYMENT_TARGET$suffix"
    export CGO_CFLAGS="-O2 -target $target"
    export CGO_LDFLAGS="-target $target"
    archive="$out/relay-$arch.a"
    go build -trimpath -buildvcs=false -buildmode=c-archive -o "$archive" ./cmd/ios
    "$CC" -target "$target" -isysroot "$SDKROOT" -fsyntax-only -x c \
        -include "$out/relay-$arch.h" -include "$SRCROOT/Volna/Bridge.h" /dev/null
    archives+=("$archive")
done
xcrun lipo -create "${archives[@]}" -output "$out/libVolna.a"
