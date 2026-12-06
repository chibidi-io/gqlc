package parser_test

import (
	goast "go/ast"
	goparser "go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/chibidi-io/gqlc/internal/fuzzkit"
	"github.com/chibidi-io/gqlc/internal/gql/parser"
)

// The print, re-parse, compare-equal property of ADR 0052 (Testing 5) over
// whole programs: every program of the corpora that parses, and every program
// the rapid generators draw (print_gen_test.go), printed by ast.Print and
// parsed again, gives the same tree, positions aside. The per-production test
// rows are held to it by testProduction (helpers_test.go).

// roundTrip fails t unless src parses and its tree survives the round trip.
func roundTrip(t interface {
	Helper()
	Fatalf(format string, args ...any)
}, src string,
) {
	t.Helper()
	prog, err := parser.ParseProgram([]byte(src))
	if err != nil {
		t.Fatalf("does not parse: %v\nsource: %s", err, src)
	}
	if problem := parser.ProgramRoundTripProblem(prog); problem != "" {
		t.Fatalf("print, re-parse, compare: %s\nsource: %s", problem, src)
	}
}

// TestPrintRoundTripCorpora holds every program of the fuzz seed corpora that
// parses to the property: the .gql files FuzzParseProgram seeds from and the
// schema parser's committed corpora. A program that does not parse is not
// this test's business.
func TestPrintRoundTripCorpora(t *testing.T) {
	var sources []string
	for _, g := range gqlSeedGlobs {
		paths, err := filepath.Glob(g)
		if err != nil || len(paths) == 0 {
			t.Fatalf("glob %q matched no file (%v)", g, err)
		}
		for _, p := range paths {
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			sources = append(sources, string(b))
		}
	}
	for _, g := range committedCorpora {
		paths, err := filepath.Glob(g)
		if err != nil || len(paths) == 0 {
			t.Fatalf("glob %q matched no file (%v)", g, err)
		}
		for _, p := range paths {
			values, err := readCorpusFile(p)
			if err != nil {
				t.Fatal(err)
			}
			sources = append(sources, values...)
		}
	}
	parsed := 0
	for i, src := range sources {
		prog, err := parser.ParseProgram([]byte(src))
		if err != nil {
			continue
		}
		parsed++
		if problem := parser.ProgramRoundTripProblem(prog); problem != "" {
			t.Errorf("source %d: %s\nsource: %s", i, problem, src)
		}
	}
	// Measured 2026-12-06: the corpora hold more than a hundred programs that
	// parse. Far fewer means the globs or the reader went wrong, and the
	// property ran over nothing.
	if parsed < 100 {
		t.Fatalf("only %d of %d corpus programs parse; the property ran over almost nothing", parsed, len(sources))
	}
}

// generators are the rapid generators the property draws from, with the
// nesting each may reach.
var generators = map[string]*rapid.Generator[string]{
	"program":    genProgram(4),
	"value":      genValueProgram(5),
	"pattern":    genPatternProgram(4),
	"graph type": genSchemaProgram(4),
}

// TestPrintRoundTripGenerated holds every program the generators draw to the
// property. A drawn program that does not parse fails too: the generators
// write only what ISO admits, so either the generator or the parser is wrong.
func TestPrintRoundTripGenerated(t *testing.T) {
	for name, g := range generators {
		t.Run(name, func(t *testing.T) {
			rapid.Check(t, func(t *rapid.T) {
				roundTrip(t, g.Draw(t, "program"))
			})
		})
	}
}

// FuzzPrintRoundTrip holds every input that parses to the property, under the
// same bounds as FuzzParseProgram: inputs over fuzzkit.MaxInput are skipped,
// and the parse, print and re-parse together run under fuzzkit.Guard's
// fuzzLimit. It is seeded as FuzzParseProgram is, from the .gql files, the
// committed corpora and the blow-up rows, and also from the source of every
// per-production test row and every program of printForms. An input that does
// not parse is skipped: FuzzParseProgram holds those to their own properties.
func FuzzPrintRoundTrip(f *testing.F) {
	fuzzkit.SeedFiles(f, gqlSeedGlobs...)
	seedCorpora(f, committedCorpora...)
	for _, r := range blowUps {
		f.Add(r.src(seedSize))
	}
	for _, src := range rowSources(f) {
		f.Add(src)
	}
	for _, src := range printForms {
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src string) {
		fuzzkit.Skip(t, []byte(src))
		var problem string
		fuzzkit.Guard(t, fuzzLimit, func() {
			if prog, err := parser.ParseProgram([]byte(src)); err == nil {
				problem = parser.ProgramRoundTripProblem(prog)
			}
		})
		if problem != "" {
			t.Fatal("property round trip: " + problem)
		}
	})
}

// rowSources returns the src of every per-production test row in this
// package's test files: each string literal given as a src field. Most are no
// whole program, but each holds a shape of the grammar for the fuzzer to grow
// one from.
func rowSources(f *testing.F) []string {
	f.Helper()
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		f.Fatal(err)
	}
	var out []string
	fset := token.NewFileSet()
	for _, name := range files {
		file, err := goparser.ParseFile(fset, name, nil, 0)
		if err != nil {
			f.Fatal(err)
		}
		goast.Inspect(file, func(n goast.Node) bool {
			kv, ok := n.(*goast.KeyValueExpr)
			if !ok {
				return true
			}
			key, ok := kv.Key.(*goast.Ident)
			lit, isLit := kv.Value.(*goast.BasicLit)
			if ok && isLit && key.Name == "src" && lit.Kind == token.STRING {
				if v, err := strconv.Unquote(lit.Value); err == nil && strings.TrimSpace(v) != "" {
					out = append(out, v)
				}
			}
			return true
		})
	}
	// Measured 2026-12-06: the test files hold more than 2000 rows with a
	// literal src. Far fewer means the reading went wrong.
	if len(out) < 1000 {
		f.Fatalf("found only %d row sources; the reading of the test files has gone wrong", len(out))
	}
	return out
}
