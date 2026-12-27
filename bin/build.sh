#!/usr/bin/env bash
# =============================================================================
#  NOSPAM.PM build script
#
#  Produces a release-ready `nospam` binary in ./bin/ after:
#    1. checking that the installed Go toolchain satisfies go.mod,
#    2. upgrading every Go dependency to its latest version (go get -u) and
#       pruning go.mod / go.sum (go mod tidy),
#    3. scanning the dependency graph AND the code paths actually reached by
#       this program with govulncheck (Go vulnerability database),
#    4. rebuilding the web stylesheet with the Tailwind standalone CLI when
#       templates or input.css changed (bin/css.sh, output committed),
#    5. formatting check (gofmt), static analysis (go vet) and the test suite,
#    6. compiling with a stamped version string (-X main.version=...).
#
#  Usage:
#    bin/build.sh [options]
#
#  Options:
#    -h, --help           Show this help and exit.
#    --skip-update        Do not run `go get -u ./...` / `go mod tidy`.
#                         Use this for reproducible builds from a locked go.mod.
#    --skip-vuln          Do not run govulncheck. Not recommended for releases.
#    --skip-css           Do not rebuild static/css/app.css (uses the committed file).
#    --skip-tests         Do not run gofmt / go vet / go test.
#    --os <GOOS>          Target OS (default: host). e.g. linux, darwin, windows
#    --arch <GOARCH>      Target arch (default: host). e.g. amd64, arm64
#    --all                Cross-compile for linux, darwin and windows on both
#                         amd64 and arm64. Overrides --os / --arch.
#    --package            Also pack each binary with data/brokers.yaml, the
#                         example config and the README into a release archive
#                         (.tar.gz, or .zip for Windows) and write SHA256SUMS.
#    --restart            Restart the pmnospam systemd service once the build
#                         has succeeded (for the server that runs it).
#    --version <string>   Version string to embed (default: `git describe`).
#    --output <dir>       Output directory (default: the directory of this
#                         script, i.e. ./bin).
#    -v, --verbose        Print every command before it runs (set -x).
#
#  Exit codes:
#    0  success
#    1  usage error or a step failed (dependency update, vulnerabilities
#       found, tests failing, compile error)
#    2  Go toolchain missing or older than the version required by go.mod
#
#  Examples:
#    bin/build.sh                       # update deps, scan, test, build for host
#    bin/build.sh --skip-update         # build from the committed go.mod
#    bin/build.sh --all --version 1.2.0 # cross-compile all six targets
#    bin/build.sh --skip-update --all --package --version 1.2.0  # release files
#    bin/build.sh --restart             # build, then restart the service
#    bin/build.sh --os linux --arch arm64 --skip-tests
# =============================================================================
set -euo pipefail

# ---------------------------------------------------------------- defaults --
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
OUTPUT_DIR="$SCRIPT_DIR"
BINARY_NAME="nospam"
MAIN_PKG="./cmd/nospam"

DO_UPDATE=1
DO_VULN=1
DO_TESTS=1
DO_CSS=1
BUILD_ALL=0
DO_PACKAGE=0
DO_RESTART=0
SERVICE_NAME="pmnospam"
TARGET_OS="$(go env GOOS 2>/dev/null || echo linux)"
TARGET_ARCH="$(go env GOARCH 2>/dev/null || echo amd64)"
VERSION=""

# ---------------------------------------------------------------- helpers ---
if [[ -t 1 ]]; then
    C_BOLD=$'\e[1m'; C_BLUE=$'\e[34m'; C_GREEN=$'\e[32m'; C_RED=$'\e[31m'; C_YELLOW=$'\e[33m'; C_RESET=$'\e[0m'
else
    C_BOLD=""; C_BLUE=""; C_GREEN=""; C_RED=""; C_YELLOW=""; C_RESET=""
fi

