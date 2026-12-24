// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

// Command pre-commit-ci runs a repository's pre-commit hooks on the change a
// CI job checked out, the way a local commit would see it, and fails when
// they fail. It fixes nothing. See internal/ci.
package main

import (
	"os"

	"github.com/blairham/go-pre-commit/v4/internal/ci"
	"github.com/blairham/go-pre-commit/v4/internal/cli"
)

// Build-time variables set via ldflags, as for pre-commit itself.
var (
	commit = "none"
	date   = "unknown"
)

func main() {
	os.Exit(ci.Main(os.Args[1:], os.Getenv, cli.BuildInfo{Commit: commit, Date: date}))
}
