#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Blair Hamilton
# SPDX-License-Identifier: Apache-2.0
#
# Writes the key the composite actions cache hook environments under to
# $GITHUB_OUTPUT as `key`.
#
#   CONFIG_HASH  hashFiles() of the .pre-commit-config.yaml in use
#
# A hook environment is built against the runner's own interpreters and
# libraries, so one restored onto a different image, architecture or Python is
# broken: a virtualenv made on ubuntu-24.04 fails every import on 26.04
# (#194). Nothing in the old key changed when the image did, and a restore
# that hits never saves, so the broken entry stayed. The key names all of
# them; a hosted image's weekly update is a cold cache.
#
# ImageOS and ImageVersion are read here, in the shell, not as
# `${{ env.ImageOS }}`: the env context holds what a workflow sets, not the
# runner's own environment, so the expression would be empty.
set -euo pipefail

# Hosted runners name their image; a self-hosted one usually does not, and
# then the Python below is what tells two machines apart.
image="${ImageOS:-self-hosted}-${ImageVersion:-unknown}"

# The interpreter the Python backend builds against: the first of these on
# PATH (python first on Windows, where python3 is usually the Store stub).
names="python3 python"
if [ "$RUNNER_OS" = Windows ]; then names="python python3"; fi
py=nopython
for name in $names; do
  if v="$("$name" -c 'import sys; print("%d.%d.%d" % sys.version_info[:3])' 2>/dev/null)"; then
    py="py${v}"
    break
  fi
done

key="go-pre-commit-${RUNNER_OS}-${RUNNER_ARCH}-${image}-${py}-${CONFIG_HASH}"
echo "Hook environment cache key: ${key}"
echo "key=${key}" >> "$GITHUB_OUTPUT"
