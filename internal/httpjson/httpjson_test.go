// SPDX-License-Identifier: AGPL-3.0-or-later

package httpjson

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecode(t *testing.T) {
	type body struct {
		Name string `json:"name"`
		N    int    `json:"n"`
	}
	cases := []struct {
		name, ct, body string
		limit          int64
		status         int
		code           string
	}{
		{"ok", "application/json", `{"name":"x","n":1}`, 0, 0, ""},
		{"ok charset", "application/json; charset=utf-8", `{"name":"x"}`, 0, 0, ""},
		{"wrong content type", "text/plain", `{"name":"x"}`, 0, 415, "unsupported_media_type"},
		{"form content type", "application/x-www-form-urlencoded", `name=x`, 0, 415, "unsupported_media_type"},
		{"unknown field", "application/json", `{"name":"x","admin":true}`, 0, 400, "unknown_field"},
		{"empty", "application/json", ``, 0, 400, "invalid_json"},
		{"syntax", "application/json", `{"name":`, 0, 400, "invalid_json"},
		{"type", "application/json", `{"n":"x"}`, 0, 400, "invalid_json"},
		{"trailing", "application/json", `{"name":"x"}{"name":"y"}`, 0, 400, "invalid_json"},
		{"too large", "application/json", `{"name":"` + strings.Repeat("a", 100) + `"}`, 50, 413, "body_too_large"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", tc.ct)
			var dst body
			err := Decode(httptest.NewRecorder(), r, &dst, tc.limit)
			if tc.status == 0 {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var de *DecodeError
			if !errors.As(err, &de) || de.Status != tc.status || de.Code != tc.code {
				t.Fatalf("err = %+v", err)
			}
		})
	}
}

func TestErrorShape(t *testing.T) {
	rec := httptest.NewRecorder()
	Error(rec, http.StatusTeapot, "x_code", "Safe message.")
	if rec.Code != 418 || strings.TrimSpace(rec.Body.String()) != `{"error":{"code":"x_code","message":"Safe message."}}` {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}
