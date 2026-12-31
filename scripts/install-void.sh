#!/bin/sh
# Installer for wpa-tui on Void Linux.
# Works from a repository checkout or piped directly from GitHub:
#   curl -fsSL https://raw.githubusercontent.com/k4wai1/wpa-tui/main/scripts/install-void.sh | sh
# It checks/installs missing packages with xbps, then downloads the latest
# release binary (or builds from source when run inside a checkout).
set -eu

REPO_SLUG="k4wai1/wpa-tui"
REPO_URL="https://github.com/$REPO_SLUG.git"
RAW_URL="https://raw.githubusercontent.com/$REPO_SLUG/main/scripts/install-void.sh"
PREFIX="${WPA_TUI_PREFIX:-/usr/local}"
TAG="${WPA_TUI_TAG:-}"
FORCE_SOURCE=0
FORCE_BINARY=0
ASSUME_YES=0
DRY_RUN=0
MISSING_PACKAGES=""
MODE="binary"
SCRIPT_FILE="$0"
REPO_ROOT=""

usage() {
	cat <<'EOF'
Usage: install-void.sh [options]

Works both from a repository checkout and piped from GitHub:

  curl -fsSL https://raw.githubusercontent.com/k4wai1/wpa-tui/main/scripts/install-void.sh | sh
  curl -fsSL https://raw.githubusercontent.com/k4wai1/wpa-tui/main/scripts/install-void.sh | sh -s -- --dry-run

Options:
  -y, --yes          Do not ask for confirmation.
      --dry-run      Show the plan without installing or modifying anything.
      --prefix DIR   Install prefix (default: /usr/local; env: WPA_TUI_PREFIX).
      --tag TAG      Release tag to download, e.g. v0.1.0 (default: latest;
                     env: WPA_TUI_TAG).
      --source       Build from the GitHub source instead of downloading the
                     release binary (requires go; cloned into a temporary dir).
      --binary       Always download the release binary, even inside a
                     checkout.
  -h, --help         Show this help.

wpa-tui targets Void Linux with wpa_supplicant + dhcpcd + iw + rfkill + ip.
It does not use NetworkManager, iwd or ConnMan. Running it while another
network manager controls the interface can conflict with your connection.
EOF
}

while [ "$#" -gt 0 ]; do
	case "$1" in
	-y|--yes)
		ASSUME_YES=1
		;;
	--dry-run)
		DRY_RUN=1
		;;
	--prefix)
		[ "$#" -ge 2 ] || { echo "error: --prefix requires a directory" >&2; exit 2; }
		PREFIX=$2
		shift
		;;
	--prefix=*)
		PREFIX=${1#--prefix=}
		;;
	--tag)
		[ "$#" -ge 2 ] || { echo "error: --tag requires a release tag" >&2; exit 2; }
		TAG=$2
		shift
		;;
	--tag=*)
		TAG=${1#--tag=}
		;;
	--source)
		FORCE_SOURCE=1
		;;
	--binary)
		FORCE_BINARY=1
		;;
	-h|--help)
		usage
		exit 0
		;;
	*)
		echo "error: unknown option: $1" >&2
		usage >&2
		exit 2
		;;
	esac
	shift
done

INSTALL_PATH="$PREFIX/bin/wpa-tui"

die() {
	echo "error: $*" >&2
	exit 1
}

warn() {
	echo "warning: $*" >&2
}

say() {
	echo "==> $*"
}

run_root() {
	if [ "$(id -u)" -eq 0 ]; then
		"$@"
	elif command -v sudo >/dev/null 2>&1; then
		sudo "$@"
	elif command -v doas >/dev/null 2>&1; then
		doas "$@"
	else
		die "root privileges are required for xbps-install and installing to $PREFIX (install sudo or doas)"
	fi
}

require_void() {
	if ! grep -Eq '^ID="?void"?$' /etc/os-release 2>/dev/null; then
		die "this installer targets Void Linux"
	fi
	command -v xbps-install >/dev/null 2>&1 || die "xbps-install not found; this installer requires Void Linux/XBPS"
	command -v xbps-query >/dev/null 2>&1 || die "xbps-query not found; this installer requires Void Linux/XBPS"
}

detect_repo_root() {
	# Only treat $0 as a script path when it is a real file; when piped from
	# curl, $0 is the shell name and there is no local checkout.
	if [ -f "$SCRIPT_FILE" ]; then
		script_dir=$(CDPATH= cd -- "$(dirname -- "$SCRIPT_FILE")" && pwd)
		candidate=$(CDPATH= cd -- "$script_dir/.." && pwd)
		if [ -f "$candidate/go.mod" ] && [ -d "$candidate/cmd/wpa-tui" ]; then
			REPO_ROOT=$candidate
		fi
	fi
}

