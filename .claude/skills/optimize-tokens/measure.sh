#!/usr/bin/env bash
# Размеры инструкций агента (≈ токены: байты/4 для латиницы, байты/2.5 для кириллицы) и устаревшие ссылки.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

est() { # примерная оценка токенов файла
  local f=$1 b c
  b=$(wc -c <"$f")
  c=$(grep -o '[А-Яа-яЁё]' "$f" 2>/dev/null | wc -l || true)
  echo $(( (b - 2 * c) / 4 + c * 2 / 3 ))
}
row() { printf '%7s B  ~%6s tok  %s\n' "$(wc -c <"$1")" "$(est "$1")" "$1"; }

echo "== always loaded"
for f in CLAUDE.md AGENTS.md; do [ -f "$f" ] && row "$f"; done
mem="$HOME/.claude/projects/$(pwd | sed 's#[/.]#-#g')/memory/MEMORY.md"
[ -f "$mem" ] && row "$mem"
echo "   skill descriptions: $(grep -h '^description:' .claude/skills/*/SKILL.md | wc -c) B"

echo "== on demand (nested AGENTS/CLAUDE, READMEs, skills)"
git ls-files -co --exclude-standard -- '*AGENTS.md' '*CLAUDE.md' '*README*.md' '.claude/skills/*' \
  | grep -v -e '^AGENTS.md$' -e '^CLAUDE.md$' -e node_modules | while read -r f; do row "$f"; done

echo "== largest hand-written sources (candidates for splitting)"
git ls-files -- '*.go' '*.vue' '*.ts' '*.sql' | grep -v -e '^gen/' -e 'api/gen/' -e wailsjs \
  | xargs wc -c | sort -nr | sed -n '2,11p'

echo "== stale references in instruction files"
git ls-files -co --exclude-standard -- '*.md' '.claude/skills/*' | grep -v -e node_modules -e measure.sh \
  | xargs grep -nE 'tasks/TZ|DECISIONS\.md|TZ §|ТЗ §' 2>/dev/null || echo "   none"