step()  { printf '\n%s%s==> %s%s\n' "$C_BOLD" "$C_BLUE" "$*" "$C_RESET"; }
info()  { printf '    %s\n' "$*"; }
ok()    { printf '    %s✔ %s%s\n' "$C_GREEN" "$*" "$C_RESET"; }
warn()  { printf '    %s! %s%s\n' "$C_YELLOW" "$*" "$C_RESET"; }
fail()  { printf '\n%s%s✖ %s%s\n' "$C_BOLD" "$C_RED" "$*" "$C_RESET" >&2; exit "${2:-1}"; }

usage() {
    # Print the header comment block of this file (between the ==== lines).
    sed -n '3,/^# ====*$/p' "${BASH_SOURCE[0]}" | sed -e '$d' -e 's/^# \{0,2\}//'
}

# ---------------------------------------------------------------- args ------
while [[ $# -gt 0 ]]; do
    case "$1" in
        -h|--help)      usage; exit 0 ;;
        --skip-update)  DO_UPDATE=0 ;;
        --skip-vuln)    DO_VULN=0 ;;
        --skip-tests)   DO_TESTS=0 ;;
        --skip-css)     DO_CSS=0 ;;
        --all)          BUILD_ALL=1 ;;
        --package)      DO_PACKAGE=1 ;;
        --restart)      DO_RESTART=1 ;;
        --os)           [[ $# -ge 2 ]] || fail "--os requires a value"; TARGET_OS="$2"; shift ;;
        --arch)         [[ $# -ge 2 ]] || fail "--arch requires a value"; TARGET_ARCH="$2"; shift ;;
        --version)      [[ $# -ge 2 ]] || fail "--version requires a value"; VERSION="$2"; shift ;;
        --output)       [[ $# -ge 2 ]] || fail "--output requires a value"; OUTPUT_DIR="$2"; shift ;;
        -v|--verbose)   set -x ;;
        *)              usage >&2; fail "unknown option: $1" ;;
    esac
    shift
done

# Missing tools are reported now rather than after a full build.
if [[ $DO_RESTART -eq 1 ]]; then
    command -v systemctl >/dev/null 2>&1 || fail "--restart needs systemd (systemctl not found)"
fi
if [[ $DO_PACKAGE -eq 1 ]]; then
    if [[ $BUILD_ALL -eq 1 || "$TARGET_OS" == "windows" ]]; then
        command -v zip >/dev/null 2>&1 || fail "--package needs zip for the Windows archives"
    fi
    if command -v sha256sum >/dev/null 2>&1; then
        SHA256=(sha256sum)
    elif command -v shasum >/dev/null 2>&1; then
        SHA256=(shasum -a 256)
    else
        fail "--package needs sha256sum or shasum"
    fi
fi

cd "$PROJECT_ROOT"
mkdir -p "$OUTPUT_DIR"
OUTPUT_DIR="$(cd "$OUTPUT_DIR" && pwd)"

# ---------------------------------------------------------------- step 1 ----
step "1/6  Checking Go toolchain"
command -v go >/dev/null 2>&1 || fail "go is not installed or not on PATH (https://go.dev/dl/)" 2

REQUIRED_GO="$(go list -m -f '{{.GoVersion}}' 2>/dev/null || sed -n 's/^go \([0-9.]*\).*/\1/p' go.mod)"
HAVE_GO="$(go env GOVERSION | sed 's/^go//')"
info "go.mod requires  : go${REQUIRED_GO}"
info "installed        : go${HAVE_GO} ($(go env GOOS)/$(go env GOARCH))"
if [[ "$(printf '%s\n%s\n' "$REQUIRED_GO" "$HAVE_GO" | sort -V | head -n1)" != "$REQUIRED_GO" ]]; then
    fail "installed Go ${HAVE_GO} is older than the go${REQUIRED_GO} required by go.mod" 2
fi
ok "toolchain OK"

# ---------------------------------------------------------------- step 2 ----
step "2/6  Updating Go dependencies"
if [[ $DO_UPDATE -eq 1 ]]; then
    info "go get -u ./...   (upgrade every direct and indirect module to latest)"
    go get -u ./...
    info "go mod tidy       (drop unused modules, add missing go.sum entries)"
    go mod tidy
    if ! git diff --quiet -- go.mod go.sum 2>/dev/null; then
        warn "go.mod / go.sum now differ from the committed versions. Review and commit them:"
        git --no-pager diff --stat -- go.mod go.sum | sed 's/^/      /'
    else
        ok "dependencies already up to date"
    fi
else
    info "skipped (--skip-update)"
fi

# ---------------------------------------------------------------- step 3 ----
step "3/6  Scanning for known vulnerabilities (govulncheck)"
if [[ $DO_VULN -eq 1 ]]; then
    # govulncheck must be compiled with the same Go release that builds this
    # project, otherwise it cannot load the packages. Running it through
    # `go run ...@latest` guarantees that; a PATH copy is only used when it
    # was built by the very same toolchain (go version -m reports that).
    VULNCHECK=(go run golang.org/x/vuln/cmd/govulncheck@latest)
    if command -v govulncheck >/dev/null 2>&1; then
        BUILT_WITH="$(go version -m "$(command -v govulncheck)" 2>/dev/null | awk 'NR==1{print $2}')"
        if [[ "$BUILT_WITH" == "go${HAVE_GO}" ]]; then
            VULNCHECK=(govulncheck)
        else
            info "PATH govulncheck was built with ${BUILT_WITH:-unknown}, not go${HAVE_GO}; using 'go run ...@latest' instead"
        fi
    fi
    info "running: ${VULNCHECK[*]} ./..."
    info "database: https://vuln.go.dev  (reports only vulnerabilities reachable from this code)"
    set +e
    "${VULNCHECK[@]}" ./...
    VULN_RC=$?
    set -e
    case $VULN_RC in
        0) ok "no reachable vulnerabilities" ;;
        3) fail "govulncheck found reachable vulnerabilities (see above). Upgrade or replace the affected modules, or rerun with --skip-vuln to build anyway." ;;
        *) fail "govulncheck could not run (exit ${VULN_RC}). Check network access to proxy.golang.org / vuln.go.dev, or rerun with --skip-vuln." ;;
    esac
