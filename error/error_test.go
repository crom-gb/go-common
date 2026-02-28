package apperror_test

import (
"errors"
"fmt"
"testing"

apperror "go-common/error"
)

// -- New & Newf ---------------------------------------------------------------

func TestNew(t *testing.T) {
	root := errors.New("root")
	e := apperror.New("user.not_found", "user not found", root)

	if e.Code != "user.not_found" {
		t.Errorf("Code = %q, want %q", e.Code, "user.not_found")
	}
	if e.Message != "user not found" {
		t.Errorf("Message = %q, want %q", e.Message, "user not found")
	}
	if e.Err != root {
		t.Errorf("Err = %v, want %v", e.Err, root)
	}
}

func TestNew_nilRoot(t *testing.T) {
	e := apperror.New("auth.unauthorized", "unauthorized", nil)
	if e.Err != nil {
		t.Errorf("expected nil Err, got %v", e.Err)
	}
}

func TestNewf(t *testing.T) {
	root := errors.New("sql: no rows")
	e := apperror.Newf("db.not_found", root, "user %d not found", 42)

	if e.Code != "db.not_found" {
		t.Errorf("Code = %q, want %q", e.Code, "db.not_found")
	}
	want := "user 42 not found"
	if e.Message != want {
		t.Errorf("Message = %q, want %q", e.Message, want)
	}
	if e.Err != root {
		t.Errorf("Err = %v, want %v", e.Err, root)
	}
}

// -- Error() ------------------------------------------------------------------

func TestError_withRoot(t *testing.T) {
	root := errors.New("connection refused")
	e := apperror.New("db.connect", "cannot connect", root)
	want := "db.connect: cannot connect: connection refused"
	if got := e.Error(); got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func TestError_withoutRoot(t *testing.T) {
	e := apperror.New("not_found", "resource not found", nil)
	want := "not_found: resource not found"
	if got := e.Error(); got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

// -- Unwrap -------------------------------------------------------------------

func TestUnwrap(t *testing.T) {
	root := errors.New("underlying")
	e := apperror.New("some.code", "msg", root)
	if got := errors.Unwrap(e); got != root {
		t.Errorf("Unwrap() = %v, want %v", got, root)
	}
}

func TestUnwrap_nil(t *testing.T) {
	e := apperror.New("some.code", "msg", nil)
	if got := errors.Unwrap(e); got != nil {
		t.Errorf("Unwrap() = %v, want nil", got)
	}
}

// -- Is -----------------------------------------------------------------------

func TestIs_sameCode(t *testing.T) {
	sentinel := apperror.New("user.not_found", "user not found", nil)
	returned := apperror.New("user.not_found", "different message", nil)

	if !errors.Is(returned, sentinel) {
		t.Error("errors.Is: expected true for same Code")
	}
}

func TestIs_differentCode(t *testing.T) {
	a := apperror.New("user.not_found", "user not found", nil)
	b := apperror.New("auth.unauthorized", "unauthorized", nil)

	if errors.Is(a, b) {
		t.Error("errors.Is: expected false for different Codes")
	}
}

func TestIs_wrappedChain(t *testing.T) {
	sentinel := apperror.New("user.not_found", "user not found", nil)
	outer := apperror.New("db.query_failed", "query failed", sentinel)

	if !errors.Is(outer, sentinel) {
		t.Error("errors.Is: expected true when sentinel is wrapped in chain")
	}
}

func TestIs_plainError(t *testing.T) {
	ae := apperror.New("some.code", "msg", nil)
	plain := errors.New("plain")

	if errors.Is(ae, plain) {
		t.Error("errors.Is: expected false when target is a plain error")
	}
}

// -- As -----------------------------------------------------------------------

func TestAs_directMatch(t *testing.T) {
	original := apperror.New("x.code", "msg", nil)
	var target *apperror.AppError
	if !apperror.As(original, &target) {
		t.Fatal("As: expected true")
	}
	if target != original {
		t.Errorf("As: target = %v, want %v", target, original)
	}
}

func TestAs_chainWalk(t *testing.T) {
	inner := apperror.New("inner.code", "inner", nil)
	outer := apperror.New("outer.code", "outer", inner)

	var target *apperror.AppError
	if !apperror.As(outer, &target) {
		t.Fatal("As: expected true")
	}
	if target.Code != "outer.code" {
		t.Errorf("As: Code = %q, want %q", target.Code, "outer.code")
	}
}

func TestAs_notFound(t *testing.T) {
	plain := errors.New("plain error")
	var target *apperror.AppError
	if apperror.As(plain, &target) {
		t.Error("As: expected false for plain error")
	}
}

func TestAs_nil(t *testing.T) {
	var target *apperror.AppError
	if apperror.As(nil, &target) {
		t.Error("As: expected false for nil error")
	}
}

// -- stdlib errors.As compatibility -------------------------------------------

func TestStdlibAs(t *testing.T) {
	e := apperror.New("some.code", "msg", nil)
	wrapped := fmt.Errorf("wrapped: %w", e)

	var target *apperror.AppError
	if !errors.As(wrapped, &target) {
		t.Fatal("errors.As: expected true for wrapped AppError")
	}
	if target.Code != "some.code" {
		t.Errorf("Code = %q, want %q", target.Code, "some.code")
	}
}

// -- Response -----------------------------------------------------------------

func TestResponse(t *testing.T) {
	e := apperror.New("payment.declined", "card declined", nil)
	type body struct{ Code, Message string }

	got := apperror.Response(e, func(ae *apperror.AppError) body {
return body{Code: string(ae.Code), Message: ae.Message}
})

	if got.Code != "payment.declined" || got.Message != "card declined" {
		t.Errorf("Response() = %+v, unexpected", got)
	}
}

// -- ResponseFrom -------------------------------------------------------------

func TestResponseFrom_appError(t *testing.T) {
	e := apperror.New("order.invalid", "order closed", nil)
	type body struct{ Code, Message string }

	got := apperror.ResponseFrom(e, func(ae *apperror.AppError) body {
return body{Code: string(ae.Code), Message: ae.Message}
})

	if got.Code != "order.invalid" || got.Message != "order closed" {
		t.Errorf("ResponseFrom() = %+v, unexpected", got)
	}
}

func TestResponseFrom_wrappedAppError(t *testing.T) {
	inner := apperror.New("db.timeout", "db timed out", nil)
	wrapped := fmt.Errorf("service layer: %w", inner)
	type body struct{ Code string }

	got := apperror.ResponseFrom(wrapped, func(ae *apperror.AppError) body {
return body{Code: string(ae.Code)}
})

	if got.Code != "db.timeout" {
		t.Errorf("ResponseFrom() Code = %q, want %q", got.Code, "db.timeout")
	}
}

func TestResponseFrom_plainError(t *testing.T) {
	plain := errors.New("unexpected panic")
	type body struct{ Code, Message string }

	got := apperror.ResponseFrom(plain, func(ae *apperror.AppError) body {
return body{Code: string(ae.Code), Message: ae.Message}
})

	if got.Code != "internal" {
		t.Errorf("ResponseFrom() Code = %q, want %q", got.Code, "internal")
	}
	if got.Message != "an unexpected error occurred" {
		t.Errorf("ResponseFrom() Message = %q, unexpected", got.Message)
	}
}
