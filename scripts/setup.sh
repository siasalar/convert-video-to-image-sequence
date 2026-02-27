#!/usr/bin/env bash
# FrameForge – Dependency auto-installer
# Detects OS and package manager, installs Go & FFmpeg if missing.
# Designed to be sourced (. scripts/setup.sh) so PATH changes persist.

set -e

MIN_GO_VERSION="1.24"

# ── Colors ──────────────────────────────────────────────────────────
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
BOLD='\033[1m'
NC='\033[0m'

info()  { printf "${CYAN}[info]${NC}  %s\n" "$*"; }
ok()    { printf "${GREEN}[ok]${NC}    %s\n" "$*"; }
warn()  { printf "${YELLOW}[warn]${NC}  %s\n" "$*"; }
fail()  { printf "${RED}[error]${NC} %s\n" "$*"; }

# ── Detect platform ────────────────────────────────────────────────
detect_platform() {
    case "$(uname -s)" in
        Linux*)                echo "linux"   ;;
        Darwin*)               echo "macos"   ;;
        MINGW*|MSYS*|CYGWIN*) echo "windows" ;;
        *)                     echo "unknown" ;;
    esac
}

PLATFORM="$(detect_platform)"

# ── Windows: convert a path to POSIX format for bash ──────────────
to_posix_path() {
    if command -v cygpath &>/dev/null; then
        cygpath -u "$1"
    else
        echo "$1" | sed 's|\\|/|g; s|^\([A-Za-z]\):|/\L\1|'
    fi
}

