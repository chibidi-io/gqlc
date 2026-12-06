//go:build codegen_live

// The live half of a label spelled like a wire scalar (bd gqlc-ie2fj.10).
// gqlc accepts a schema label decoded from (:`true`), and codegen emits a
// string-compare decoder for it (test/data/codegen/valid/wire_scalar_label).
// Query text cannot carry the backticks (C6), so a query names the label only
// with the bare openCypher spelling, (:true). What was unmeasured is whether
// the servers accept that spelling, and whether what they hand back carries
// the label string "true".
//
// Each store gets the same three rows:
//
//   - CREATE with the bare spelling of all three words, true, false and null,
//     as node label and relationship types. A refusal here fails naming the
//     statement.
//   - A RAW read of the stored label and types, not through the emission
//     under test, so a decoder that accepted whatever came back cannot pass
//     it.
//   - The generated TrueAndFalse, whose text is MATCH (t:true)-[f:false]->...,
//     decoding the row it matched.
//
// If a server refuses the bare spelling, such a label is unqueryable through
// gqlc, and that is the reason bd gqlc-ie2fj.10 names to reconsider refusing
// it at C6 or at the schema.
//
// The names are spelled into the test-codegen-live-neo4j and
// test-codegen-live-age recipes and declared in internal/liverecipes.LiveArms.

package fixtures_test

import (
	"context"
	"os"
	"testing"
	"time"

	neo4jv5 "github.com/neo4j/neo4j-go-driver/v5/neo4j"
	neo4jv6 "github.com/neo4j/neo4j-go-driver/v6/neo4j"
	"github.com/stretchr/testify/require"

	wslage "github.com/chibidi-io/gqlc/test/data/codegen/valid/wire_scalar_label/golden/apache-age-pgx-v5"
	wslv5 "github.com/chibidi-io/gqlc/test/data/codegen/valid/wire_scalar_label/golden/neo4j-go-v5"
	wslv6 "github.com/chibidi-io/gqlc/test/data/codegen/valid/wire_scalar_label/golden/neo4j-go-v6"
)

// wireScalarSeed writes every wire-scalar word in its bare spelling: a :true
// node with a :false edge to an :Other, and one with a :null edge.
const wireScalarSeed = `CREATE (:true {id: 1})-[:false {weight: 2}]->(:Other {id: 3}), ` +
	`(:true {id: 4})-[:null {since: 5}]->(:Other {id: 6})`

