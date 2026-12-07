package parser_test

import (
	goast "go/ast"
	goparser "go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	gqlast "github.com/chibidi-io/gqlc/internal/gql/ast"
	"github.com/chibidi-io/gqlc/internal/gql/parser"
)

// printForms are whole programs that, between them, reach every node type of
// internal/gql/ast but unreachableNodes, so that every printer case is held to
// the round trip by a deterministic row and not only by what the corpora or
// the rapid generators happen to draw. testProduction's rows do not do it
// alone: those it parses under stand-in rules are skipped (standInRules), and
// some node types appear in no other row (review of PR #3287, finding 1).
// Where a node records a choice of spelling, a synonym or an optional keyword,
// each spelling has a program, so a printer that writes one spelling for both
// is caught whichever the tree holds.
var printForms = []string{
	"MATCH (a:Person {name: 'x'})-[e:KNOWS]->(b) WHERE a.age > 3 RETURN a, b.name AS n ORDER BY n DESC LIMIT 10",
	"CREATE GRAPH TYPE t { (:A {p :: INT NOT NULL, q STRING}), (:A)-[:E {w FLOAT64}]->(:A) }",
	"CREATE PROPERTY GRAPH TYPE IF NOT EXISTS t AS { (a :A), (b :B), (a)-[:E]->(b) }",
	"INSERT (a:L {p: 1})-[:E]->(b)",
	"MATCH (a) SET a.p = 1, a:L REMOVE a.q, a:M DETACH DELETE a",
	"SESSION SET SCHEMA /s",
	"SESSION SET TIME ZONE 'UTC'",
	"SESSION SET VALUE $x = 1",
	"SESSION RESET ALL PARAMETERS",
	"SESSION CLOSE",
	"START TRANSACTION READ ONLY MATCH (a) RETURN a COMMIT",
	"RETURN 1 UNION ALL RETURN 2 NEXT RETURN 3",
	"RETURN CASE WHEN TRUE THEN 1 ELSE 2 END, CAST(1 AS INT), abs(-1), upper('a'), char_length('ab'), coalesce(1, 2), nullif(1, 2)",
	"RETURN DATE '2020-01-01', TIME '10:00:00', TIMESTAMP '2020-01-01T00:00:00', DURATION 'P1D', X'0aF1', [1, 2], {a: 1}, RECORD {b: 2}, NULL, 0x1F, 0o17, 0b101, 1_000, 1.5, 1e3, 2.5E-3, @'a\\b'",
	"MATCH TRAIL (a)<-[e]-(b)~[f]~(c)<~[g]~(d)~[h]~>(e2)<-[i]->(f2)-[j]-(g2) RETURN a",
	"MATCH (a)->(b)<-(c)~(d)<~(e)~>(f)<->(g)-(h) RETURN a",
	"MATCH (a:A|B&!C) , (b IS %) RETURN count(*), sum(a.x), avg(DISTINCT a.y)",
	"MATCH ((a)-[e]->(b))+ RETURN a",
	"CREATE SCHEMA /s",
	"DROP SCHEMA IF EXISTS /s",
	"CREATE GRAPH g ANY",
	"CREATE GRAPH g TYPED t",
	"DROP GRAPH TYPE IF EXISTS t",
	"FOR x IN [1, 2] LET y = x + 1 FILTER y > 1 RETURN y GROUP BY y",
	"RETURN a IS NULL, a IS NOT NULL, (a = 1) IS TRUE, NOT a, a || 'x'",
	"CALL { RETURN 1 AS x } RETURN x",
	"MATCH (a) RETURN EXISTS { MATCH (a)-[e]->(b) }",
	"RETURN \"double\"",
	"RETURN 'single'",
	"RETURN ABS(- 1)",
	"RETURN LET b = 1, c = 2 IN b END",
	"RETURN LET b = [a || b] || $1st, c = 2 IN b END",
	"MATCH DIFFERENT RELATIONSHIP BINDINGS a = WALK (a) RETURN *",
	"MATCH a = WALK (a) RETURN *",
	"MATCH (IS (\"Q\"\"uote\") | (City)) RETURN *",
	"MATCH (IS \"Q\"\"uote\") RETURN *",
	"MATCH (:\"Q\") RETURN *",
	"USE ../s/g RETURN 1",
	"RETURN (6E+2D) < (VALUE { RETURN 1 })",
	"RETURN CAST(1 AS LIST<RECORD {}>)",
	"RETURN x IS TYPED INT NOT NULL",
	"RETURN x IS TYPED INT",
	"FILTER x IS TYPED INT NOT NULL RETURN 1",
	"MATCH (a) RETURN a COMMIT",
	"RETURN \"double\"",
	"INSERT ({p: \"double\"})",
	"GRAPH b = g RETURN 1",
	"AT /s GRAPH b = g RETURN 1",
	"AT / RETURN 1",
	"VALUE x = 1 RETURN x",
	"CREATE GRAPH TYPE t { (a :A), (b :B), DIRECTED EDGE E CONNECTING (a TO b) }",
	"CREATE GRAPH TYPE t { (a :A), (b :B), DIRECTED EDGE E CONNECTING (a -> b) }",
	"CREATE GRAPH TYPE t { (a :A), (b :B), UNDIRECTED EDGE E CONNECTING (a ~ b) }",
	"CREATE GRAPH TYPE t { (a :A), (b :B), UNDIRECTED EDGE E CONNECTING (a TO b) }",
	"CREATE GRAPH TYPE t { DIRECTED EDGE E CONNECTING (a TO b) }",
	"CREATE GRAPH TYPE t { DIRECTED EDGE :E CONNECTING (a TO b) }",
	"RETURN CAST(y AS DEC)",
	"RETURN CAST(y AS DEC(10) NOT NULL)",
	"RETURN CAST(y AS DECIMAL(10, 2) NOT NULL)",
	"RETURN CAST(y AS FLOAT NOT NULL)",
	"RETURN CAST(y AS FLOAT(10) NOT NULL)",
	"RETURN CAST(y AS INT(10) NOT NULL)",
	"RETURN CAST(y AS STRING NOT NULL)",
	"RETURN CAST(y AS INT NOT NULL)",
	"RETURN (TABLE t)",
	"RETURN CARDINALITY((TABLE t))",
	"RETURN CARDINALITY(TABLE t)",
	"RETURN (TABLE t) IS NULL",
	"RETURN (GRAPH g) IS NULL",
	// A variable named GRAPH or TABLE before a solidus, and one a bare form
	// takes, which parentheses would break (bd gqlc-jjot2.61).
	"RETURN (GRAPH) / x, (graph) / y, (TABLE) / x / z, a / (Table) / b",
	"RETURN TABLE :t, GRAPH IS NULL, -GRAPH / x",
	"MATCH (a), (b) RETURN ALL_DIFFERENT(a, b), SAME(a, b), PROPERTY_EXISTS(a, p), a IS DIRECTED, a IS NOT LABELED KNOWS, a IS SOURCE OF b, a IS NOT DESTINATION OF b, a :Person",
	"MATCH ALL (a) RETURN 1",
	"MATCH ALL SHORTEST (a) RETURN 1",
	"MATCH ANY (a), ANY 2 PATHS (b) RETURN 1",
	"MATCH ANY SHORTEST WALK (a), SHORTEST 2 (b), SHORTEST 2 GROUPS (c), SHORTEST GROUP (d), SHORTEST 3 PATH (e) RETURN 1",
	"MATCH REPEATABLE ELEMENT BINDINGS (a) RETURN 1",
	"MATCH REPEATABLE ELEMENTS (a) RETURN 1",
	"MATCH (a) -/A/-> (b), (c) <-/A/- (d), (e) ~/A/~ (f), (g) ~/A/~> (h), (i) <-/A/-> (j), (k) -/A/- (l), (m) <~/A/~ (n) RETURN 1",
	"MATCH (a) -/A B/-> (b), (c) -/A | B/-> (d), (e) -/A |+| B/-> (f), (g) -/A & B/-> (h), (i) -/!A/-> (j), (k) -/(A)/-> (l), (m) -/A{2}/-> (n), (o) -/A?/-> (p) RETURN 1",
	"MATCH (a) -/<A/-> (b), (c) -/A>/-> (d), (e) -/~A/-> (f), (g) -/<~A/-> (h), (i) -/~A>/-> (j), (k) -/<A>/-> (l), (m) -/-A/-> (n) RETURN 1",
	"MATCH (a) -[e]->{2} (b), (c) -[f]->{1,3} (d), (e2) -[g]->* (f2) RETURN 1",
	"MATCH (a) <-[e]- (b) ~[f]~ (c) RETURN 1",
	"MATCH p = ((a) -> (b) WHERE a.x = 1) RETURN PATH_LENGTH(p)",
	"MATCH (a WHERE a.x = 1) RETURN ELEMENT_ID(a), ELEMENTS(p)",
	"MATCH (a) -> (b) | (a) <- (b) RETURN 1",
	"MATCH (a) -> (b) |+| (a) <- (b) RETURN 1",
	"MATCH (a) KEEP WALK RETURN 1",
	"MATCH (a) YIELD a RETURN 1",
	"SELECT * FROM g MATCH (n) WHERE a GROUP BY a HAVING b ORDER BY a OFFSET 1 LIMIT 2",
	"SELECT DISTINCT x AS y, z FROM { RETURN * } SKIP 1",
	"SELECT * FROM g MATCH (n) YIELD n, m WHERE m.x = 1",
	"SELECT * FROM g MATCH (n), h MATCH (m)",
	"SELECT 1",
	"MATCH (a) RETURN a GROUP BY ()",
	"MATCH (a) RETURN a ORDER BY a NULLS FIRST OFFSET 1",
	"RETURN 1 OTHERWISE RETURN 2",
	"MATCH (a) FINISH",
	"OPTIONAL MATCH (a) RETURN a",
	"OPTIONAL { MATCH (a) MATCH (b) } RETURN a",
	"OPTIONAL ( MATCH (a) MATCH (b) ) RETURN a",
	"FOR x IN [1] WITH ORDINALITY i RETURN x",
	"FOR x IN [1] WITH OFFSET i RETURN x",
	"CALL proc(1, 2) YIELD a, b AS c",
	"CALL (a, b) { RETURN a }",
	"MATCH (a) SET a = {p: 1}",
	"MATCH (a) DELETE a",
	"MATCH (a) NODETACH DELETE a",
	"USE g INSERT (a)",
	"USE g { RETURN 1 }",
	"RETURN BYTE_LENGTH(X'00'), OCTET_LENGTH(X'00'), LOG(2, 8), LOG10(10), LN(1), EXP(1), CEIL(1.5), CEILING(1.5), FLOOR(1.5), SQRT(4), POWER(2, 3), MOD(5, 2), SIN(1), ACOS(1)",
	"RETURN BTRIM('xax', 'x'), LTRIM('xa', 'x'), RTRIM('ax', 'x'), LTRIM(' a'), TRIM(BOTH 'x' FROM 'xax'), TRIM('a'), TRIM(LEADING FROM ' a'), NORMALIZE('a'), NORMALIZE('a', NFKD), 'a' IS NORMALIZED, 'a' IS NOT NFC NORMALIZED",
	"RETURN LEFT('ab', 1), RIGHT('ab', 1), TRIM([1, 2], 1), UPPER('a') || LOWER('b')",
	"RETURN DURATION('P1D'), DURATION_BETWEEN(DATE(), DATE()), ABS(DURATION('P1D')), DURATION('P1D') * 2, DATE() - DURATION('P1D')",
	"RETURN DURATION_BETWEEN(DATE(), DATE()) + DURATION('P1D')",
	"RETURN DURATION_BETWEEN(DATE(), DATE())",
	"RETURN CAST(x AS BOOL), CAST(x AS BOOLEAN NOT NULL), CAST(x AS BYTES), CAST(x AS BINARY(4)), CAST(x AS VARBINARY(4)), CAST(x AS BYTES(1, 4)), CAST(x AS STRING(1, 10)), CAST(x AS CHAR(2)), CAST(x AS VARCHAR(3))",
	"RETURN CAST(x AS DATE), CAST(x AS TIME WITHOUT TIME ZONE), CAST(x AS LOCAL TIME), CAST(x AS ZONED TIME), CAST(x AS TIME WITH TIME ZONE), CAST(x AS LOCAL DATETIME), CAST(x AS TIMESTAMP WITHOUT TIME ZONE), CAST(x AS ZONED DATETIME), CAST(x AS TIMESTAMP WITH TIME ZONE), CAST(x AS DURATION(DAY TO SECOND)), CAST(x AS DURATION(YEAR TO MONTH))",
	"RETURN CAST(x AS NULL), CAST(x AS NOTHING), CAST(x AS ANY), CAST(x AS ANY VALUE NOT NULL), CAST(x AS ANY<PATH | RECORD>), CAST(x AS INT | STRING), CAST(x AS ANY PROPERTY VALUE NOT NULL), CAST(x AS VECTOR<FLOAT32>(3))",
	"RETURN CAST(x AS ANY NODE), CAST(x AS NODE), CAST(x AS VERTEX NOT NULL), CAST(x AS ANY EDGE), CAST(x AS RELATIONSHIP), CAST(x AS ANY PROPERTY GRAPH), CAST(x AS PROPERTY GRAPH { (:A) }), CAST(x AS BINDING TABLE { a INT }), CAST(x AS TABLE { a :: INT })",
	"RETURN CAST(x AS PATH), CAST(x AS LIST<INT>), CAST(x AS INT ARRAY[3]), CAST(x AS ARRAY<INT>[2]), CAST(x AS RECORD { a INT, b :: STRING }), CAST(x AS ANY RECORD), CAST(x AS { a INT })",
	"RETURN CASE a WHEN 1, 2 THEN 'x' WHEN > 3 THEN 'y' WHEN IS NULL THEN 'z' ELSE 'w' END",
	"MATCH p = (a) -> (b) RETURN p, PATH[a, e, b], SIZE(p)",
	"RETURN 1 AS x NEXT YIELD x RETURN x",
	"RETURN DATE(), DATE('2020-01-01'), ZONED_TIME('10:00'), LOCAL_TIME(), LOCAL_TIME, LOCAL_DATETIME(), LOCAL_DATETIME('2020-01-01T00:00'), ZONED_DATETIME(), CURRENT_TIMESTAMP, CURRENT_TIME, CURRENT_DATE",
	"RETURN CAST(x AS INT8), CAST(x AS UINT), CAST(x AS UNSIGNED INTEGER), CAST(x AS SIGNED BIG INTEGER), CAST(x AS INTEGER(10)), CAST(x AS UINT(8)), CAST(x AS SMALL INTEGER), CAST(x AS BIG INTEGER), CAST(x AS UNSIGNED BIG INTEGER), CAST(x AS FLOAT(10, 2)), CAST(x AS REAL), CAST(x AS DOUBLE PRECISION), CAST(x AS DECIMAL(5)), CAST(x AS UUID)",
	"RETURN CAST(x AS (:Person)), CAST(x AS NODE Person), CAST(x AS (a)-[:Knows]->(b)), CAST(x AS DIRECTED EDGE Knows CONNECTING (a -> b)), CAST(x AS GRAPH { NODE Person }), CAST(x AS PROPERTY GRAPH {NODE Person} NOT NULL), CAST(x AS TABLE {}), CAST(x AS BINDING TABLE {x PATH} NOT NULL)",
	"RETURN -1, +2, - (a), SESSION_USER, [1, 2], {a: 1}, RECORD {a: 1}",
	"MATCH (a) RETURN PERCENTILE_CONT(a.x, 0.5), PERCENTILE_DISC(ALL a.x - 1, 0.5)",
	"USE VARIABLE g RETURN 1",
	"USE (g) RETURN 1",
	"USE $$g RETURN 1",
	"USE HOME_GRAPH RETURN 1",
	"USE HOME_PROPERTY_GRAPH RETURN 1",
	"USE CURRENT_GRAPH RETURN 1",
	"USE /a/b/g RETURN 1",
	"USE HOME_SCHEMA/g RETURN 1",
	"USE ../a/b/g RETURN 1",
	"SESSION SET PROPERTY GRAPH g",
	"SESSION SET GRAPH $g = g",
	"SESSION SET BINDING TABLE $t = { RETURN 1 }",
	"SESSION SET TABLE $t :: BINDING TABLE {a INT} = t",
	"SESSION SET VALUE $v :: INT = 1",
	"SESSION SET SCHEMA HOME_SCHEMA",
	"SESSION RESET ALL CHARACTERISTICS",
	"SESSION RESET PARAMETER $p",
	"SESSION RESET TIME ZONE",
	"SESSION RESET PROPERTY GRAPH",
	"MATCH (a) RETURN a ROLLBACK",
	"START TRANSACTION READ WRITE, READ ONLY RETURN 1 COMMIT",
	"TABLE t = { RETURN 1 } RETURN 1",
	"BINDING TABLE t :: TABLE {a INT} = t RETURN 1",
	"GRAPH g :: ANY GRAPH = CURRENT_GRAPH RETURN 1",
	"PROPERTY GRAPH g TYPED ANY PROPERTY GRAPH = HOME_GRAPH RETURN 1",
	"VALUE v :: INT = 1 RETURN v",
	"CALL { INSERT (a) }",
	"OPTIONAL CALL (a) { SET a.p = 1 }",
	"USE g CALL { INSERT (a) }",
	"MATCH (a) CALL { USE g INSERT (b) }",
	"MATCH (a) INSERT (a) <-[:E]- (b), (c) ~[:F]~ (d)",
	"CALL p()",
	"CALL /cat/p(1) YIELD x",
	"CALL ./p() ",
	"CREATE GRAPH g LIKE h",
	"CREATE GRAPH g TYPED { (:A) } AS COPY OF h",
	"CREATE GRAPH g ANY PROPERTY GRAPH",
	"DROP PROPERTY GRAPH IF EXISTS /s/g",
	"DROP GRAPH g",
	"CREATE GRAPH TYPE t AS COPY OF $$t",
	"CREATE GRAPH TYPE t LIKE g",
	"CREATE GRAPH TYPE t { (a :A => :B {p INT}), (b :C IMPLIES), (c IS D => {q INT}), NODE TYPE N (n LABEL L), VERTEX M, NODE O LABELS X & Y AS o, (a) <-[:E {w INT}]- (b), (a) ~[:F]~ (b), (a)-[:K => :L]->(b), DIRECTED EDGE G {x INT} CONNECTING (a TO b), UNDIRECTED RELATIONSHIP TYPE U CONNECTING (a ~ b), DIRECTED EDGE P LABEL Q CONNECTING (a <- b) }",
	"CREATE GRAPH g :: t AS COPY OF h",
	"MATCH (q = (a) -> (b)) RETURN 1",
	"RETURN ABS(DURATION_BETWEEN(a, b))",
	"USE g { INSERT (b) }",
	"TABLE t = a.b RETURN 1",
	"TABLE t = /s/t RETURN 1",
	"TABLE t = \"t\" RETURN 1",
	"USE g MATCH (a) USE h MATCH (b) RETURN b",
	"USE g LIMIT 1 FINISH",
	"MATCH (a) RETURN a ORDER BY a OFFSET 1 LIMIT 2",
	"USE ..s/g RETURN 1",
	"CREATE GRAPH TYPE t AS COPY OF ..s/t",
	"USE ../../s/g RETURN 1",
}

