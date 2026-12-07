// SPDX-License-Identifier: AGPL-3.0-or-later

package httpapi

import (
	"net/http"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/httpjson"
)

// WriteJSON writes v as a JSON response with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) { httpjson.Write(w, status, v) }

// WriteError writes the API's single error shape. message must be safe to show
// to clients: never pass raw internal error text.
func WriteError(w http.ResponseWriter, status int, code, message string) {
	httpjson.Error(w, status, code, message)
}

// decode reads a JSON request body (size-limited, unknown fields rejected) and
// writes the error response itself when it returns false.
func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	return httpjson.DecodeOrError(w, r, dst, httpjson.MaxBodyBytes)
}
