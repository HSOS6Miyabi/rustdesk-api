#!/usr/bin/env bash
set -euo pipefail

# GitHub-hosted Ubuntu runners also configure third-party package repositories.
# These jobs need only Ubuntu packages; keep APT restricted to the runner's
# signed Ubuntu sources for dependency installation.
sources=/etc/apt/sources.list.d/ubuntu.sources
if [[ ! -r "$sources" ]]; then
  echo "Ubuntu package source configuration not found: $sources" >&2
  exit 1
fi
if [[ $# -eq 0 ]]; then
  echo "Usage: $0 command [arguments...]" >&2
  exit 2
fi

config=$(mktemp)
trap 'rm -f "$config"' EXIT
cat > "$config" <<EOF
Dir::Etc::sourcelist "$sources";
Dir::Etc::sourceparts "-";
Acquire::Retries "3";
Acquire::http::Timeout "30";
Acquire::https::Timeout "30";
EOF

sudo env "PATH=$PATH" "APT_CONFIG=$config" DEBIAN_FRONTEND=noninteractive "$@"
