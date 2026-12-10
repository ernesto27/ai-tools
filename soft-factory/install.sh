#!/usr/bin/env bash

set -euo pipefail

REPO="ernesto27/ai-tools"
BINARY="software-factory"
INSTALL_DIR="${INSTALL_DIR:-${HOME}/.local/bin}"
GH_REPO="cli/cli"

# --- Platform check ---
OS="$(uname -s)"
ARCH="$(uname -m)"
case "$OS/$ARCH" in
    Linux/x86_64) ASSET="software-factory_linux_amd64.tar.gz" ;;
    Darwin/x86_64) ASSET="software-factory_darwin_amd64.tar.gz" ;;
    Darwin/arm64) ASSET="software-factory_darwin_arm64.tar.gz" ;;
    *)
        echo "error: unsupported platform '$OS/$ARCH' (supported: Linux/x86_64, Darwin/x86_64, Darwin/arm64)" >&2
        exit 1
        ;;
esac

# --- Downloader ---
if command -v curl >/dev/null 2>&1; then
    DOWNLOAD=(curl -fsSL)
elif command -v wget >/dev/null 2>&1; then
    DOWNLOAD=(wget -qO-)
else
    echo "error: curl or wget is required" >&2
    exit 1
fi

if command -v sha256sum >/dev/null 2>&1; then
    CHECKSUM=(sha256sum)
elif command -v shasum >/dev/null 2>&1; then
    CHECKSUM=(shasum -a 256)
else
    echo "error: sha256sum or shasum is required" >&2
    exit 1
fi

# --- Resolve the newest release asset through the GitHub API ---
# The repository releases more than one component, so /releases/latest may well
# point at something other than software-factory.
echo "Resolving latest ${BINARY} release for ${REPO} ..."
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT
"${DOWNLOAD[@]}" "https://api.github.com/repos/${REPO}/releases?per_page=100" > "$TMP_DIR/releases.json"
# GitHub's response order is not a semantic version order. Compare the numeric
# components of this project's stable release tags before choosing an asset.
ASSET_LINES="$(grep -oE "\"browser_download_url\"[[:space:]]*:[[:space:]]*\"https://github.com/${REPO}/releases/download/software-factory-v[0-9]+\\.[0-9]+\\.[0-9]+/${ASSET}\"" "$TMP_DIR/releases.json" || true)"
DOWNLOAD_URL="$(printf '%s\n' "$ASSET_LINES" |
    sed -nE 's@.*"(https:[^"]*/software-factory-v([0-9]+)\.([0-9]+)\.([0-9]+)/[^"]+)".*@\2 \3 \4 \1@p' |
    sort -k1,1n -k2,2n -k3,3n |
    tail -n 1 |
    awk '{print $4}')"

if [ -z "$DOWNLOAD_URL" ]; then
    echo "error: could not find asset '${ASSET}' in recent releases of ${REPO}" >&2
    exit 1
fi

# --- Download and extract ---
echo "Downloading ${BINARY} from ${DOWNLOAD_URL} ..."
"${DOWNLOAD[@]}" "$DOWNLOAD_URL" > "$TMP_DIR/$ASSET"
"${DOWNLOAD[@]}" "${DOWNLOAD_URL}.sha256" > "$TMP_DIR/$ASSET.sha256"

EXPECTED_SHA="$(awk 'NR == 1 {print $1}' "$TMP_DIR/$ASSET.sha256")"
ACTUAL_SHA="$("${CHECKSUM[@]}" "$TMP_DIR/$ASSET")"
# macOS ships Bash 3.2, which does not support lowercase parameter expansion.
EXPECTED_SHA_LOWER="$(printf '%s' "$EXPECTED_SHA" | tr '[:upper:]' '[:lower:]')"
if [[ ! "$EXPECTED_SHA" =~ ^[[:xdigit:]]{64}$ ]] || [[ "$EXPECTED_SHA_LOWER" != "${ACTUAL_SHA%% *}" ]]; then
    echo "error: release archive checksum verification failed" >&2
    exit 1
fi
tar -xzf "$TMP_DIR/$ASSET" -C "$TMP_DIR" -- "$BINARY"

# --- Install ---
mkdir -p "$INSTALL_DIR"
install -m 755 "$TMP_DIR/${BINARY}" "$INSTALL_DIR/${BINARY}"

