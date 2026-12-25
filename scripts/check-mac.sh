#!/bin/bash
set -euo pipefail

cd "$(dirname "$0")/.."
go test -race -count=1 ./...
go vet ./...
xcodebuild -project Volna.xcodeproj -scheme Volna -configuration Debug \
    -destination 'generic/platform=iOS' -derivedDataPath "$PWD/build/check" \
    CODE_SIGNING_ALLOWED=NO build
