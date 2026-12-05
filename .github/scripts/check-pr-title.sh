#!/usr/bin/env bash
# Refuses a PR title that is not a Conventional Commit header (bd gqlc-23e).
#
# This repo squash-merges with the PR title as the commit subject, and
# release-please (.github/workflows/release.yml) reads those subjects to pick
# the next version and write the changelog. A subject it cannot parse is
# dropped from both without a word, so the shape is enforced here instead.
#
# Usage:  check-pr-title.sh <title>
set -euo pipefail

if [ "$#" -ne 1 ]; then
    echo "usage: $0 <title>" >&2
    exit 2
fi
title="$1"

types='feat|fix|docs|test|ci|chore|refactor|perf|build|revert'
re="^(${types})(\([a-z0-9._/-]+\))?!?: [^ ]"

if [[ "${title}" =~ ${re} ]]; then
    echo "ok: PR title is a Conventional Commit header: ${title}"
    exit 0
fi

echo "error: PR title is not a Conventional Commit header: '${title}'" >&2
echo "       want: <type>[(scope)][!]: <subject>, type one of ${types//|/, }" >&2
echo "       e.g.  fix(fuzz): bound the reference path   feat!: drop the v0 flags" >&2
echo "       The title becomes the squash commit subject, which release-please" >&2
echo "       reads to choose the version. Editing the title re-runs this check." >&2
exit 1
