// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package ci

import (
	"fmt"
	"strings"
)

// summaryFileLimit caps the file list in a job summary, which GitHub limits
// to 1 MiB per step.
const summaryFileLimit = 200

// Summary is the Markdown job summary of a run over files, the change c's,
// that exited with code. It always states how many files were checked: a run
// over none passes too, and only the count tells the two apart.
func Summary(c Change, files []string, code int) string {
	var b strings.Builder
	b.WriteString("### pre-commit-ci\n\n")
	if code == 0 {
		b.WriteString("✅ Hooks passed.\n\n")
	} else {
		b.WriteString("❌ Hooks failed. The log shows each finding, and the diff any fixer would have made; " +
			"CI fixes nothing, so fix them locally (the same hooks run on commit).\n\n")
	}
	fmt.Fprintf(&b, "Checked **%d %s** changed between `%s` (merge base with %s) and `%s`.\n",
		len(files), plural(len(files), "file", "files"), short(c.Base), c.Why, short(c.Head))
	if len(files) == 0 {
		return b.String()
	}

	b.WriteString("\n<details><summary>Files</summary>\n\n")
	for i, f := range files {
		if i == summaryFileLimit {
			fmt.Fprintf(&b, "- …and %d more\n", len(files)-summaryFileLimit)
			break
		}
		fmt.Fprintf(&b, "- `%s`\n", f)
	}
	b.WriteString("\n</details>\n")
	return b.String()
}
