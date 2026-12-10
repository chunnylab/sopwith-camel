#!/usr/bin/env sh
set -eu

REPO="chunnylab/sopwith-camel"
INSTALL_DIR="${SOPWITH_INSTALL_DIR:-$HOME/.local/bin}"

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$OS" in
  linux) GOOS="linux" ;;
  darwin) GOOS="darwin" ;;
  *)
    echo "Unsupported OS: $OS" >&2
    exit 1
    ;;
esac

ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) GOARCH="amd64" ;;
  aarch64|arm64) GOARCH="arm64" ;;
  *)
    echo "Unsupported architecture: $ARCH" >&2
    exit 1
    ;;
esac

ARCHIVE="sopwith-camel_${GOOS}_${GOARCH}.tar.gz"
BASE_URL="https://github.com/${REPO}/releases/latest/download"

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

echo "Downloading ${ARCHIVE}..."
curl -fsSL "${BASE_URL}/${ARCHIVE}" -o "${TMP_DIR}/${ARCHIVE}"
curl -fsSL "${BASE_URL}/checksums.txt" -o "${TMP_DIR}/checksums.txt"

if command -v sha256sum >/dev/null 2>&1; then
  (cd "$TMP_DIR" && grep " ${ARCHIVE}\$" checksums.txt | sha256sum -c - >/dev/null)
elif command -v shasum >/dev/null 2>&1; then
  (cd "$TMP_DIR" && grep " ${ARCHIVE}\$" checksums.txt | shasum -a 256 -c - >/dev/null)
fi

tar -C "$TMP_DIR" -xzf "${TMP_DIR}/${ARCHIVE}" sopwith-camel
mkdir -p "$INSTALL_DIR"
install -m 0755 "${TMP_DIR}/sopwith-camel" "${INSTALL_DIR}/sopwith-camel"

echo "Installed to ${INSTALL_DIR}/sopwith-camel"
case ":${PATH}:" in
  *":${INSTALL_DIR}:"*) ;;
  *) echo "Add ${INSTALL_DIR} to your PATH, then run: sopwith-camel tui" ;;
esac
