// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package ci

import "os"

// LintProbe exists only in a throwaway PR testing blairham/.github#70.
func LintProbe() error { return os.Remove("probe") }
