#!/bin/sh
set -eu
cd "$(dirname "$0")"
export GOPROXY=off
mkdir -p build dist
if [ "$(uname -s)" = Darwin ]; then
    export MACOSX_DEPLOYMENT_TARGET=14.0
    app='build/小Side.app'
    mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" build/Board.iconset build/modules
    cp mac/Info.plist "$app/Contents/Info.plist"
    plutil -lint "$app/Contents/Info.plist"
    go build -buildvcs=false -buildmode=c-archive -trimpath -o build/libside.a .
    if [ ! -f "$app/Contents/Resources/Board.icns" ] || [ mac/Icon.swift -nt "$app/Contents/Resources/Board.icns" ]; then
        swiftc -module-cache-path build/modules mac/Icon.swift -o build/make-icon
        build/make-icon build/Board.iconset
        iconutil -c icns build/Board.iconset -o "$app/Contents/Resources/Board.icns"
    fi
    swiftc -swift-version 5 -module-cache-path build/modules -O -parse-as-library -import-objc-header build/libside.h mac/Side.swift build/libside.a -lsqlite3 -o "$app/Contents/MacOS/XiaoSide"
    strip -S "$app/Contents/MacOS/XiaoSide"
    cp LICENSE THIRD_PARTY_GO.txt "$app/Contents/Resources/"
    codesign --force --sign - "$app"
    codesign --verify --strict "$app"
fi
for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS=windows GOARCH="$arch" go build -buildvcs=false -trimpath -ldflags="-H=windowsgui -s -w" -o "dist/xiao-side-windows-$arch.exe" .
done
