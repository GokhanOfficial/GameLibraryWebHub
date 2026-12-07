// SPDX-License-Identifier: AGPL-3.0-or-later

package users

import (
	"database/sql"
	"errors"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/auth"
)

func apierrIsNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }

func asValidation(err error, target **auth.ValidationError) bool { return errors.As(err, target) }
