package gql_test

import (
	"errors"
	"testing"
)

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
