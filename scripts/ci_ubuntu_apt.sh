#!/usr/bin/env bash
set -euo pipefail

# Use the Ubuntu archive keyring and an isolated package source configuration.
# Hosted runner images may use either deb822 sources or traditional lists.
if [[ $# -eq 0 ]]; then
  echo "Usage: $0 command [arguments...]" >&2
  exit 2
fi
. /etc/os-release
if [[ ${ID:-} != ubuntu || ${VERSION_CODENAME:-} != noble ]]; then
  echo "This CI installer requires Ubuntu 24.04" >&2
  exit 1
fi
arch=$(dpkg --print-architecture)
case "$arch" in
  amd64)
    archive=https://archive.ubuntu.com/ubuntu
    security=https://security.ubuntu.com/ubuntu
    if [[ -r /etc/apt/apt-mirrors.txt ]]; then
      archive=mirror+file:/etc/apt/apt-mirrors.txt
      security=$archive
    fi
    ;;
  arm64)
    archive=https://ports.ubuntu.com/ubuntu-ports
    security=$archive
    ;;
  *) echo "Unsupported Ubuntu architecture: $arch" >&2; exit 1 ;;
esac
keyring=/usr/share/keyrings/ubuntu-archive-keyring.gpg
if [[ ! -r "$keyring" ]]; then
  echo "Ubuntu archive signing keyring not found" >&2
  exit 1
fi
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
chmod 755 "$work"
components='main restricted universe multiverse'
for suite in noble noble-updates noble-backports; do
  printf 'deb [arch=%s signed-by=%s] %s %s %s\n' "$arch" "$keyring" "$archive" "$suite" "$components"
done > "$work/ubuntu.list"
printf 'deb [arch=%s signed-by=%s] %s noble-security %s\n' "$arch" "$keyring" "$security" "$components" >> "$work/ubuntu.list"
cat > "$work/apt.conf" <<EOF
Dir::Etc::sourcelist "$work/ubuntu.list";
Dir::Etc::sourceparts "-";
Acquire::Retries "3";
Acquire::http::Timeout "30";
Acquire::https::Timeout "30";
EOF
sudo env "PATH=$PATH" "APT_CONFIG=$work/apt.conf" DEBIAN_FRONTEND=noninteractive "$@"
