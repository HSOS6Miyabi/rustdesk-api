#!/usr/bin/env bash
set -euo pipefail

prefix='v3.0.0-api.'
version_pattern='^v3\.0\.0-api\.(0|[1-9][0-9]{0,8})$'

highest=-1
while IFS= read -r candidate; do
  if [[ "$candidate" =~ $version_pattern ]]; then
    number=${BASH_REMATCH[1]}
    if (( number > highest )); then highest=$number; fi
  fi
done < <(git tag --list "${prefix}*")

latest=true
if [[ "$GITHUB_REF_TYPE" == tag ]]; then
  tag=$GITHUB_REF_NAME
  if [[ ! "$tag" =~ $version_pattern ]]; then
    echo "Invalid API release tag: $tag" >&2
    exit 1
  fi
  number=${BASH_REMATCH[1]}
  if [[ "$(git rev-parse --verify "refs/tags/${tag}^{commit}")" != "$GITHUB_SHA" ]]; then
    echo "The release tag does not point to the checked-out commit" >&2
    exit 1
  fi
  if (( number < highest )); then latest=false; fi
else
  approved=$(tr -d '\r\n' < .release-version)
  if [[ ! "$approved" =~ $version_pattern ]]; then
    echo "Invalid API release version: $approved" >&2
    exit 1
  fi
  floor=${BASH_REMATCH[1]}
  number=$(( highest + 1 > floor ? highest + 1 : floor ))
  if (( highest >= 0 )); then
    previous=$(git rev-parse --verify "refs/tags/${prefix}${highest}^{commit}")
    if [[ "$previous" == "$GITHUB_SHA" ]]; then
      if (( highest >= floor )); then number=$highest; fi
    elif git merge-base --is-ancestor "$GITHUB_SHA" "$previous"; then
      echo "A newer commit already has an API release tag; skipping this older run."
      exit 0
    fi
  fi
  tag="${prefix}${number}"
  if [[ ! "$tag" =~ $version_pattern ]]; then
    echo "API release version exceeds the supported range" >&2
    exit 1
  fi
  if git show-ref --verify --quiet "refs/tags/$tag"; then
    if [[ "$(git rev-parse --verify "refs/tags/${tag}^{commit}")" != "$GITHUB_SHA" ]]; then
      echo "The release tag already points to a different commit" >&2
      exit 1
    fi
  else
    git push origin "$GITHUB_SHA:refs/tags/$tag"
  fi
fi

printf 'tag=%s\nlatest=%s\n' "$tag" "$latest" >> "$GITHUB_OUTPUT"
