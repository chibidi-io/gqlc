package parser

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// stubControlEnv makes TestProductionStubControl run its planted row when this
// test binary is re-executed by TestProductionFailsARowThatReachesAStub.
const stubControlEnv = "GQLC_PARSER_STUB_CONTROL"

// TestProductionStubControl is the planted failure that
// TestProductionFailsARowThatReachesAStub drives, and does nothing in a normal
// run. Its parse returns an ErrUnimplemented wrapped in a text the row pins
// exactly, and that text is not a stub's own, so rowProblem accepts the row and
// the error text matches: only testProduction's reached-ErrUnimplemented check
// can fail it.
func TestProductionStubControl(t *testing.T) {
	if os.Getenv(stubControlEnv) != "1" {
		t.Skip("a planted failure; run by TestProductionFailsARowThatReachesAStub")
	}
	stub := func(*parser) (*ast.StatementBlock, error) {
		return nil, fmt.Errorf("1:1: wrapped: %w", ErrUnimplemented{Production: "p", Pos: ast.Pos{Line: 1, Column: 1}})
	}
	testProduction(t, stub, []productionCase{
		{name: "reaches a stub", src: "x", err: "1:1: wrapped: 1:1: ISO production <p> is not implemented"},
	})
}

// A row whose parse reaches an ErrUnimplemented must fail, even when it pins
// that error's text (bd gqlc-ie2fj.6.39). The check lives in testProduction,
// which needs a real *testing.T, so the planted row runs in a re-executed copy
// of this binary and its failure is read from outside.
func TestProductionFailsARowThatReachesAStub(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestProductionStubControl$", "-test.v", "-test.count=1")
	cmd.Env = append(os.Environ(), stubControlEnv+"=1")
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("child: want a non-zero exit, got %v\n%s", err, out)
	}
	if want := `the parse reached "1:1: ISO production <p> is not implemented": no production may be unimplemented`; !strings.Contains(string(out), want) {
		t.Fatalf("child failed, but not through testProduction's ErrUnimplemented check; want %q in:\n%s", want, out)
	}
}