// unreachableNodes are the node types no whole program holds, each with the
// reason, and with what holds its printer case to the round trip instead. A
// production no program reaches is still parsed by its own rows, which
// testProduction round-trips; each entry below names them. Measured
// 2026-12-06 by making each type's printTo panic: every one but
// ExternalObjectReference turns at least one named row red.
var unreachableNodes = map[string]string{
	"ExternalObjectReference":                "ISO defers its syntax to the Syntax Rules and gqlc reads it as having none, so the parser never builds one (parser/ref.go)",
	"CatalogModifyingProcedureSpecification": "no program reaches its parse function; held by its rows in proc_test.go",
	"GraphQuerySpecification":                "no program reaches its parse function; held by its rows in qres_test.go",
	"OffsetAndLimit":                         "no program reaches its parse function; held by its rows in qlin_test.go",
	"PathVariableReference":                  "no program reaches its parse function; held by its row in lblq_test.go",
	"RecordExpression":                       "no program reaches its parse function; held by its row in vexp_test.go",
	"ListLiteral":                            "a value expression reads a list as a constructor; only <literal>, which no program reaches, builds one; held by lit_test.go's rows",
	"RecordLiteral":                          "a value expression reads a record as a constructor; only <literal>, which no program reaches, builds one; held by lit_test.go's rows",
	"SignedNumericLiteral":                   "a value expression reads a sign as an operator; only <literal>, which no program reaches, builds one; held by lit_test.go's rows",
	"Sign":                                   "only a SignedNumericLiteral holds one; held by lit_test.go's rows",
	"DurationAbsoluteValueFunction":          "the engine reads ABS as BNUM's absolute value expression; only TEMP's duration primary builds one, and its rows run under stand-in rules; held by TestPrintRoundTripRealRules",
}