// TestNeo4jAcceptsALabelSpelledLikeAWireScalar is the neo4j half of bd
// gqlc-ie2fj.10, both driver majors against one container.
func TestNeo4jAcceptsALabelSpelledLikeAWireScalar(t *testing.T) {
	if os.Getenv("GQLC_SKIP_LIVE") != "" {
		t.Skip("GQLC_SKIP_LIVE set; skipping live backend containers")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	t.Cleanup(cancel)

	boltURI := startNeo4jContainer(ctx, t)
	auth := neo4jv5.BasicAuth(neo4jUser, neo4jPassword, "")
	driver5, err := neo4jv5.NewDriverWithContext(boltURI, auth)
	require.NoError(t, err, "construct neo4j v5 driver")
	t.Cleanup(func() {
		if err := driver5.Close(ctx); err != nil {
			t.Logf("close v5 driver: %v", err)
		}
	})
	driver6, err := neo4jv6.NewDriver(boltURI, neo4jv6.BasicAuth(neo4jUser, neo4jPassword, ""))
	require.NoError(t, err, "construct neo4j v6 driver")
	t.Cleanup(func() {
		if err := driver6.Close(ctx); err != nil {
			t.Logf("close v6 driver: %v", err)
		}
	})

	raw := func(t *testing.T, cypher string) []map[string]any {
		t.Helper()
		session := driver5.NewSession(ctx, neo4jv5.SessionConfig{AccessMode: neo4jv5.AccessModeWrite})
		defer func() {
			if err := session.Close(ctx); err != nil {
				t.Logf("close the raw session: %v", err)
			}
		}()
		result, err := session.Run(ctx, cypher, nil)
		require.NoError(t, err, "the server refused: %s", cypher)
		records, err := result.Collect(ctx)
		require.NoError(t, err, "the server refused: %s", cypher)
		out := make([]map[string]any, 0, len(records))
		for _, r := range records {
			out = append(out, r.AsMap())
		}
		return out
	}

	raw(t, wireScalarSeed)

	t.Run("the stored label and types are the words themselves", func(t *testing.T) {
		require.Equal(t, []map[string]any{
			{"labels": []any{"true"}, "type": "false"},
			{"labels": []any{"true"}, "type": "null"},
		}, raw(t, "MATCH (t:true)-[e]->(:Other) RETURN labels(t) AS labels, type(e) AS type ORDER BY t.id"))
		require.Len(t, raw(t, "MATCH (:true)-[:null]->(o:Other) RETURN o"), 1,
			"a bare :null relationship type must match the edge the seed wrote")
	})

	want := struct{ t, f, o int64 }{1, 2, 3}
	t.Run("neo4j-go-v5 generated TrueAndFalse", func(t *testing.T) {
		got, err := wslv5.New(driver5).TrueAndFalse(ctx)
		require.NoError(t, err)
		require.Equal(t, []wslv5.TrueAndFalseRow{{T: wslv5.True{ID: want.t}, F: wslv5.False{Weight: want.f}, O: wslv5.Other{ID: want.o}}}, got)
	})
	t.Run("neo4j-go-v6 generated TrueAndFalse", func(t *testing.T) {
		got, err := wslv6.New(driver6).TrueAndFalse(ctx)
		require.NoError(t, err)
		require.Equal(t, []wslv6.TrueAndFalseRow{{T: wslv6.True{ID: want.t}, F: wslv6.False{Weight: want.f}, O: wslv6.Other{ID: want.o}}}, got)
	})
}

// TestAGEAcceptsALabelSpelledLikeAWireScalar is the AGE half of bd
// gqlc-ie2fj.10, on its own container.
func TestAGEAcceptsALabelSpelledLikeAWireScalar(t *testing.T) {
	if os.Getenv("GQLC_SKIP_LIVE") != "" {
		t.Skip("GQLC_SKIP_LIVE set; skipping live backend containers")
	}
	t.Parallel()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)

	pool := agtypeProbePool(ctx, t)
	const graph = "gqlc_wire_scalar_label"
	_, err := pool.Exec(ctx, "SELECT create_graph("+pgQuote(graph)+")")
	require.NoError(t, err, "create graph %s", graph)
	_, err = pool.Exec(ctx,
		"SELECT * FROM cypher("+pgQuote(graph)+", $gqlcprobe$ "+wireScalarSeed+" $gqlcprobe$) AS (v agtype)")
	require.NoError(t, err, "the server refused the bare spelling: %s", wireScalarSeed)

	t.Run("the stored label and types are the words themselves", func(t *testing.T) {
		require.Equal(t, `"true"`, agtypeOneValue(ctx, t, pool, graph, "MATCH (t:true {id: 1}) RETURN label(t)"))
		require.Equal(t, `"false"`, agtypeOneValue(ctx, t, pool, graph, "MATCH (:true)-[e:false]->(:Other) RETURN label(e)"))
		require.Equal(t, `"null"`, agtypeOneValue(ctx, t, pool, graph, "MATCH (:true)-[e:null]->(:Other) RETURN label(e)"))
	})

	t.Run("apache-age-pgx-v5 generated TrueAndFalse", func(t *testing.T) {
		got, err := wslage.New(pool, graph).TrueAndFalse(ctx)
		require.NoError(t, err)
		require.Equal(t, []wslage.TrueAndFalseRow{{T: wslage.True{ID: 1}, F: wslage.False{Weight: 2}, O: wslage.Other{ID: 3}}}, got)
	})
}
