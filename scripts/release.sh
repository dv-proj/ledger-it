#!/usr/bin/env bash
# Выпуск релиза через GitHub (workflow .github/workflows/release.yml).
#
# CI собирает ЧЕРНОВИК релиза v<версия> при push в ветку release/<версия>.
# Скрипт создает и отправляет эту ветку, ждет сборку и публикует черновик.
#
#   release.sh quick    - все сразу: версия, ветка, ожидание сборки, публикация
#   release.sh prepare  - версия, ветка, файлы описания в tmp/release/v<версия>/
#   release.sh publish  - ожидание сборки, описание из файлов, публикация
#
# Ветка релиза создается от origin/<RELEASE_FROM> (по умолчанию main).
set -euo pipefail

ROOT=$(git rev-parse --show-toplevel)
cd "$ROOT"

FROM_BRANCH=${RELEASE_FROM:-main}
STATE_DIR="$ROOT/tmp/release"
WORKFLOW=release.yml

die() { echo "error: $*" >&2; exit 1; }
info() { echo "==> $*"; }

# confirm "вопрос" — да по умолчанию
confirm() {
  local ans
  read -r -p "$1 [Y/n] " ans || die "input aborted"
  [[ -z "$ans" || "$ans" =~ ^[YyДд] ]]
}

check_gh() {
  command -v gh >/dev/null || die "gh not found, run: task install:gh"
  # Нет авторизации — запускаем вход в GitHub и продолжаем после него
  if ! gh auth status >/dev/null 2>&1; then
    echo "GitHub CLI is not logged in. Please log in to GitHub to continue."
    gh auth login --hostname github.com --git-protocol https --web || die "gh auth login failed"
    gh auth status >/dev/null 2>&1 || die "gh is still not authorized"
    info "logged in to GitHub"
  fi
}

repo() { gh repo view --json nameWithOwner --jq .nameWithOwner; }

# Состояние релиза на GitHub: none | draft | published
release_state() {
  local d
  d=$(gh release view "$1" --json isDraft --jq .isDraft 2>/dev/null) || { echo none; return; }
  [[ "$d" == "true" ]] && echo draft || echo published
}

# Версия по умолчанию: тег на коммите-источнике, иначе следующий патч после последнего тега
default_version() {
  local sha=$1 t last
  t=$(git tag --points-at "$sha" --list 'v*.*.*' --sort=-v:refname | head -n1)
  if [[ -n "$t" ]]; then echo "${t#v}"; return; fi
  last=$(git tag --list 'v*.*.*' --sort=-v:refname | head -n1)
  [[ -z "$last" ]] && { echo 0.1.0; return; }
  last=${last#v}
  IFS=. read -r ma mi pa <<<"$last"
  echo "$ma.$mi.$((pa + 1))"
}

# Спрашивает версию, создает и отправляет ветку release/<версия>; печатает версию в $VERSION
start_release() {
  check_gh
  [[ -z "$(git status --porcelain)" ]] || info "working tree has local changes; they are NOT part of the release"
  info "fetching origin"
  git fetch --quiet --tags origin "$FROM_BRANCH"
  local sha def v
  sha=$(git rev-parse "origin/$FROM_BRANCH")
  def=$(default_version "$sha")
  echo "Source: origin/$FROM_BRANCH $(git log -1 --format='%h %s' "$sha")"
  read -r -p "Version [$def]: " v || die "input aborted"
  v=${v:-$def}
  v=${v#v}
  [[ "$v" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "version must be X.Y.Z, got: $v"

  local tag="v$v" st
  st=$(release_state "$tag")
  [[ "$st" != published ]] || die "release $tag is already published"

  local branch="release/$v" remote_sha
  remote_sha=$(git ls-remote --heads origin "$branch" | cut -f1)
  if [[ -n "$remote_sha" && "$remote_sha" != "$sha" ]]; then
    echo "Branch $branch already exists on origin at ${remote_sha:0:7}."
    confirm "Move it to ${sha:0:7} (force push)?" || die "cancelled"
  fi
  confirm "Build release $tag from ${sha:0:7}?" || die "cancelled"

  if [[ "$remote_sha" == "$sha" ]]; then
    info "branch $branch is already at ${sha:0:7}, push skipped"
  else
    git push --force origin "$sha:refs/heads/$branch"
  fi
  VERSION=$v
  SHA=$sha
}

# Ждет запуск workflow для ветки и коммита и следит за ним до конца
wait_build() {
  local v=$1 sha=$2 branch="release/$1" id="" i
  info "waiting for workflow run on $branch"
  for i in $(seq 1 30); do
    id=$(gh run list --workflow "$WORKFLOW" --branch "$branch" --limit 10 \
      --json databaseId,headSha --jq "[.[] | select(.headSha == \"$sha\")][0].databaseId // empty")
    [[ -n "$id" ]] && break
    sleep 5
  done
  [[ -n "$id" ]] || die "workflow run for $branch (${sha:0:7}) not found"
  gh run watch "$id" --exit-status --interval 20 >/dev/null || {
    gh run view "$id" --log-failed | tail -n 40 || true
    die "build failed: $(gh run view "$id" --json url --jq .url)"
  }
  info "build finished"
  [[ "$(release_state "v$v")" == draft ]] || die "draft release v$v not found after build"
}

publish_draft() {
  local tag=$1
  shift
  gh release edit "$tag" --draft=false --latest "$@" >/dev/null
  info "published: $(gh release view "$tag" --json url --jq .url)"
}

cmd_quick() {
  start_release
  wait_build "$VERSION" "$SHA"
  publish_draft "v$VERSION"
}

cmd_prepare() {
  start_release
  local tag="v$VERSION" dir="$STATE_DIR/v$VERSION"
  mkdir -p "$dir"
  echo "$VERSION $SHA" >"$STATE_DIR/current"
  # Описание по умолчанию: заметки GitHub по PR с прошлого релиза
  echo "Ledger It $tag" >"$dir/title.txt"
  gh api "repos/$(repo)/releases/generate-notes" -f tag_name="$tag" -f target_commitish="$SHA" \
    --jq .body >"$dir/notes.md"
  cat <<EOF

Build started in GitHub Actions. Edit the release description if needed:
  $dir/title.txt   - title (one line)
  $dir/notes.md    - notes (markdown)
Then run:  task release:publish
EOF
}

cmd_publish() {
  check_gh
  [[ -f "$STATE_DIR/current" ]] || die "no prepared release, run: task release:prepare"
  local v sha
  read -r v sha <"$STATE_DIR/current"
  local tag="v$v" dir="$STATE_DIR/v$v"
  [[ -f "$dir/notes.md" && -f "$dir/title.txt" ]] || die "description files not found in $dir"
  [[ "$(release_state "$tag")" != published ]] || die "release $tag is already published"
  local title
  title=$(head -n1 "$dir/title.txt")
  [[ -n "$title" ]] || die "empty title in $dir/title.txt"
  echo "Release: $tag (${sha:0:7}), title: $title"
  confirm "Publish?" || die "cancelled"
  wait_build "$v" "$sha"
  publish_draft "$tag" --title "$title" --notes-file "$dir/notes.md"
  rm -f "$STATE_DIR/current"
}

case "${1:-}" in
  quick) cmd_quick ;;
  prepare) cmd_prepare ;;
  publish) cmd_publish ;;
  *) die "usage: $0 quick|prepare|publish" ;;
esac
