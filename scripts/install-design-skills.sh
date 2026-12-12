#!/usr/bin/env bash
# Installs two third-party web design skills (both MIT) into .claude/skills, at reviewed commits.
# Run from anywhere inside the CINR repository. Needs git.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
dest="$root/.claude/skills"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

fetch() { # url commit directory
  git init -q "$3"
  git -C "$3" fetch -q --depth 1 "$1" "$2"
  git -C "$3" checkout -q FETCH_HEAD
}

# Feel like an app on a phone: safe areas, tap targets, input zoom, scroll.
if [ -e "$dest/mobile-native" ]; then
  echo "Skipping mobile-native: already installed"
else
  fetch https://github.com/emilkowalski/skills 8191efe18fc813cc77854c0b7dc10960d18130fa "$tmp/emil"
  mkdir -p "$dest/mobile-native"
  cp "$tmp/emil/skills/mobile-native/SKILL.md" "$tmp/emil/LICENSE" "$dest/mobile-native/"
  echo "Installed mobile-native"
fi

# Review checklist for accessibility, forms, motion and performance.
if [ -e "$dest/web-interface-guidelines" ]; then
  echo "Skipping web-interface-guidelines: already installed"
else
  fetch https://github.com/vercel-labs/web-interface-guidelines 434b7f91364665f2f733b310ec54809bf8f37937 "$tmp/vercel"
  mkdir -p "$dest/web-interface-guidelines"
  cp "$tmp/vercel/LICENSE" "$dest/web-interface-guidelines/"
  {
    printf -- '---\nname: web-interface-guidelines\ndescription: Use when reviewing CINR web screens for accessibility, forms, motion and performance.\n---\n\n'
    sed '1,/^---$/d' "$tmp/vercel/command.md" | sed '1,/^---$/d'
  } > "$dest/web-interface-guidelines/SKILL.md"
  echo "Installed web-interface-guidelines"
fi