else
    info "skipped (--skip-vuln)"
fi

# ---------------------------------------------------------------- step 4 ----
step "4/6  Web stylesheet (Tailwind standalone CLI)"
if [[ $DO_CSS -eq 1 ]]; then
    CSS_OUT="internal/web/static/css/app.css"
    if [[ -n "$(find internal/web/templates internal/web/assets -newer "$CSS_OUT" -type f 2>/dev/null)" || ! -f "$CSS_OUT" ]]; then
        info "templates or input.css changed; running bin/css.sh"
        bin/css.sh
        ok "rebuilt $CSS_OUT ($(wc -c < "$CSS_OUT") bytes)"
    else
        ok "$CSS_OUT is newer than its sources"
    fi
else
    info "skipped (--skip-css)"
fi

# ---------------------------------------------------------------- step 5 ----
step "5/6  Formatting, vet and tests"
if [[ $DO_TESTS -eq 1 ]]; then
    info "gofmt -l ."
    UNFORMATTED="$(gofmt -l . 2>/dev/null | grep -v '^bin/' || true)"
    if [[ -n "$UNFORMATTED" ]]; then
        printf '%s\n' "$UNFORMATTED" | sed 's/^/      /'
        fail "files above are not gofmt-formatted (run: gofmt -w .)"
    fi
    info "go vet ./..."
    go vet ./...
    info "go test ./..."
    go test ./...
    ok "all checks passed"
else
    info "skipped (--skip-tests)"
fi