detect_arch() {
	arch=$(uname -m 2>/dev/null || echo unknown)
	case "$arch" in
	x86_64|amd64) ARCH="amd64" ;;
	aarch64|arm64) ARCH="arm64" ;;
	*) die "unsupported architecture '$arch' (supported: linux/amd64, linux/arm64)" ;;
	esac
}

print_warning() {
	source_mode=0
	if [ "$FORCE_SOURCE" -eq 1 ] || { [ "$FORCE_BINARY" -eq 0 ] && [ -n "$REPO_ROOT" ]; }; then
		source_mode=1
	fi
	if [ "$source_mode" -eq 1 ] && [ -n "$REPO_ROOT" ]; then
		METHOD="source checkout at $REPO_ROOT"
	elif [ "$source_mode" -eq 1 ]; then
		METHOD="source clone of $REPO_SLUG"
	else
		METHOD="release binary for linux/$ARCH"
	fi
	cat <<EOF
wpa-tui installer for Void Linux
================================
This installer will:
  1. Check required packages and install any missing ones with xbps-install (as root).
  2. Install $METHOD.
  3. Put the binary at $INSTALL_PATH.

WARNING: read before continuing
-------------------------------
wpa-tui uses wpa_supplicant in the background (with wpa_cli, dhcpcd, iw,
rfkill and ip). It DOES NOT use NetworkManager, iwd or ConnMan. Running it
while another network manager controls the interface can conflict with the
active connection and leave you without connectivity.

This installer does not rewrite Wi-Fi profiles itself, but using wpa-tui and
wpa_supplicant can change your network configuration and services. Back up
/etc/wpa_supplicant, /etc/dhcpcd.conf and /etc/resolv.conf first.

Runtime tools: wpa_supplicant, wpa_cli, dhcpcd, iw, ip, rfkill, sv, hostname.
EOF
	if [ "$source_mode" -eq 1 ]; then
		echo "Build tool: go (installed from Void repositories if missing)."
	fi
	if [ "$DRY_RUN" -eq 1 ]; then
		echo
		echo "Dry-run mode: no packages or files will be changed."
	fi
	echo
}

warn_conflicts() {
	for service in NetworkManager iwd connman; do
		if [ -e "/var/service/$service" ] || [ -e "/etc/sv/$service" ]; then
			warn "$service appears to be installed or enabled; wpa-tui uses wpa_supplicant instead, not $service"
		fi
	done
}

add_package() {
	package=$1
	case " $MISSING_PACKAGES " in
	*" $package "*) ;;
	*) MISSING_PACKAGES="${MISSING_PACKAGES:+$MISSING_PACKAGES }$package" ;;
	esac
}

command_package() {
	command_name=$1
	package=$2
	if ! command -v "$command_name" >/dev/null 2>&1; then
		add_package "$package"
	fi
}

check_repository_packages() {
	[ -n "$MISSING_PACKAGES" ] || return 0
	for package in $MISSING_PACKAGES; do
		if command -v xbps-query >/dev/null 2>&1 && xbps-query -R --property=pkgver "$package" >/dev/null 2>&1; then
			continue
		fi
		warn "cannot confirm package '$package' in the local repository cache; xbps-install dry-run will verify it before installing"
	done
}

verify_runtime_dependencies() {
	missing=""
	for command_name in wpa_supplicant wpa_cli dhcpcd iw ip rfkill sv hostname; do
		if ! command -v "$command_name" >/dev/null 2>&1; then
			missing="$missing $command_name"
		fi
	done
	if [ -n "$missing" ]; then
		die "dependencies are still missing after installation:$missing"
	fi
}

has_downloader() {
	command -v curl >/dev/null 2>&1 || command -v wget >/dev/null 2>&1 || command -v fetch >/dev/null 2>&1
}

download_file() {
	url=$1
	dest=$2
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL --connect-timeout 15 -o "$dest" "$url"
	elif command -v wget >/dev/null 2>&1; then
		wget -q -T 15 -O "$dest" "$url"
	elif command -v fetch >/dev/null 2>&1; then
		fetch -q -T 15 -o "$dest" "$url"
	else
		return 1
	fi
}

release_url() {
	file=$1
	if [ -n "$TAG" ]; then
		echo "https://github.com/$REPO_SLUG/releases/download/$TAG/$file"
	else
		echo "https://github.com/$REPO_SLUG/releases/latest/download/$file"
	fi
}

