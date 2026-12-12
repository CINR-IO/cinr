#!/usr/bin/env bash
# Installs two third-party TV skills (both MIT) into .claude/skills, at reviewed commits.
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

install_skill() { # name source-directory licence-file
  if [ -e "$dest/$1" ]; then
    echo "Skipping $1: already installed"
    return
  fi
  mkdir -p "$dest/$1"
  cp -R "$2/." "$dest/$1/"
  rm -rf "$dest/$1/.git"
  cp "$3" "$dest/$1/LICENSE"
  echo "Installed $1"
}

fetch https://github.com/callstackincubator/agent-skills 59e9d17446a248b21d86f078fcd0bd2d36db1ca4 "$tmp/callstack"
install_skill react-native-tv-best-practices \
  "$tmp/callstack/skills/react-native-tv-best-practices" "$tmp/callstack/LICENSE"

fetch https://github.com/asdf17128/webos-tv-app-skill ba5b96139700cd23d28c5d7f2696811c712f694b "$tmp/webos"
install_skill webos-tv-app "$tmp/webos" "$tmp/webos/LICENSE"

cat <<'NOTE'

Samsung's Tizen plugin is separate, because it installs tools and hooks on your machine.
Read its setup script first. Needs Node.js 22+.

  git clone https://github.com/Samsung/tizen-agent-skills.git
  cd tizen-agent-skills && git checkout 6d7320c3368b4d7300be4e5ccc24aa041d9973f7
  cd tizen-sdk-skills && bash common/setup/setup.sh --harness claude
NOTE