// TestPrintRoundTripForms holds every program of printForms to the property.
func TestPrintRoundTripForms(t *testing.T) {
	for _, src := range printForms {
		t.Run(src, func(t *testing.T) { roundTrip(t, src) })
	}
}

// TestPrintFormsReachEveryNode fails while a node type of internal/gql/ast is
// in no tree of printForms and not in unreachableNodes: a node type added to
// the tree needs a program here, or its printer case is held by nothing.
func TestPrintFormsReachEveryNode(t *testing.T) {
	reached := map[string]bool{}
	for _, src := range printForms {
		prog, err := parser.ParseProgram([]byte(src))
		if err != nil {
			t.Fatalf("%q does not parse: %v", src, err)
		}
		collectNodeTypes(reflect.ValueOf(prog), reached)
	}
	var missing []string
	for _, name := range astNodeTypes(t) {
		_, unreachable := unreachableNodes[name]
		if reached[name] == unreachable {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		t.Errorf("%d node types are reached by no program of printForms, or are listed in unreachableNodes and reached: %s",
			len(missing), strings.Join(missing, ", "))
	}
}

// collectNodeTypes adds the name of every struct type of package ast under v.
func collectNodeTypes(v reflect.Value, into map[string]bool) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			collectNodeTypes(v.Elem(), into)
		}
	case reflect.Struct:
		if v.Type().PkgPath() == astPath {
			into[v.Type().Name()] = true
		}
		for i := range v.NumField() {
			collectNodeTypes(v.Field(i), into)
		}
	case reflect.Slice:
		for i := range v.Len() {
			collectNodeTypes(v.Index(i), into)
		}
	default:
	}
}

var astPath = reflect.TypeFor[gqlast.Pos]().PkgPath()

// astNodeTypes lists the node types of internal/gql/ast, the structs that
// embed Pos, read from its source as its TestPrintIsTotal does.
func astNodeTypes(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("../ast/*.go")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := goparser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			g, ok := d.(*goast.GenDecl)
			if !ok {
				continue
			}
			for _, s := range g.Specs {
				if ts, ok := s.(*goast.TypeSpec); ok && embedsPos(ts) {
					names = append(names, ts.Name.Name)
				}
			}
		}
	}
	if len(names) < 400 {
		t.Fatalf("found %d node types; the reading of the source has gone wrong", len(names))
	}
	slices.Sort(names)
	return names
}

func embedsPos(ts *goast.TypeSpec) bool {
	st, ok := ts.Type.(*goast.StructType)
	if !ok {
		return false
	}
	for _, f := range st.Fields.List {
		if id, ok := f.Type.(*goast.Ident); ok && len(f.Names) == 0 && id.Name == "Pos" {
			return true
		}
	}
	return false
}