# ---------------------------------------------------------------- step 6 ----
step "6/6  Compiling"
if [[ -z "$VERSION" ]]; then
    VERSION="$(git describe --tags --always --dirty 2>/dev/null || echo dev)"
fi
LDFLAGS="-s -w -X main.version=${VERSION}"
info "version   : ${VERSION}"
info "ldflags   : ${LDFLAGS}"
info "CGO       : disabled (modernc.org/sqlite is pure Go, so the binary is static)"

build_one() {
    local goos="$1" goarch="$2" out="$3"
    info "building ${goos}/${goarch} -> ${out}"
    CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
        go build -trimpath -ldflags "$LDFLAGS" -o "$out" "$MAIN_PKG"
}

ARCHIVES=()
STAGE_ROOT=""
if [[ $DO_PACKAGE -eq 1 ]]; then
    STAGE_ROOT="$(mktemp -d)"
    trap 'rm -rf "$STAGE_ROOT"' EXIT
fi

# Pack one binary with the files it needs at run time. The broker database
# keeps its data/ path: nospam looks for it next to the executable.
package_one() {
    local goos="$1" goarch="$2" binary="$3" ext="$4"
    local name="${BINARY_NAME}-${VERSION#v}-${goos}-${goarch}"
    local stage="${STAGE_ROOT}/${name}" archive
    mkdir -p "$stage/data"
    cp "$binary" "$stage/${BINARY_NAME}${ext}"
    cp data/brokers.yaml "$stage/data/"
    cp README.md config.example.yaml "$stage/"
    if [[ "$goos" == "windows" ]]; then
        archive="${name}.zip"
        rm -f "${OUTPUT_DIR}/${archive}"
        (cd "$STAGE_ROOT" && zip -qr "${OUTPUT_DIR}/${archive}" "$name")
    else
        archive="${name}.tar.gz"
        tar -czf "${OUTPUT_DIR}/${archive}" -C "$STAGE_ROOT" "$name"
    fi
    info "packed ${archive}"
    ARCHIVES+=("$archive")
}

if [[ $BUILD_ALL -eq 1 ]]; then
    for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
        goos="${target%/*}"; goarch="${target#*/}"
        ext=""; [[ "$goos" == "windows" ]] && ext=".exe"
        out="${OUTPUT_DIR}/${BINARY_NAME}-${goos}-${goarch}${ext}"
        build_one "$goos" "$goarch" "$out"
        if [[ $DO_PACKAGE -eq 1 ]]; then package_one "$goos" "$goarch" "$out" "$ext"; fi
    done
else
    ext=""; [[ "$TARGET_OS" == "windows" ]] && ext=".exe"
    out="${OUTPUT_DIR}/${BINARY_NAME}${ext}"
    build_one "$TARGET_OS" "$TARGET_ARCH" "$out"
    if [[ $DO_PACKAGE -eq 1 ]]; then package_one "$TARGET_OS" "$TARGET_ARCH" "$out" "$ext"; fi
fi

if [[ $DO_PACKAGE -eq 1 ]]; then
    (cd "$OUTPUT_DIR" && "${SHA256[@]}" "${ARCHIVES[@]}" > SHA256SUMS)
    ok "wrote SHA256SUMS for ${#ARCHIVES[@]} archive(s)"
fi

step "Done"
ls -lh "$OUTPUT_DIR" | grep -E "${BINARY_NAME}" | sed 's/^/    /'
if [[ $BUILD_ALL -eq 0 && "$TARGET_OS" == "$(go env GOOS)" && "$TARGET_ARCH" == "$(go env GOARCH)" ]]; then
    printf '\n    Run it:  %s/%s --help\n' "$OUTPUT_DIR" "$BINARY_NAME"
fi

if [[ $DO_RESTART -eq 1 ]]; then
    step "Restarting ${SERVICE_NAME}"
    systemctl restart "$SERVICE_NAME"
    ok "${SERVICE_NAME} restarted"
fi
