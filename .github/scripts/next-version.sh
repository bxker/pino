#!/bin/sh
# Prints the version the commits since the last release call for (1.2.3), or nothing if
# none of them changes what people run. Commits say what they are (Conventional Commits):
#
#   feat!: ... or a "BREAKING CHANGE:" line in the body   major
#   feat: ...                                             minor
#   fix, perf, refactor, revert, build, chore(deps)       patch
#   docs, ci, test, style, chore                          no release
#
# With --strict (pull requests) a commit, or $PR_TITLE, of any other form is an error. On
# main it counts as a patch, so a change is never left unreleased.
set -eu

types='feat|fix|perf|refactor|revert|build|chore|docs|ci|test|style'
form="^($types)(\\([^)]+\\))?!?: ."
strict=${1:-}

last=$(git tag --list 'v*' --sort=-v:refname | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | head -n 1 || true)
if [ -n "$last" ]; then
  version=${last#v}
else
  # The last release from before there were tags.
  version=1.0.6
  last=${FIRST_RELEASE:-35a55aadda7ff5e3af9c2c026edd7156915e536b}
fi

if [ "$strict" = --strict ]; then
  bad=$({ git log --no-merges --format=%s "$last..HEAD"; printf '%s\n' "${PR_TITLE:-fix: none}"; } | grep -vE "$form" || true)
  if [ -n "$bad" ]; then
    printf 'These need to start with a type, such as "feat: " or "fix: " (see README, Releases):\n%s\n' "$bad" >&2
    exit 1
  fi
fi

subjects=$(git log --no-merges --format=%s "$last..HEAD")
[ -n "$subjects" ] || exit 0
has() { printf '%s\n' "$subjects" | grep -qE "$1"; }

IFS=. read -r major minor patch <<END
$version
END
if has "^($types)(\\([^)]+\\))?!: " || git log --no-merges --format=%b "$last..HEAD" | grep -qE '^BREAKING[ -]CHANGE: '; then
  echo "$((major + 1)).0.0"
elif has '^feat(\([^)]+\))?: '; then
  echo "$major.$((minor + 1)).0"
elif has '^chore\(deps\): ' || printf '%s\n' "$subjects" | grep -qvE '^(docs|ci|test|style|chore)(\([^)]+\))?: '; then
  echo "$major.$minor.$((patch + 1))"
fi
