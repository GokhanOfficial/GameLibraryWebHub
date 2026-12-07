// SPDX-License-Identifier: AGPL-3.0-or-later

// Package migrations embeds the goose SQL migrations.
package migrations

import "embed"

// FS holds the migration files at its root.
//
//go:embed *.sql
var FS embed.FS
