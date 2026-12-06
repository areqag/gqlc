package gql_test

import (
	"errors"
	"testing"

	isoparser "github.com/chibidi-io/gqlc/internal/gql/parser"
)

// skipPending skips a test whose input reaches an ISO production the parser
// has not written yet (ErrUnimplemented): that is the parser growing, not a
// result to check. It is dropped once ADR 0052's production gate reaches zero
// absent productions and nothing can reach it.
func skipPending(t *testing.T, err error) {
	t.Helper()
	var unimpl isoparser.ErrUnimplemented
	if errors.As(err, &unimpl) {
		t.Skipf("pending: the ISO parser does not parse this input yet: %v", err)
	}
}

// errSyntax stands for "a syntax error" where a test names the error it wants.
var errSyntax = errors.New("a syntax error")

// requireOutcome checks err against want, where errSyntax wants a syntax
// error and any other error is matched with errors.Is.
func requireOutcome(t *testing.T, err, want error) {
	t.Helper()
	if errors.Is(want, errSyntax) {
		if err == nil || !isSyntaxError(err) {
			t.Fatalf("got %v, want a syntax error", err)
		}
		return
	}
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}
