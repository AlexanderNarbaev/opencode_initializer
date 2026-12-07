#!/usr/bin/env bash
# check-doc-links.sh — fail on broken relative links in the documentation.
#
# MkDocs resolves a link like `../architecture/index.md` to the localized
# `index.en.md` / `index.ru.md` file, but GitHub renders the raw Markdown and
# every external reader gets a 404. This gate checks that every relative link
# points at a file that exists in the repository.
#
# Rules:
#   - Only relative links are checked (no http/https/mailto/anchors).
#   - A link target may name a file directly, or a directory that contains an
#     index file, or a localized variant (<name>.en.md / <name>.ru.md).
#   - Links inside docs/.archive/ are skipped: that tree is frozen history.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$SCRIPT_DIR"

FAIL=0
BROKEN=0
CHECKED=0

report() {
  echo "BROKEN LINK: $1 -> $2" >&2
  FAIL=$((FAIL + 1))
}

# Collect the markdown links of one file: path | target
collect_links() {
  local file="$1"
  # [text](target) with an optional title: [text](target "title")
  # grep exits 1 when a file has no link, so the pipeline must not fail.
  grep -oE '\]\([^)#][^)]*\)' "$file" 2>/dev/null \
    | sed -E 's/^\]\(//; s/\)$//; s/[[:space:]]+"[^"]*"$//' \
    | while IFS= read -r target; do
        printf '%s\t%s\n' "$file" "$target"
      done
  return 0
}

# Same, but reading many files from stdin (one path per line).
collect_links_stdin() {
  local file
  while IFS= read -r file; do
    [ -f "$file" ] || continue
    collect_links "$file" || true
  done
  return 0
}

# Does the target exist, in any of the accepted forms?
target_exists() {
  local base_dir="$1" target="$2"
  # Strip the fragment and the query string.
  target="${target%%#*}"
  target="${target%%\?*}"
  [ -z "$target" ] && return 0
  case "$target" in
    http://*|https://*|mailto:*|tel:*|ftp://*|/*) return 0 ;;
  esac
  local path="$base_dir/$target"
  if [ -e "$path" ]; then return 0; fi
  # Localized variants: name.md -> name.en.md / name.ru.md, resolved against
  # the base directory of the linking file.
  local stem="${target%.md}"
  for suffix in .en.md .ru.md; do
    [ -e "$base_dir/${stem}${suffix}" ] && return 0
  done
  # A suffix-less name may itself be a localized file: name -> name.en.md
  for suffix in .en .ru; do
    [ -e "$base_dir/${target}${suffix}.md" ] && return 0
  done
  # Directory link: dir/ -> dir/index.md (+ localized)
  if [ -d "$path" ]; then
    for name in index.md index.en.md index.ru.md README.md; do
      [ -e "$path/$name" ] && return 0
    done
  fi
  # Directory link without the trailing slash.
  if [ -d "${path%/}" ]; then
    for name in index.md index.en.md index.ru.md README.md; do
      [ -e "${path%/}/$name" ] && return 0
    done
  fi
  return 1
}

while IFS=$'\t' read -r file target; do
  [ -z "$file" ] && continue
  case "$file" in
    docs/.archive/*) continue ;;
  esac
  CHECKED=$((CHECKED + 1))
  base_dir="$(dirname "$file")"
  if ! target_exists "$base_dir" "$target"; then
    report "$file" "$target"
    BROKEN=$((BROKEN + 1))
  fi
done < <(find docs -name '*.md' -type f -not -path 'docs/.archive/*' | collect_links_stdin)


# README.md and AGENTS.md carry links into docs/ as well.
while IFS=$'\t' read -r file target; do
  [ -z "$file" ] && continue
  CHECKED=$((CHECKED + 1))
  if ! target_exists "." "$target"; then
    report "$file" "$target"
    BROKEN=$((BROKEN + 1))
  fi
done < <(printf '%s\n' README.md README.ru.md AGENTS.md | collect_links_stdin)

if [ "$FAIL" -ne 0 ]; then
  echo "doc-links: FAIL ($BROKEN broken of $CHECKED checked)" >&2
  exit 1
fi
echo "doc-links: OK ($CHECKED links checked, 0 broken)"
