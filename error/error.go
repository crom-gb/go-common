package apperror

import "fmt"

// Code is a string identifier for an application-level error condition.
// Use domain-prefixed codes, e.g. "user.not_found", "order.invalid_state".
type Code string

// AppError is a structured application error that carries a machine-readable
// code, a human-readable message, and an optional root cause.
type AppError struct {
	Code    Code
	Message string
	Err     error
}

// New creates a new AppError.
func New(code Code, message string, root error) *AppError {
	return &AppError{Code: code, Message: message, Err: root}
}

// Newf creates a new AppError with a formatted message.
func Newf(code Code, root error, format string, args ...any) *AppError {
	return &AppError{
		Code:    code,
		Message: fmt.Sprintf(format, args...),
		Err:     root,
	}
}

// Error implements the error interface.
func (e *AppError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s: %s", e.Code, e.Message, e.Err.Error())
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Unwrap returns the root cause.
func (e *AppError) Unwrap() error { return e.Err }

// Is reports whether target has the same Code.
func (e *AppError) Is(target error) bool {
	var t *AppError
	if As(target, &t) {
		return e.Code == t.Code
	}
	return false
}

// As walks err chain and sets *target to first *AppError found.
func As(err error, target **AppError) bool {
	for err != nil {
		if ae, ok := err.(*AppError); ok {
			*target = ae
			return true
		}
		type unwrapper interface{ Unwrap() error }
		u, ok := err.(unwrapper)
		if !ok {
			break
		}
		err = u.Unwrap()
	}
	return false
}

// Response formats e using fn.
func Response[T any](e *AppError, fn func(*AppError) T) T {
	return fn(e)
}

// ResponseFrom extracts an *AppError from err and formats it with fn.
func ResponseFrom[T any](err error, fn func(*AppError) T) T {
	var ae *AppError
	if As(err, &ae) {
		return fn(ae)
	}
	return fn(&AppError{
		Code:    "internal",
		Message: "an unexpected error occurred",
		Err:     err,
	})
}