verify_checksum() {
	bin=$1
	checksums=$2
	[ -s "$checksums" ] || return 0
	expected=$(
		awk -v name="$(basename "$bin")" '$2 == name || $2 == ("*" name) { print $1; exit }' "$checksums"
	)
	[ -n "$expected" ] || {
		warn "checksum for $(basename "$bin") not found in SHA256SUMS; skipping verification"
		return 0
	}
	if command -v sha256sum >/dev/null 2>&1; then
		actual=$(sha256sum "$bin" | awk '{print $1}')
	elif command -v sha256 >/dev/null 2>&1; then
		actual=$(sha256 -q "$bin")
	else
		warn "no sha256sum tool available; skipping checksum verification"
		return 0
	fi
	if [ "$actual" != "$expected" ]; then
		die "checksum mismatch for $(basename "$bin") (expected $expected, got $actual)"
	fi
	echo "Verified SHA256 checksum for $(basename "$bin")."
}

install_binary() {
	bin=$1
	dir=$(dirname "$INSTALL_PATH")
	if [ "$(id -u)" -eq 0 ]; then
		mkdir -p "$dir"
		install -m 0755 "$bin" "$INSTALL_PATH"
	elif (mkdir -p "$dir" && [ -w "$dir" ]) 2>/dev/null; then
		# User-writable prefix (for example --prefix "$HOME/.local"): no sudo.
		install -m 0755 "$bin" "$INSTALL_PATH"
	else
		run_root mkdir -p "$dir"
		run_root install -m 0755 "$bin" "$INSTALL_PATH"
	fi
	echo "Installed $INSTALL_PATH ($("$INSTALL_PATH" --version 2>/dev/null | head -n 1 || echo wpa-tui))"
}

download_and_install_binary() {
	asset="wpa-tui-linux-$ARCH"
	url=$(release_url "$asset")
	checksum_url=$(release_url "SHA256SUMS")

	if [ "$DRY_RUN" -eq 1 ]; then
		echo "Plan: download $url"
		echo "Plan: verify SHA256 using $checksum_url (when available)"
		echo "Plan: install binary to $INSTALL_PATH"
		return 0
	fi

	has_downloader || die "curl, wget or fetch is required to download the release binary"
	say "Downloading $url"
	tmp_dir=$(mktemp -d "${TMPDIR:-/tmp}/wpa-tui.XXXXXX")
	trap 'rm -rf "$tmp_dir"' EXIT HUP INT TERM
	if ! download_file "$url" "$tmp_dir/$asset"; then
		rm -rf "$tmp_dir"
		trap - EXIT HUP INT TERM
		warn "could not download the release binary"
		if [ "$FORCE_SOURCE" -eq 0 ]; then
			warn "falling back to building from source"
			build_and_install_source
			return 0
		fi
		die "failed to download $url"
	fi
	[ -s "$tmp_dir/$asset" ] || die "downloaded file is empty: $url"
	if download_file "$checksum_url" "$tmp_dir/SHA256SUMS" 2>/dev/null; then
		verify_checksum "$tmp_dir/$asset" "$tmp_dir/SHA256SUMS"
	else
		warn "SHA256SUMS not available for this release; skipping checksum verification"
	fi
	install_binary "$tmp_dir/$asset"
}

clone_source() {
	if [ -n "$REPO_ROOT" ]; then
		return 0
	fi
	command -v git >/dev/null 2>&1 || die "git is required to build from source (or install git with: xbps-install -Sy git)"
	tmp_dir=$(mktemp -d "${TMPDIR:-/tmp}/wpa-tui-src.XXXXXX")
	trap 'rm -rf "$tmp_dir"' EXIT HUP INT TERM
	say "Cloning https://github.com/$REPO_SLUG.git"
	if [ -n "$TAG" ]; then
		git clone --depth 1 --branch "$TAG" "$REPO_URL" "$tmp_dir/wpa-tui" >/dev/null 2>&1 || \
			die "failed to clone tag $TAG"
	else
		git clone --depth 1 "$REPO_URL" "$tmp_dir/wpa-tui" >/dev/null 2>&1 || \
			die "failed to clone $REPO_URL"
	fi
	REPO_ROOT="$tmp_dir/wpa-tui"
}

