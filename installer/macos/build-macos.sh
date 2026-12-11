#!/usr/bin/env bash
set -euo pipefail

VERSION="${1:-0.3.4}"
OUT_DIR="installer/macos/dist"
APP_NAME="Sopwith Camel.app"
APP_DIR="${OUT_DIR}/${APP_NAME}"
DMG_STAGE="${OUT_DIR}/dmg-stage"
PKG_ROOT="${OUT_DIR}/pkg-root"

rm -rf "${OUT_DIR}"
mkdir -p "${APP_DIR}/Contents/MacOS" "${APP_DIR}/Contents/Resources" "${DMG_STAGE}" "${PKG_ROOT}/Applications" "${PKG_ROOT}/usr/local/bin"

# Generate AppIcon.icns from ui/icons/logo.jpg
ICONSET="${OUT_DIR}/AppIcon.iconset"
mkdir -p "${ICONSET}"
BASE_PNG="${OUT_DIR}/logo-1024.png"
sips -s format png -z 1024 1024 ui/icons/logo.jpg --out "${BASE_PNG}" >/dev/null
for sz in 16 32 128 256 512; do
  sips -z "${sz}" "${sz}" "${BASE_PNG}" --out "${ICONSET}/icon_${sz}x${sz}.png" >/dev/null
  dbl=$((sz * 2))
  sips -z "${dbl}" "${dbl}" "${BASE_PNG}" --out "${ICONSET}/icon_${sz}x${sz}@2x.png" >/dev/null
done
iconutil -c icns "${ICONSET}" -o "${APP_DIR}/Contents/Resources/AppIcon.icns"

# Build universal CLI binary
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "${OUT_DIR}/cli-arm64" ./cmd/sopwith-camel
CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "${OUT_DIR}/cli-amd64" ./cmd/sopwith-camel
lipo -create -output "${PKG_ROOT}/usr/local/bin/sopwith-camel" "${OUT_DIR}/cli-arm64" "${OUT_DIR}/cli-amd64"
chmod 0755 "${PKG_ROOT}/usr/local/bin/sopwith-camel"

# Build universal WKWebView Desktop App binary
CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "${OUT_DIR}/app-arm64" ./cmd/sopwith-camel-desktop
CGO_ENABLED=1 GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "${OUT_DIR}/app-amd64" ./cmd/sopwith-camel-desktop
lipo -create -output "${APP_DIR}/Contents/MacOS/Sopwith Camel" "${OUT_DIR}/app-arm64" "${OUT_DIR}/app-amd64"
chmod 0755 "${APP_DIR}/Contents/MacOS/Sopwith Camel"

sed "s/__VERSION__/${VERSION}/g" installer/macos/Info.plist > "${APP_DIR}/Contents/Info.plist"
codesign --force --deep --sign - "${APP_DIR}" || true

# Build DMG (drag-and-drop to Applications)
cp -R "${APP_DIR}" "${DMG_STAGE}/${APP_NAME}"
ln -s /Applications "${DMG_STAGE}/Applications"
hdiutil create -volname "Sopwith Camel" -srcfolder "${DMG_STAGE}" -ov -format UDZO "${OUT_DIR}/SopwithCamel-macOS-universal.dmg"

# Build PKG (Next -> Install wizard: installs .app + CLI)
cp -R "${APP_DIR}" "${PKG_ROOT}/Applications/${APP_NAME}"
pkgbuild \
  --root "${PKG_ROOT}" \
  --identifier "com.chunnylab.sopwith-camel" \
  --version "${VERSION}" \
  --install-location "/" \
  "${OUT_DIR}/SopwithCamel-macOS-universal.pkg"

ls -lh "${OUT_DIR}/SopwithCamel-macOS-universal.dmg" "${OUT_DIR}/SopwithCamel-macOS-universal.pkg"
