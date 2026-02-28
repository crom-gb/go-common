package main

import (
	"errors"
	"fmt"

	apperror "go-common/error"
)

// Package-level sentinel errors — define once, compare anywhere.
var (
	ErrUserNotFound = apperror.New("user.not_found", "user was not found", nil)
	ErrUnauthorized = apperror.New("auth.unauthorized", "authentication required", nil)
)

// HTTPBody is an example wire-format struct for HTTP JSON responses.
type HTTPBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func main() {
	fmt.Println("=== sentinel comparison via errors.Is ===")
	demoSentinel()

	fmt.Println("\n=== wrapping a root cause ===")
	demoWrapped()

	fmt.Println("\n=== Response: format a known *AppError ===")
	demoResponse()

	fmt.Println("\n=== ResponseFrom: format an arbitrary error ===")
	demoResponseFrom()
}

// demoSentinel shows that errors.Is matches by Code, not pointer identity.
func demoSentinel() {
	err := findUser(42)

	if errors.Is(err, ErrUserNotFound) {
		fmt.Println("caught: user not found (matched by Code)")
	}

	// Wrap it in another AppError — Is still walks the chain.
	wrapped := apperror.New("db.query_failed", "query failed", err)
	if errors.Is(wrapped, ErrUserNotFound) {
		fmt.Println("chain walk: ErrUserNotFound found inside db.query_failed")
	}
}

// demoWrapped shows Newf and the formatted Error() string.
func demoWrapped() {
	root := errors.New("connection refused")
	err := apperror.Newf("db.connect_failed", root, "cannot connect to host %s", "db.internal")
	fmt.Println("error string:", err.Error())
	fmt.Println("root cause:  ", errors.Unwrap(err))
}

// demoResponse shows Response[T] when you already hold an *AppError.
func demoResponse() {
	ae := apperror.New("order.invalid_state", "order is already closed", nil)

	body := apperror.Response(ae, func(e *apperror.AppError) HTTPBody {
		return HTTPBody{Code: string(e.Code), Message: e.Message}
	})
	fmt.Printf("HTTP body: %+v\n", body)
}

// demoResponseFrom shows ResponseFrom[T] when you have an arbitrary error.
func demoResponseFrom() {
	// Case 1: error IS an AppError somewhere in the chain.
	err := apperror.New("payment.declined", "card was declined", errors.New("insufficient funds"))
	body1 := apperror.ResponseFrom(err, func(e *apperror.AppError) HTTPBody {
		return HTTPBody{Code: string(e.Code), Message: e.Message}
	})
	fmt.Printf("known error   -> %+v\n", body1)

	// Case 2: plain error — ResponseFrom synthesises an "internal" AppError.
	plain := errors.New("unexpected nil pointer")
	body2 := apperror.ResponseFrom(plain, func(e *apperror.AppError) HTTPBody {
		return HTTPBody{Code: string(e.Code), Message: e.Message}
	})
	fmt.Printf("unknown error -> %+v\n", body2)
}

// findUser simulates a repository function returning a sentinel error.
func findUser(_ int) error {
	return ErrUserNotFound
}
