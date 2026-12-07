// SPDX-License-Identifier: AGPL-3.0-or-later

// Package httpjson holds the JSON response and request helpers shared by the
// HTTP API and the middleware in other packages (auth), so every error uses
// the same shape: {"error": {"code": "...", "message": "..."}}.
package httpjson

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
)

// MaxBodyBytes is the default request body limit for JSON endpoints.
const MaxBodyBytes = 64 << 10

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Write writes v as a JSON response with the given status.
func Write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Debug("write json response", "err", err)
	}
}

// Error writes the API's single error shape. message must be safe to show to
// clients: never pass raw internal error text.
func Error(w http.ResponseWriter, status int, code, message string) {
	Write(w, status, errorBody{Error: errorDetail{Code: code, Message: message}})
}

// DecodeError is a client error from Decode. Status, Code and Message are safe
// to send as-is.
type DecodeError struct {
	Status  int
	Code    string
	Message string
}

func (e *DecodeError) Error() string { return e.Message }

// Decode reads one JSON object from the request body into dst. It requires a
// JSON content type, limits the body to maxBytes (MaxBodyBytes when 0),
// rejects unknown fields and trailing data. Errors are *DecodeError.
func Decode(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	if maxBytes <= 0 {
		maxBytes = MaxBodyBytes
	}
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		return &DecodeError{http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type must be application/json."}
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var tooBig *http.MaxBytesError
		var syntaxErr *json.SyntaxError
		var typeErr *json.UnmarshalTypeError
		switch {
		case errors.As(err, &tooBig):
			return &DecodeError{http.StatusRequestEntityTooLarge, "body_too_large", "Request body is too large."}
		case errors.Is(err, io.EOF):
			return &DecodeError{http.StatusBadRequest, "invalid_json", "Request body must not be empty."}
		case errors.As(err, &syntaxErr), errors.Is(err, io.ErrUnexpectedEOF):
			return &DecodeError{http.StatusBadRequest, "invalid_json", "Request body is not valid JSON."}
		case errors.As(err, &typeErr) && typeErr.Field != "":
			return &DecodeError{http.StatusBadRequest, "invalid_json", fmt.Sprintf("Field %q has the wrong type.", typeErr.Field)}
		default:
			var unknown string
			if _, scanErr := fmt.Sscanf(err.Error(), "json: unknown field %q", &unknown); scanErr == nil {
				return &DecodeError{http.StatusBadRequest, "unknown_field", fmt.Sprintf("Unknown field %q.", unknown)}
			}
			return &DecodeError{http.StatusBadRequest, "invalid_json", "Request body is not valid JSON."}
		}
	}
	if dec.More() {
		return &DecodeError{http.StatusBadRequest, "invalid_json", "Request body must contain a single JSON object."}
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return &DecodeError{http.StatusBadRequest, "invalid_json", "Request body must contain a single JSON object."}
	}
	return nil
}

// DecodeOrError decodes like Decode and, on failure, writes the error response
// and returns false.
func DecodeOrError(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) bool {
	if err := Decode(w, r, dst, maxBytes); err != nil {
		var de *DecodeError
		if errors.As(err, &de) {
			Error(w, de.Status, de.Code, de.Message)
		} else {
			Error(w, http.StatusBadRequest, "invalid_json", "Request body is not valid JSON.")
		}
		return false
	}
	return true
}
