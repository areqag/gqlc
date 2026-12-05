package resolver_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/chibidi-io/gqlc/internal/query/cypher"
	"github.com/chibidi-io/gqlc/internal/resolver"
	"github.com/chibidi-io/gqlc/internal/schema/gql"
)

// TestWithAliasCarriesTheBinding: `WITH x AS y` carries the same entity as
// `WITH x`, under another name. Each row is a query and its twin with the
// carry renamed, and both must resolve to the same model, or fail under the
// same sentinels. The renamed twin used to be refused when it matched y again
// (ErrPartBindingTypeConflict), refused y.prop (ErrOutOfR0Scope), and typed a
// parameter compared with y.prop as unknown (gqlc-jjot2.46).
func TestWithAliasCarriesTheBinding(t *testing.T) {
	outcome := func(schemaPath, src string) string {
		t.Helper()
		src0, err := os.ReadFile(schemaPath)
		if err != nil {
			t.Fatal(err)
		}
		s, err := gql.New().Parse(bytes.NewReader(src0))
		if err != nil {
			t.Fatalf("%s: %v", schemaPath, err)
		}
		q, err := cypher.New(cypher.WithRegistry(resolver.RegR7)).Parse(strings.NewReader(src))
		if err != nil {
			t.Fatalf("parse %q: %v", src, err)
		}
		vq, err := resolver.New(s, resolver.WithRegistry(resolver.RegR7)).Resolve(q)
		if err != nil {
			var hit []string
			for _, sen := range resolver.AllSentinels {
				if errors.Is(err, sen) {
					hit = append(hit, sen.Error())
				}
			}
			return "refused: " + strings.Join(hit, ", ")
		}
		b, err := json.Marshal(vq)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	const (
		social    = "../../test/data/resolver/valid/schemas/social_r4.gql"
		ambiguous = "../../test/data/resolver/invalid/schemas/social_ambiguous.gql"
		plural    = "../../test/data/resolver/valid/schemas/satisfy_plural_edges_inline_subtype.gql"
		widened   = "../../test/data/resolver/invalid/schemas/satisfy_plural_edges_inline_subtype.gql"
	)
	for _, row := range []struct {
		schema, plain, renamed string
		refused                bool
	}{
		{
			social,
			"MATCH (x:Post) WITH x MATCH (x)<-[:LIKES]-(p:Person) RETURN x AS o, p.name AS n",
			"MATCH (x:Post) WITH x AS y MATCH (y)<-[:LIKES]-(p:Person) RETURN y AS o, p.name AS n", false,
		},
		{
			social,
			"MATCH (x:Post) WITH x RETURN x.title AS o",
			"MATCH (x:Post) WITH x AS y RETURN y.title AS o", false,
		},
		{
			social,
			"MATCH (a:Post) WITH a WHERE a.title = $p RETURN a AS o",
			"MATCH (a:Post) WITH a AS b WHERE b.title = $p RETURN b AS o", false,
		},
		{
			ambiguous,
			"MATCH (a:Post) WITH a WHERE a.title = $p RETURN a AS o",
			"MATCH (a:Post) WITH a AS b WHERE b.title = $p RETURN b AS o", true,
		},
		{
			social,
			"MATCH (:Person)-[r:LIKES]->(:Post) WITH r RETURN r.likedAt AS o",
			"MATCH (:Person)-[r:LIKES]->(:Post) WITH r AS e RETURN e.likedAt AS o", false,
		},
		{
			social,
			"OPTIONAL MATCH (x:Post) WITH x RETURN x AS o",
			"OPTIONAL MATCH (x:Post) WITH x AS y RETURN y AS o", false,
		},
		{
			social,
			"OPTIONAL MATCH (x:Post) WITH x MATCH (x) RETURN x AS o",
			"OPTIONAL MATCH (x:Post) WITH x AS y MATCH (y) RETURN y AS o", false,
		},
		{
			social,
			"OPTIONAL MATCH (p:Person)-[:LIKES]->(x:Post) WITH p, x MATCH (x) RETURN p AS o",
			"OPTIONAL MATCH (p:Person)-[:LIKES]->(x:Post) WITH p, x AS y MATCH (y) RETURN p AS o", false,
		},
		{
			social,
			"OPTIONAL MATCH (x:Post) WITH x OPTIONAL MATCH (x)<-[r:LIKES]-(p:Person) MATCH (x) RETURN r AS o, x AS o2",
			"OPTIONAL MATCH (x:Post) WITH x AS y OPTIONAL MATCH (y)<-[r:LIKES]-(p:Person) MATCH (y) RETURN r AS o, y AS o2", false,
		},
		{
			social,
			"MATCH (a:Person)-[:LIKES]->(b:Post) WITH a, b MATCH (a)-[:LIKES]->(b) RETURN a AS o1, b AS o2",
			"MATCH (a:Person)-[:LIKES]->(b:Post) WITH a AS b, b AS a MATCH (b)-[:LIKES]->(a) RETURN b AS o1, a AS o2", false,
		},
		{
			social,
			"MATCH (x:Post) WITH x MATCH (x:Person) RETURN x AS o",
			"MATCH (x:Post) WITH x AS y MATCH (y:Person) RETURN y AS o", true,
		},
		{
			social,
			"OPTIONAL MATCH (p:Person)-[:LIKES]->(x:Post) WITH p, x WITH p, x MATCH (x) RETURN p AS o",
			"OPTIONAL MATCH (p:Person)-[:LIKES]->(x:Post) WITH p, x WITH p, x AS y MATCH (y) RETURN p AS o", false,
		},
		{
			social,
			"OPTIONAL MATCH (n0:Post) WITH * OPTIONAL MATCH (n0)<-[r:LIKES]-(n6:Person) WITH n0, n6 MATCH (n6) RETURN n0 AS o",
			"OPTIONAL MATCH (n0:Post) WITH * OPTIONAL MATCH (n0)<-[r:LIKES]-(n6:Person) WITH n0 AS z, n6 MATCH (n6) RETURN z AS o", false,
		},
		{
			social,
			"MATCH (x)-[:LIKES]->(:Post) WITH x MATCH (x)-[:KNOWS]->(z) RETURN x AS o, z AS o2",
			"MATCH (x)-[:LIKES]->(:Post) WITH x AS y MATCH (y)-[:KNOWS]->(z) RETURN y AS o, z AS o2", false,
		},
		{
			social,
			"MATCH (x) WITH x MATCH (x)-[:KNOWS]->(z) RETURN x AS o",
			"MATCH (x) WITH x AS y MATCH (y)-[:KNOWS]->(z) RETURN y AS o", true,
		},
		{
			social,
			"MATCH (x) WITH x RETURN x.name AS o",
			"MATCH (x) WITH x AS y RETURN y.name AS o", true,
		},
		{
			social,
			"MATCH (:Person)-[r:KNOWS*1..2]->(:Person) WITH r RETURN r AS o",
			"MATCH (:Person)-[r:KNOWS*1..2]->(:Person) WITH r AS e RETURN e AS o", false,
		},
		{
			social,
			"MATCH (:Person)-[r]->(:Post) WITH r RETURN r AS o",
			"MATCH (:Person)-[r]->(:Post) WITH r AS e RETURN e AS o", true,
		},
		{
			social,
			"MATCH (:Person)-[r]->(:Post) WITH r MATCH (a)-[r]->(b) RETURN a AS o, b AS o2",
			"MATCH (:Person)-[r]->(:Post) WITH r AS e MATCH (a)-[e]->(b) RETURN a AS o, b AS o2", true,
		},
		{
			social,
			"MATCH (:Person)-[r:KNOWS*1..2]->(:Person) WITH r MATCH (a)-[r*1..2]->(b) RETURN a AS o",
			"MATCH (:Person)-[r:KNOWS*1..2]->(:Person) WITH r AS e MATCH (a)-[e*1..2]->(b) RETURN a AS o", true,
		},
		{plural, "MATCH (p:Person) OPTIONAL MATCH (p)-[q:WORKS_AT]->(c) OPTIONAL MATCH (c)-[h:HAS_DESK]->(d:Desk) WITH c MATCH (e:Employee)-[w:WORKS_AT]->(c) RETURN c AS o", "MATCH (p:Person) OPTIONAL MATCH (p)-[q:WORKS_AT]->(c) OPTIONAL MATCH (c)-[h:HAS_DESK]->(d:Desk) WITH c AS k MATCH (e:Employee)-[w:WORKS_AT]->(k) RETURN k AS o", false},
		{plural, "MATCH (p:Person) OPTIONAL MATCH (p)-[q:WORKS_AT]->(c) OPTIONAL MATCH (c)-[h:HAS_DESK]->(d:Desk) WITH c MATCH (e:Employee)-[w:WORKS_AT]->(c) RETURN c.largeId AS o", "MATCH (p:Person) OPTIONAL MATCH (p)-[q:WORKS_AT]->(c) OPTIONAL MATCH (c)-[h:HAS_DESK]->(d:Desk) WITH c AS k MATCH (e:Employee)-[w:WORKS_AT]->(k) RETURN k.largeId AS o", false},
		{plural, "MATCH (p:Person)-[q:WORKS_AT]->(c) WITH c RETURN c AS o", "MATCH (p:Person)-[q:WORKS_AT]->(c) WITH c AS k RETURN k AS o", true},
		{plural, "MATCH (p:Person)-[q:WORKS_AT]->(c) WITH c RETURN c.largeId AS o", "MATCH (p:Person)-[q:WORKS_AT]->(c) WITH c AS k RETURN k.largeId AS o", true},
		{plural, "MATCH (p:Person)-[q:WORKS_AT]->(c) WITH c MATCH (e:Employee)-[w:WORKS_AT]->(c) RETURN c AS o", "MATCH (p:Person)-[q:WORKS_AT]->(c) WITH c AS k MATCH (e:Employee)-[w:WORKS_AT]->(k) RETURN k AS o", true},
		{plural, "MATCH (p:Person)-[q]->(c) WITH q RETURN q AS o", "MATCH (p:Person)-[q]->(c) WITH q AS k RETURN k AS o", true},
		// c is widened, not deferred, so the downstream refusal reads which
		// sentinel to use off the carried pluralByInference lane.
		{widened, "MATCH (p:Person)-[q:WORKS_AT]->(c) OPTIONAL MATCH (c)-[h:HAS_DESK]->(d:Desk) WITH c RETURN c AS o", "MATCH (p:Person)-[q:WORKS_AT]->(c) OPTIONAL MATCH (c)-[h:HAS_DESK]->(d:Desk) WITH c AS k RETURN k AS o", true},
		{widened, "MATCH (p:Person)-[q:WORKS_AT]->(c) OPTIONAL MATCH (c)-[h:HAS_DESK]->(d:Desk) WITH c WITH c RETURN c AS o", "MATCH (p:Person)-[q:WORKS_AT]->(c) OPTIONAL MATCH (c)-[h:HAS_DESK]->(d:Desk) WITH c AS k WITH k AS m RETURN m AS o", true},
		{social, "MATCH (:Person)-[r:LIKES|AUTHORED]->(:Post) WITH r RETURN r.likedAt AS o", "MATCH (:Person)-[r:LIKES|AUTHORED]->(:Post) WITH r AS e RETURN e.likedAt AS o", false},
		// A CALL YIELD scalar renamed by WITH keeps its CALL slot, so matching
		// it again as an entity is refused as its plain twin is.
		{social, "CALL test.labels() YIELD label WITH label RETURN label AS o", "CALL test.labels() YIELD label WITH label AS lbl RETURN lbl AS o", false},
		{social, "CALL test.labels() YIELD label WITH label WITH label RETURN label AS o", "CALL test.labels() YIELD label WITH label AS lbl WITH lbl AS l2 RETURN l2 AS o", false},
		{social, "CALL test.labels() YIELD label WITH label MATCH (label) RETURN label AS o", "CALL test.labels() YIELD label WITH label AS lbl MATCH (lbl) RETURN lbl AS o", true},
		{social, "CALL test.labels() YIELD label WITH label MATCH (label:Post) RETURN label AS o", "CALL test.labels() YIELD label WITH label AS lbl MATCH (lbl:Post) RETURN lbl AS o", true},
		{social, "CALL test.labels() YIELD label WITH label MATCH (label)<-[:LIKES]-(p:Person) RETURN p AS o", "CALL test.labels() YIELD label WITH label AS lbl MATCH (lbl)<-[:LIKES]-(p:Person) RETURN p AS o", true},
		{social, "CALL test.labels() YIELD label WITH label MATCH ()-[label:LIKES]->() RETURN label AS o", "CALL test.labels() YIELD label WITH label AS lbl MATCH ()-[lbl:LIKES]->() RETURN lbl AS o", true},
	} {
		want := outcome(row.schema, row.plain)
		if got := strings.HasPrefix(want, "refused"); got != row.refused {
			t.Errorf("%s: %s, want refused=%v", row.plain, want, row.refused)
		}
		if got := outcome(row.schema, row.renamed); got != want {
			t.Errorf("%s\n got  %s\n want %s (from %s)", row.renamed, got, want, row.plain)
		}
	}
}