build_and_install_source() {
	if [ "$DRY_RUN" -eq 1 ]; then
		if [ -n "$REPO_ROOT" ]; then
			echo "Plan: build $REPO_ROOT/cmd/wpa-tui with CGO_ENABLED=0"
		else
			if [ -n "$TAG" ]; then
				echo "Plan: clone $REPO_URL (tag $TAG)"
			else
				echo "Plan: clone $REPO_URL"
			fi
			echo "Plan: build ./cmd/wpa-tui with CGO_ENABLED=0"
		fi
		echo "Plan: install binary to $INSTALL_PATH"
		return 0
	fi

	if ! command -v go >/dev/null 2>&1; then
		die "go is not available after package installation"
	fi
	clone_source
	[ -f "$REPO_ROOT/go.mod" ] && [ -d "$REPO_ROOT/cmd/wpa-tui" ] || \
		die "source checkout is missing go.mod or cmd/wpa-tui"

	version="${TAG:-}"
	if [ -z "$version" ]; then
		version=$(git -C "$REPO_ROOT" describe --tags --always --dirty 2>/dev/null || echo dev)
	fi
	commit=$(git -C "$REPO_ROOT" rev-parse --short HEAD 2>/dev/null || echo unknown)
	date=$(date -u +%Y-%m-%dT%H:%M:%SZ)

	say "Building wpa-tui from source (version=$version commit=$commit)"
	build_dir=$(mktemp -d "${TMPDIR:-/tmp}/wpa-tui-build.XXXXXX")
	trap 'rm -rf "$build_dir" ${tmp_dir:-}' EXIT HUP INT TERM
	(
		cd "$REPO_ROOT"
		CGO_ENABLED=0 go build -trimpath \
			-ldflags "-s -w -X main.version=$version -X main.commit=$commit -X main.date=$date" \
			-o "$build_dir/wpa-tui" ./cmd/wpa-tui
	)
	install_binary "$build_dir/wpa-tui"
}

confirm() {
	if [ "$ASSUME_YES" -eq 1 ]; then
		return 0
	fi
	answer=""
	if [ -r /dev/tty ] && [ -w /dev/tty ]; then
		printf 'Continue with installation? [y/N] ' >/dev/tty
		IFS= read -r answer </dev/tty || answer=""
	else
		# When piped from curl without a terminal, never hang or read the
		# rest of the script as the answer.
		die "no terminal available for confirmation; re-run with --yes (e.g. ... | sh -s -- --yes)"
	fi
	case "$answer" in
	y|Y|yes|YES) ;;
	*) echo "Aborted."; exit 1 ;;
	esac
}

main() {
	detect_repo_root
	detect_arch
	if [ "$FORCE_SOURCE" -eq 0 ] && [ "$FORCE_BINARY" -eq 0 ] && [ -n "$REPO_ROOT" ]; then
		MODE="source"
	fi
	if [ "$FORCE_SOURCE" -eq 1 ] || [ "$MODE" = "source" ]; then
		MODE="source"
	else
		MODE="binary"
	fi

	require_void
	print_warning
	warn_conflicts

	command_package wpa_supplicant wpa_supplicant
	command_package wpa_cli wpa_supplicant
	command_package dhcpcd dhcpcd
	command_package iw iw
	command_package ip iproute2
	command_package rfkill util-linux
	command_package sv runit
	command_package hostname inetutils-hostname
	if [ "$MODE" = "source" ]; then
		command_package go go
		if [ -z "$REPO_ROOT" ]; then
			command_package git git
		fi
	else
		if ! has_downloader; then
			# Prefer curl for downloading; fetch is a fallback if present.
			add_package curl curl
		fi
	fi

	check_repository_packages

	if [ -n "$MISSING_PACKAGES" ]; then
		echo "Packages to install with xbps-install: $MISSING_PACKAGES"
	else
		echo "All required packages are already installed."
	fi

	if [ "$DRY_RUN" -eq 0 ]; then
		confirm
	fi

	if [ -n "$MISSING_PACKAGES" ]; then
		if [ "$DRY_RUN" -eq 1 ]; then
			echo "Plan: xbps-install -Sy $MISSING_PACKAGES (as root)"
		else
			# Dry-run first so a missing package or broken repository stops
			# the transaction before anything is installed.
			if ! run_root xbps-install -Sn $MISSING_PACKAGES; then
				die "dependency resolution failed; nothing was installed"
			fi
			run_root xbps-install -Sy $MISSING_PACKAGES
		fi
	fi

	if [ "$DRY_RUN" -eq 1 ]; then
		if [ "$MODE" = "source" ]; then
			build_and_install_source
		else
			download_and_install_binary
		fi
		echo "Dry-run complete."
		return 0
	fi

	verify_runtime_dependencies
	if [ "$MODE" = "source" ]; then
		build_and_install_source
	else
		download_and_install_binary
	fi

	if [ ! -e /var/service/wpa_supplicant ]; then
		echo "Next step: enable wpa_supplicant: ln -s /etc/sv/wpa_supplicant /var/service/"
	fi
	if [ ! -e /var/service/dhcpcd ]; then
		echo "Next step: enable dhcpcd: ln -s /etc/sv/dhcpcd /var/service/"
	fi
	echo "Run: sudo $INSTALL_PATH"
}

main "$@"
