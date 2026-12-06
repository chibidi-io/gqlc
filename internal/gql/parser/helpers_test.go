package parser

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// productionCase is one row of a per-production table test: src parsed as one
// production must give the tree want, as ast.Dump prints it, or fail with the
// error whose text is err. Exactly one of the two is set.
//
// want is compared after dedent, so it can be written as an indented raw
// string. err is the whole error text, so its leading line:col pins the
// position.
//
// No row may reach an ErrUnimplemented, as its err or as its outcome. While the
// areas were landing, a row expecting another area's stub went red when that
// area landed, and only an edit to this area's test file could fix it (review
// finding 7, PR #3187). Every production is implemented now, so a stub is not
// a result any row may pin: one reached means a production went missing.
type productionCase struct {
	name string
	src  string
	want string
	err  string
	opts []Option
}

// testProduction runs cases against parse, one subtest each. A parse that
// succeeds must also consume the whole of src: a production that stops short
// fails the case, naming the token it stopped at.
//
// The error is the one ParseProgram would return, so a lexical error the parse
// met replaces the failure it caused.
//
// Every row that parses is also held to the printer's round trip: its tree,
// printed by ast.Print and parsed again by parse, must come back equal,
// positions aside (roundTripProblem). A row parsed under stand-in rules is not
// (standInRules).
func testProduction[N ast.Node](t *testing.T, parse func(*parser) (N, error), cases []productionCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if problem := rowProblem(c); problem != "" {
				t.Fatal(problem)
			}
			p, err := newParser([]byte(c.src), c.opts)
			mustNoError(t, err)
			n, err := parse(p)
			err = p.finish(err)
			if err == nil && !p.atEOF() {
				err = p.unexpected("end of input")
			}
			if u := (ErrUnimplemented{}); errors.As(err, &u) {
				t.Fatalf("the parse reached %q: no production may be unimplemented (productionCase)", u.Error())
			}
			if err == nil && !standInRules {
				if problem := roundTripProblem(parse, n); problem != "" {
					t.Errorf("print, re-parse, compare (ADR 0052, Testing 5): %s", problem)
				}
			}
			if c.err != "" {
				mustErrorText(t, err, c.err)
				return
			}
			mustNoError(t, err)
			mustEqual(t, dedent(c.want), ast.Dump(n))
		})
	}
}

// rowProblem says what is wrong with row c, or "".
func rowProblem(c productionCase) string {
	if (c.want == "") == (c.err == "") {
		return "set exactly one of want and err"
	}
	if unimplementedText.MatchString(c.err) {
		return "the row expects an ErrUnimplemented: no production may be unimplemented (productionCase)"
	}
	return ""
}

var unimplementedText = regexp.MustCompile(`^\d+:\d+: ISO production <.+> is not implemented$`)

// dedent removes the indentation common to the non-blank lines of s and its
// leading and trailing blank lines, and ends it with one newline.
func dedent(s string) string {
	lines := strings.Split(strings.TrimRight(strings.TrimLeft(s, "\n"), " \t\n"), "\n")
	indent := -1
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		n := len(l) - len(strings.TrimLeft(l, " \t"))
		if indent < 0 || n < indent {
			indent = n
		}
	}
	indent = max(indent, 0)
	for i, l := range lines {
		if len(l) >= indent {
			lines[i] = l[indent:]
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

func TestDedent(t *testing.T) {
	mustEqual(t, "a\n  b\n", dedent("\n\t\ta\n\t\t  b\n\t"))
	mustEqual(t, "\n", dedent(""))
}
