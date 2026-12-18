package errs

import (
	"net/http"
	"testing"
)

func TestHTTPStatusMappings(t *testing.T) {
	cases := []struct {
		name string
		code Code
		want int
	}{
		{"invalid credentials", CodePasswordWrong, http.StatusUnauthorized},
		{"token invalid", CodeTokenInvalid, http.StatusUnauthorized},
		{"user disabled", CodeUserDisabled, http.StatusForbidden},
		{"request in flight", CodeRequestInFlight, http.StatusConflict},
		{"too many requests", CodeTooManyRequests, http.StatusTooManyRequests},
		{"service unavailable", CodeServiceUnavailable, http.StatusServiceUnavailable},
		{"internal", CodeInternal, http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := HTTPStatus(tc.code); got != tc.want {
				t.Fatalf("HTTPStatus(%d) = %d, want %d", tc.code, got, tc.want)
			}
		})
	}
}
