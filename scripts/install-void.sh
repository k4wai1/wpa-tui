#!/bin/sh
# Installer for wpa-tui on Void Linux.
# Installs missing packages with xbps, verifies dependencies, then builds and
# installs the latest binary from this repository.
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH= cd -- "$SCRIPT_DIR/.." && pwd)
PREFIX="${WPA_TUI_PREFIX:-/usr/local}"
ASSUME_YES=0
DRY_RUN=0
MISSING_PACKAGES=""

usage() {
	cat <<'EOF'
Usage: scripts/install-void.sh [options]

Options:
  -y, --yes          Do not ask for confirmation.
      --dry-run      Show the plan without installing or modifying anything.
      --prefix DIR   Install prefix (default: /usr/local; env: WPA_TUI_PREFIX).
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

print_warning() {
	cat <<'EOF'
WARNING: read before continuing
--------------------------------
wpa-tui uses wpa_supplicant in the background (with wpa_cli, dhcpcd, iw,
rfkill and ip). It DOES NOT use NetworkManager, iwd or ConnMan. Running it
while another network manager controls the interface can conflict with the
active connection.

This installer runs xbps-install as root and installs the latest wpa-tui
binary from this repository. It does not rewrite Wi-Fi profiles itself, but
using wpa-tui and wpa_supplicant can change your network configuration and
services, and in the worst case leave you without connectivity. Back up
/etc/wpa_supplicant, /etc/dhcpcd.conf and /etc/resolv.conf first.

Runtime tools: wpa_supplicant, wpa_cli, dhcpcd, iw, ip, rfkill, sv, hostname.
Build tool: go (installed from Void repositories if missing).
EOF
	if [ "$DRY_RUN" -eq 1 ]; then
		echo "Dry-run mode: no packages or files will be changed."
	fi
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

require_repository_checkout() {
	[ -f "$REPO_ROOT/go.mod" ] && [ -d "$REPO_ROOT/cmd/wpa-tui" ] || \
		die "run this script from the wpa-tui repository checkout (missing go.mod or cmd/wpa-tui)"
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

build_and_install() {
	if ! command -v go >/dev/null 2>&1; then
		die "go is not available after package installation"
	fi

	version="${WPA_TUI_VERSION:-}"
	if [ -z "$version" ]; then
		version=$(git -C "$REPO_ROOT" describe --tags --always --dirty 2>/dev/null || echo dev)
	fi
	commit=$(git -C "$REPO_ROOT" rev-parse --short HEAD 2>/dev/null || echo unknown)
	date=$(date -u +%Y-%m-%dT%H:%M:%SZ)

	if [ "$DRY_RUN" -eq 1 ]; then
		echo "Plan: build $REPO_ROOT/cmd/wpa-tui with CGO_ENABLED=0 (version=$version commit=$commit)"
		echo "Plan: install binary to $INSTALL_PATH"
		return 0
	fi

	tmp_bin=$(mktemp "${TMPDIR:-/tmp}/wpa-tui.XXXXXX")
	trap 'rm -f "$tmp_bin"' EXIT HUP INT TERM
	(
		cd "$REPO_ROOT"
		CGO_ENABLED=0 go build -trimpath \
			-ldflags "-s -w -X main.version=$version -X main.commit=$commit -X main.date=$date" \
			-o "$tmp_bin" ./cmd/wpa-tui
	)
	run_root mkdir -p "$(dirname "$INSTALL_PATH")"
	run_root install -m 0755 "$tmp_bin" "$INSTALL_PATH"
	echo "Installed $INSTALL_PATH"
}

main() {
	require_void
	require_repository_checkout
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
	command_package go go

	check_repository_packages

	if [ -n "$MISSING_PACKAGES" ]; then
		echo "Packages to install with xbps-install: $MISSING_PACKAGES"
	else
		echo "All required packages are already installed."
	fi

	if [ "$ASSUME_YES" -eq 0 ]; then
		printf 'Continue with installation? [y/N] '
		answer=""
		IFS= read -r answer || true
		case "$answer" in
		y|Y|yes|YES) ;;
		*) echo "Aborted."; exit 1 ;;
		esac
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
		if command -v go >/dev/null 2>&1; then
			verify_runtime_dependencies
		fi
		build_and_install
		echo "Dry-run complete."
		return 0
	fi

	verify_runtime_dependencies
	build_and_install

	if [ ! -e /var/service/wpa_supplicant ]; then
		echo "Next step: enable wpa_supplicant: ln -s /etc/sv/wpa_supplicant /var/service/"
	fi
	if [ ! -e /var/service/dhcpcd ]; then
		echo "Next step: enable dhcpcd: ln -s /etc/sv/dhcpcd /var/service/"
	fi
	echo "Run: sudo $INSTALL_PATH"
}

main "$@"
