#!/usr/bin/env bash
set -euo pipefail

# Preserve the runner's APT repositories and signing configuration, except for
# the Microsoft package source, which is not needed by these CI jobs.
if [[ $# -eq 0 ]]; then
  echo "Usage: $0 command [arguments...]" >&2
  exit 2
fi
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
chmod 755 "$work"
eval "$(apt-config shell source_list Dir::Etc::sourcelist/f source_parts Dir::Etc::sourceparts/d)"
python3 - "$work" "${source_list:-/etc/apt/sources.list}" "${source_parts:-/etc/apt/sources.list.d}" <<'PY'
from pathlib import Path
import re
import sys
from urllib.parse import urlsplit

work, source_list, source_parts = map(Path, sys.argv[1:])
parts = work / "sources.list.d"
parts.mkdir()

def microsoft(uri):
    return urlsplit(uri).hostname == "packages.microsoft.com"

def filtered(text, deb822):
    if not deb822:
        return "".join(line for line in text.splitlines(keepends=True)
                       if not (re.match(r"^\s*deb(?:-src)?\s", line)
                               and any(microsoft(uri) for uri in line.split("#", 1)[0].split()
                                       if uri.startswith(("http://", "https://")))))
    result = []
    for stanza in re.split(r"\n[ \t]*\n", text):
        field = re.search(r"^URIs:[^\n]*(?:\n[ \t][^\n]*)*", stanza, re.M | re.I)
        if field:
            uris = field.group().split(":", 1)[1].split()
            kept = [uri for uri in uris if not microsoft(uri)]
            if len(kept) != len(uris):
                if not kept:
                    continue
                stanza = stanza[:field.start()] + "URIs: " + " ".join(kept) + stanza[field.end():]
        result.append(stanza)
    return "\n\n".join(result)

(work / "sources.list").write_text(filtered(source_list.read_text(), False) if source_list.is_file() else "")
if source_parts.is_dir():
    for source in sorted(source_parts.iterdir()):
        if source.is_file() and re.fullmatch(r"[A-Za-z0-9_.-]+\.(list|sources)", source.name):
            (parts / source.name).write_text(filtered(source.read_text(), source.suffix == ".sources"))
PY
cat > "$work/apt.conf" <<EOF
Dir::Etc::sourcelist "$work/sources.list";
Dir::Etc::sourceparts "$work/sources.list.d";
Acquire::Retries "3";
Acquire::http::Timeout "30";
Acquire::https::Timeout "30";
EOF
sudo env "PATH=$PATH" "APT_CONFIG=$work/apt.conf" DEBIAN_FRONTEND=noninteractive "$@"
