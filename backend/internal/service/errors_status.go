package service

import "net/http"

// Unavailable reports a dependency that cannot serve the request (503),
// e.g. Keycloak for user management.
func Unavailable(code, format string, args ...any) *Error {
	return newErr(http.StatusServiceUnavailable, code, format, args...)
}

// Gone is 410: the thing existed but is dead for good (an expired pair code, D-194).
func Gone(code, format string, args ...any) *Error {
	return newErr(http.StatusGone, code, format, args...)
}