# ── Windows: refresh PATH with well-known install directories ──────
refresh_windows_path() {
    local raw_paths=(
        "/c/Program Files/Go/bin"
        "/c/Go/bin"
        "/c/ProgramData/chocolatey/bin"
        "$(to_posix_path "$LOCALAPPDATA/Microsoft/WinGet/Links")"
    )

    # Scan common FFmpeg locations (manual installs, choco, scoop)
    for d in "/c/ffmpeg" "/c/Program Files/ffmpeg" \
             "$(to_posix_path "$LOCALAPPDATA/Programs/ffmpeg")" \
             "/c/tools/ffmpeg" "$HOME/ffmpeg" "$HOME/scoop/shims"; do
        [ -d "$d/bin" ] && raw_paths+=("$d/bin")
        [ -d "$d" ] && raw_paths+=("$d")
        for sub in "$d"/*/bin; do
            [ -d "$sub" ] && raw_paths+=("$sub")
        done
    done

    # Scan winget package directories for FFmpeg binaries
    local winget_pkg_dir="$(to_posix_path "$LOCALAPPDATA/Microsoft/WinGet/Packages")"
    if [ -d "$winget_pkg_dir" ]; then
        for pkg_bin in "$winget_pkg_dir"/Gyan.FFmpeg*/*/bin; do
            [ -d "$pkg_bin" ] && raw_paths+=("$(to_posix_path "$pkg_bin")")
        done
        for pkg_bin in "$winget_pkg_dir"/Gyan.FFmpeg*/bin; do
            [ -d "$pkg_bin" ] && raw_paths+=("$(to_posix_path "$pkg_bin")")
        done
    fi

    # Scan winget package directories for Go binaries
    if [ -d "$winget_pkg_dir" ]; then
        for pkg_bin in "$winget_pkg_dir"/GoLang.Go*/*/bin; do
            [ -d "$pkg_bin" ] && raw_paths+=("$(to_posix_path "$pkg_bin")")
        done
    fi

    for p in "${raw_paths[@]}"; do
        p="$(to_posix_path "$p")"
        case ":$PATH:" in
            *":$p:"*) ;;  # already there
            *) [ -d "$p" ] && export PATH="$p:$PATH" ;;
        esac
    done
}

# ── Privilege helper ───────────────────────────────────────────────
run_privileged() {
    if [ "$(id -u)" -eq 0 ]; then
        "$@"
    elif command -v sudo &>/dev/null; then
        sudo "$@"
    else
        fail "Root privileges required. Please run as root or install sudo."
        exit 1
    fi
}

# ── Install Go ─────────────────────────────────────────────────────
install_go() {
    info "Go not found – installing..."
    case "$PLATFORM" in
        linux)
            if command -v apt-get &>/dev/null; then
                run_privileged apt-get update -qq
                run_privileged apt-get install -y -qq golang-go
            elif command -v dnf &>/dev/null; then
                run_privileged dnf install -y -q golang
            elif command -v pacman &>/dev/null; then
                run_privileged pacman -S --noconfirm --needed go
            elif command -v apk &>/dev/null; then
                run_privileged apk add --quiet go
            elif command -v zypper &>/dev/null; then
                run_privileged zypper install -y go
            else
                fail "No supported package manager found. Install Go manually: https://go.dev/dl/"
                exit 1
            fi
            ;;
        macos)
            if command -v brew &>/dev/null; then
                brew install go
            else
                fail "Homebrew not found. Install it first:  /bin/bash -c \"\$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)\""
                exit 1
            fi
            ;;
        windows)
            if command -v winget.exe &>/dev/null; then
                info "Installing via winget..."
                winget.exe install --id GoLang.Go -e --accept-source-agreements --accept-package-agreements --disable-interactivity || true
                refresh_windows_path
            elif command -v choco.exe &>/dev/null; then
                info "Installing via Chocolatey..."
                choco.exe install golang -y
                refresh_windows_path
            else
                fail "No package manager found. Install Go from https://go.dev/dl/"
                exit 1
            fi
            ;;
        *)
            fail "Unsupported platform. Install Go manually: https://go.dev/dl/"
            exit 1
            ;;
    esac
}

# ── Install FFmpeg ─────────────────────────────────────────────────
install_ffmpeg() {
    info "FFmpeg not found – installing..."
    case "$PLATFORM" in
        linux)
            if command -v apt-get &>/dev/null; then
                run_privileged apt-get update -qq
                run_privileged apt-get install -y -qq ffmpeg
            elif command -v dnf &>/dev/null; then
                # FFmpeg on Fedora/RHEL requires RPM Fusion
                if ! dnf repolist 2>/dev/null | grep -q rpmfusion; then
                    info "Enabling RPM Fusion for FFmpeg..."
                    run_privileged dnf install -y -q \
                        "https://mirrors.rpmfusion.org/free/fedora/rpmfusion-free-release-$(rpm -E %fedora).noarch.rpm" 2>/dev/null || true
                fi
                run_privileged dnf install -y -q ffmpeg
            elif command -v pacman &>/dev/null; then
                run_privileged pacman -S --noconfirm --needed ffmpeg
            elif command -v apk &>/dev/null; then
                run_privileged apk add --quiet ffmpeg
            elif command -v zypper &>/dev/null; then
                run_privileged zypper install -y ffmpeg
            else
                fail "No supported package manager found. Install FFmpeg manually: https://ffmpeg.org/download.html"
                exit 1
            fi
            ;;
        macos)
            if command -v brew &>/dev/null; then
                brew install ffmpeg
            else
                fail "Homebrew not found. Install it first:  /bin/bash -c \"\$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)\""
                exit 1
            fi
            ;;
        windows)
            if command -v winget.exe &>/dev/null; then
                info "Installing via winget..."
                winget.exe install --id Gyan.FFmpeg -e --accept-source-agreements --accept-package-agreements --disable-interactivity || true
                refresh_windows_path
            elif command -v choco.exe &>/dev/null; then
                info "Installing via Chocolatey..."
                choco.exe install ffmpeg -y
                refresh_windows_path
            else
                fail "No package manager found. Install FFmpeg from https://ffmpeg.org/download.html"
                exit 1
            fi
            ;;
        *)
            fail "Unsupported platform. Install FFmpeg manually: https://ffmpeg.org/download.html"
            exit 1
            ;;
    esac
}

# ── Version comparison helper ─────────────────────────────────────
# Returns 0 if $1 >= $2 (dot-separated version strings)
version_gte() {
    local IFS=.
    local i a=($1) b=($2)
    for ((i=0; i<${#b[@]}; i++)); do
        local va=${a[i]:-0}
        local vb=${b[i]:-0}
        if (( va > vb )); then return 0; fi
        if (( va < vb )); then return 1; fi
    done
    return 0
}

# ── Main ───────────────────────────────────────────────────────────
printf "\n${BOLD}FrameForge – Dependency Check${NC}\n"
printf "Platform: %s\n\n" "$PLATFORM"

# Refresh PATH on Windows before first check
[ "$PLATFORM" = "windows" ] && refresh_windows_path

# ── Go ──
need_go=false
if command -v go &>/dev/null; then
    go_ver="$(go version 2>&1 | awk '{print $3}' | sed 's/^go//')"
    if version_gte "$go_ver" "$MIN_GO_VERSION"; then
        ok "Go go${go_ver}"
    else
        warn "Go ${go_ver} found but ${MIN_GO_VERSION}+ is required"
        need_go=true
    fi
else
    need_go=true
fi

if [ "$need_go" = true ]; then
    install_go
    # Re-check
    if command -v go &>/dev/null; then
        ok "Go installed: $(go version 2>&1 | awk '{print $3}')"
    else
        fail "Go was installed but is not in PATH."
        fail "Please restart your terminal and run 'make run' again."
        exit 1
    fi
fi

# ── FFmpeg ──
if command -v ffmpeg &>/dev/null; then
    ok "FFmpeg $(ffmpeg -version 2>&1 | head -1 | awk '{print $3}')"
else
    install_ffmpeg
    # Re-check
    if command -v ffmpeg &>/dev/null; then
        ok "FFmpeg installed: $(ffmpeg -version 2>&1 | head -1 | awk '{print $3}')"
    else
        fail "FFmpeg was installed but is not in PATH."
        fail "Please restart your terminal and run 'make run' again."
        exit 1
    fi
fi

# ── ffprobe (bundled with FFmpeg) ──
if command -v ffprobe &>/dev/null; then
    ok "ffprobe found"
else
    fail "ffprobe not found. It should be bundled with FFmpeg."
    fail "Reinstall FFmpeg from https://ffmpeg.org/download.html"
    exit 1
fi

printf "\n${GREEN}${BOLD}All dependencies satisfied.${NC}\n\n"
