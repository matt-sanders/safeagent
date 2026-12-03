#!/bin/sh
# safeagent's container entrypoint. Claude Code lives in a host folder shared
# by every Session, mounted at ~/.local/share/claude, so its auto-updates
# survive the container. The launcher link (~/.local/bin/claude) is part of the
# image, though, so point it at the newest installed version before handing
# over to the real command. Installs Claude first if the folder is empty.
versions="$HOME/.local/share/claude/versions"

newest() {
  ls "$versions" 2>/dev/null | grep -E '^[0-9]+(\.[0-9]+)*$' | sort -V | tail -n 1
}

latest=$(newest)
if [ -z "$latest" ]; then
  echo "Claude Code isn't installed in the shared folder yet; installing..." >&2
  curl -fsSL https://claude.ai/install.sh | bash >&2
  latest=$(newest)
fi
if [ -n "$latest" ]; then
  ln -sfn "$versions/$latest" "$HOME/.local/bin/claude"
fi

exec "$@"