echo
echo "${BINARY} installed to ${INSTALL_DIR}/${BINARY}"

# --- Install GitHub CLI when it is not already available ---
if command -v gh >/dev/null 2>&1; then
    echo "Reusing GitHub CLI at $(command -v gh)"
elif [[ -x "${INSTALL_DIR}/gh" ]]; then
    echo "Reusing GitHub CLI at ${INSTALL_DIR}/gh"
else
    case "$OS/$ARCH" in
        Linux/x86_64) GH_OS="linux"; GH_ARCH="amd64" ;;
        Darwin/x86_64) GH_OS="macOS"; GH_ARCH="amd64" ;;
        Darwin/arm64) GH_OS="macOS"; GH_ARCH="arm64" ;;
        *)
            echo "error: no GitHub CLI release archive is configured for '$OS/$ARCH'" >&2
            exit 1
            ;;
    esac

    echo "Resolving latest GitHub CLI release ..."
    GH_RELEASE_JSON="$TMP_DIR/gh-release.json"
    "${DOWNLOAD[@]}" "https://api.github.com/repos/${GH_REPO}/releases/latest" > "$GH_RELEASE_JSON"
    GH_VERSION="$(sed -nE 's/.*"tag_name"[[:space:]]*:[[:space:]]*"v?([^" ]+)".*/\1/p' "$GH_RELEASE_JSON" | head -n 1)"
    if [[ ! "$GH_VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
        echo "error: could not determine the latest GitHub CLI release version" >&2
        exit 1
    fi

    GH_DIRECTORY="gh_${GH_VERSION}_${GH_OS}_${GH_ARCH}"
    if [[ "$OS" == Darwin ]]; then
        GH_ARCHIVE="${GH_DIRECTORY}.zip"
    else
        GH_ARCHIVE="${GH_DIRECTORY}.tar.gz"
    fi
    GH_BASE_URL="https://github.com/${GH_REPO}/releases/download/v${GH_VERSION}"
    echo "Downloading GitHub CLI ${GH_VERSION} for ${GH_OS}/${GH_ARCH} ..."
    "${DOWNLOAD[@]}" "${GH_BASE_URL}/${GH_ARCHIVE}" > "$TMP_DIR/$GH_ARCHIVE"
    "${DOWNLOAD[@]}" "${GH_BASE_URL}/gh_${GH_VERSION}_checksums.txt" > "$TMP_DIR/gh-checksums.txt"

    EXPECTED_GH_SHA="$(awk -v archive="$GH_ARCHIVE" '$2 == archive {print $1; exit}' "$TMP_DIR/gh-checksums.txt")"
    ACTUAL_GH_SHA="$(${CHECKSUM[@]} "$TMP_DIR/$GH_ARCHIVE")"
    ACTUAL_GH_SHA="${ACTUAL_GH_SHA%% *}"
    EXPECTED_GH_SHA_LOWER="$(printf '%s' "$EXPECTED_GH_SHA" | tr '[:upper:]' '[:lower:]')"
    if [[ ! "$EXPECTED_GH_SHA" =~ ^[[:xdigit:]]{64}$ ]] || [[ "$EXPECTED_GH_SHA_LOWER" != "$ACTUAL_GH_SHA" ]]; then
        echo "error: GitHub CLI release archive checksum verification failed" >&2
        exit 1
    fi

    if [[ "$OS" == Darwin ]]; then
        unzip -q "$TMP_DIR/$GH_ARCHIVE" "${GH_DIRECTORY}/bin/gh" -d "$TMP_DIR"
    else
        tar -xzf "$TMP_DIR/$GH_ARCHIVE" -C "$TMP_DIR"
    fi
    mkdir -p "$INSTALL_DIR"
    install -m 755 "$TMP_DIR/${GH_DIRECTORY}/bin/gh" "$INSTALL_DIR/gh"
    echo "GitHub CLI installed to ${INSTALL_DIR}/gh"
fi

if [[ ":${PATH}:" != *":${INSTALL_DIR}:"* ]]; then
    echo
    echo "Add this to your shell profile:"
    printf 'export PATH=%q:"$PATH"\n' "$INSTALL_DIR"
fi

cat <<'AUTH_STEPS'

To authenticate GitHub CLI for pull requests, run these commands interactively:
  gh auth login --hostname github.com
  gh auth status --hostname github.com
AUTH_STEPS
