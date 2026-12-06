package resolver_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/chibidi-io/gqlc/internal/query/cypher"
	"github.com/chibidi-io/gqlc/internal/resolver"
	"github.com/chibidi-io/gqlc/internal/schema/gql"
)

// demoteOrderSchema is the smallest schema gqlc-jjot2.20 reproduced on:
// a Person-KNOWS->Post edge for the first OPTIONAL group, and a Post-AUTHORED->Post
// edge with a NOT NULL property for the later one.
const demoteOrderSchema = `CREATE PROPERTY GRAPH TYPE G AS {
    (n0 :Person { name :: SMALLINT }),
    (n1 :Post),
    DIRECTED EDGE TYPE KNOWS01 LABEL KNOWS CONNECTING (n1 <- n0),
    DIRECTED EDGE TYPE AUTHORED11 :AUTHORED { name :: SMALLINT NOT NULL } CONNECTING (n1 TO n1)
}`

// TestCarriedGroupProofIsOrderIndependent: MATCH (n2) proves n2, which proves
// the first OPTIONAL group and so n0. n0 is also a member of the later OPTIONAL
// MATCH's group, which n0's being bound does not prove, so r5 can still be
// null. Across the WITH, that answer used to follow map iteration order, about
// half the time each way (gqlc-jjot2.20). Every call must give one answer, and
// it must be the one the same query gives without the WITH.
//
// One call on the old code had about an even chance of either answer, so 64
// calls agreeing by luck is about 2^-63.
func TestCarriedGroupProofIsOrderIndependent(t *testing.T) {
	s, err := gql.New().Parse(strings.NewReader(demoteOrderSchema))
	if err != nil {
		t.Fatal(err)
	}
	nullable := func(src string) bool {
		t.Helper()
		q, err := cypher.New().Parse(strings.NewReader(src))
		if err != nil {
			t.Fatalf("parse %q: %v", src, err)
		}
		vq, err := resolver.New(s).Resolve(q)
		if err != nil {
			t.Fatalf("resolve %q: %v", src, err)
		}
		p, ok := vq.Columns[0].Type.(resolver.ResolvedProperty)
		if !ok {
			t.Fatalf("resolve %q: column 0 is %T, want ResolvedProperty", src, vq.Columns[0].Type)
		}
		return p.Nullable
	}

	const (
		single  = "OPTIONAL MATCH (n0:Post)<-[r1:KNOWS]-(n2:Person) MATCH (n2) OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) RETURN r5.name"
		carried = "OPTIONAL MATCH (n0:Post)<-[r1:KNOWS]-(n2:Person) WITH * MATCH (n2) OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) RETURN r5.name"
	)
	if !nullable(single) {
		t.Fatalf("%q: r5.name is not nullable; the later OPTIONAL MATCH can fail to match", single)
	}
	for i := range 64 {
		if !nullable(carried) {
			t.Fatalf("call %d of %q: r5.name is not nullable, unlike the same query without the WITH", i, carried)
		}
	}
}

// TestCarriedNameDoesNotProveALaterOptionalGroup: each row is a query and its
// twin with WITH boundaries added, and both must give every column the same
// nullability, the one written down. A carried name re-declared under a later
// OPTIONAL MATCH is bound before that clause runs, so proving it says nothing
// about whether the clause matched; the WITH twins used to demote the later
// group's members anyway (gqlc-jjot2.27). The last rows pin the other
// direction, which must survive: the later group being proven still proves the
// carried name, in the same Part and across a further WITH.
func TestCarriedNameDoesNotProveALaterOptionalGroup(t *testing.T) {
	s, err := gql.New().Parse(strings.NewReader(demoteOrderSchema))
	if err != nil {
		t.Fatal(err)
	}
	nullability := func(src string) string {
		t.Helper()
		q, err := cypher.New().Parse(strings.NewReader(src))
		if err != nil {
			t.Fatalf("parse %q: %v", src, err)
		}
		vq, err := resolver.New(s).Resolve(q)
		if err != nil {
			t.Fatalf("resolve %q: %v", src, err)
		}
		var out []string
		for _, c := range vq.Columns {
			raw, err := json.Marshal(c.Type)
			if err != nil {
				t.Fatal(err)
			}
			var typ struct {
				Nullable *bool `json:"nullable"`
			}
			if err := json.Unmarshal(raw, &typ); err != nil || typ.Nullable == nil {
				t.Fatalf("resolve %q: column %s has no nullable field: %s", src, c.Name, raw)
			}
			mark := "!"
			if *typ.Nullable {
				mark = "?"
			}
			out = append(out, c.Name+mark)
		}
		return strings.Join(out, " ")
	}

	for _, row := range []struct {
		want    string // column name, then ? for nullable or ! for not
		queries []string
	}{
		{"r5.name? n6? r5? n0!", []string{
			"OPTIONAL MATCH (n0:Post) OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) MATCH (n0) RETURN r5.name, n6, r5, n0",
			"OPTIONAL MATCH (n0:Post) WITH * OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) MATCH (n0) RETURN r5.name, n6, r5, n0",
			"OPTIONAL MATCH (n0:Post) WITH n0 OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) MATCH (n0) RETURN r5.name, n6, r5, n0",
			"OPTIONAL MATCH (n0:Post) WITH * WITH * OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) MATCH (n0) RETURN r5.name, n6, r5, n0",
			"OPTIONAL MATCH (n0:Post) WITH * OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) WITH * MATCH (n0) RETURN r5.name, n6, r5, n0",
		}},
		{"r5.name? n1! r5? n0!", []string{
			"OPTIONAL MATCH (n0:Post), (n1:Post) OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n1) MATCH (n0) RETURN r5.name, n1, r5, n0",
			"OPTIONAL MATCH (n0:Post), (n1:Post) WITH * OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n1) MATCH (n0) RETURN r5.name, n1, r5, n0",
		}},
		{"r5.name? n1! r5? n0!", []string{
			"OPTIONAL MATCH (n0:Post) OPTIONAL MATCH (n1:Post) OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n1) MATCH (n0), (n1) RETURN r5.name, n1, r5, n0",
			"OPTIONAL MATCH (n0:Post) OPTIONAL MATCH (n1:Post) WITH n0, n1 OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n1) MATCH (n0), (n1) RETURN r5.name, n1, r5, n0",
		}},
		{"r5.name? n6? r5? n0!", []string{
			"MATCH (n0:Post) OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) RETURN r5.name, n6, r5, n0",
			"MATCH (n0:Post) WITH * OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) RETURN r5.name, n6, r5, n0",
		}},
		{"r5.name! n6! r5! n0!", []string{
			"OPTIONAL MATCH (n0:Post) OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) MATCH (n6) RETURN r5.name, n6, r5, n0",
			"OPTIONAL MATCH (n0:Post) WITH * OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) MATCH (n6) RETURN r5.name, n6, r5, n0",
			"OPTIONAL MATCH (n0:Post) WITH * OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) WITH * MATCH (n6) RETURN r5.name, n6, r5, n0",
		}},
		// r5 is not carried here, so only n0's passive membership of the
		// second group reaches it; the second WITH re-exports that membership.
		{"n6! n0!", []string{
			"OPTIONAL MATCH (n0:Post) OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) MATCH (n6) RETURN n6, n0",
			"OPTIONAL MATCH (n0:Post) WITH * OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) WITH n0, n6 MATCH (n6) RETURN n6, n0",
			"OPTIONAL MATCH (n0:Post) WITH * OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) WITH n0, n6 WITH n0, n6 MATCH (n6) RETURN n6, n0",
			"OPTIONAL MATCH (n0:Post) WITH * OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) WITH n0, n6 WITH * MATCH (n6) RETURN n6, n0",
		}},
		// Proving the second group demotes n0, its passive member, and n0
		// witnesses the first group, so n1 is proven as well (gqlc-jjot2.48).
		{"n0! n1! n6!", []string{
			"OPTIONAL MATCH (n0:Post)<-[r1:KNOWS]-(n1:Person) OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) MATCH (n6) RETURN n0, n1, n6",
			"OPTIONAL MATCH (n0:Post)<-[r1:KNOWS]-(n1:Person) WITH n0, n1 OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) MATCH (n6) RETURN n0, n1, n6",
			"OPTIONAL MATCH (n0:Post)<-[r1:KNOWS]-(n1:Person) WITH n0, n1 OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) WITH n6, n1, n0 MATCH (n6) RETURN n0, n1, n6",
			"OPTIONAL MATCH (n0:Post)<-[r1:KNOWS]-(n1:Person) WITH * OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) WITH * MATCH (n6) RETURN n0, n1, n6",
		}},
		// The same cascade started by a required edge rather than a bare
		// re-reference: the edge fixed point proves n6, and only a further
		// group round reaches n1.
		{"n0! n1! n6!", []string{
			"OPTIONAL MATCH (n0:Post)<-[r1:KNOWS]-(n1:Person) OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) MATCH (n6)<-[:AUTHORED]-(x:Post) RETURN n0, n1, n6",
			"OPTIONAL MATCH (n0:Post)<-[r1:KNOWS]-(n1:Person) WITH * OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) WITH * MATCH (n6)<-[:AUTHORED]-(x:Post) RETURN n0, n1, n6",
			"OPTIONAL MATCH (n0:Post)<-[r1:KNOWS]-(n1:Person) WITH * OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) WITH n6, n1, n0 MATCH (n6)<-[:AUTHORED]-(x:Post) RETURN n0, n1, n6",
		}},
		// The edge fixed point proves n6 and its group demotes n0, which is
		// no edge's endpoint here, so only another group round reaches n1. The
		// single-Part spelling gives n0? n1?: there n0 is not a member of the
		// second group at all, the same-Part second-reference gap
		// docs/specs/model-change-ay9-optional-group.md leaves open (Class B).
		{"n0! n1! n6!", []string{
			"OPTIONAL MATCH (n0:Post)<-[r1:KNOWS]-(n1:Person) WITH * OPTIONAL MATCH (n0), (n6:Post) MATCH (n6)<-[:AUTHORED]-(x:Post) RETURN n0, n1, n6",
			"OPTIONAL MATCH (n0:Post)<-[r1:KNOWS]-(n1:Person) WITH * OPTIONAL MATCH (n0), (n6:Post) WITH * MATCH (n6)<-[:AUTHORED]-(x:Post) RETURN n0, n1, n6",
		}},
		// Proving c proves the second group, whose edge r2 proves a and so the first
		// group. That holds after a WITH that drops a and r2: the implication
		// between the two groups is carried by group id (gqlc-jjot2.50).
		{"b! c!", []string{
			"OPTIONAL MATCH (a:Post)<-[r1:KNOWS]-(b:Person) OPTIONAL MATCH (a)<-[r2:AUTHORED]-(c:Post) MATCH (c) RETURN b, c",
			"OPTIONAL MATCH (a:Post)<-[r1:KNOWS]-(b:Person) OPTIONAL MATCH (a)<-[r2:AUTHORED]-(c:Post) WITH c, b MATCH (c) RETURN b, c",
			"OPTIONAL MATCH (a:Post)<-[r1:KNOWS]-(b:Person) OPTIONAL MATCH (a)<-[r2:AUTHORED]-(c:Post) WITH * MATCH (c) RETURN b, c",
			"OPTIONAL MATCH (a:Post)<-[r1:KNOWS]-(b:Person) WITH a, b OPTIONAL MATCH (a)<-[r2:AUTHORED]-(c:Post) WITH c, b MATCH (c) RETURN b, c",
		}},
		// The implication runs one way: the first group matching says nothing about the second.
		// The same with the link on r2's source side rather than its target.
		{"b! c!", []string{
			"OPTIONAL MATCH (a:Person)-[r1:KNOWS]->(b:Post) OPTIONAL MATCH (a)-[r2:KNOWS]->(c:Post) MATCH (c) RETURN b, c",
			"OPTIONAL MATCH (a:Person)-[r1:KNOWS]->(b:Post) OPTIONAL MATCH (a)-[r2:KNOWS]->(c:Post) WITH c, b MATCH (c) RETURN b, c",
		}},
		// n0 is only a passive member of the two later groups, so proving n8
		// proves n0 and n0's own group, never n6's group (gqlc-jjot2.50 review).
		{"n6? n8! n0!", []string{
			"OPTIONAL MATCH (n0:Post) OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) OPTIONAL MATCH (n0)<-[r7:AUTHORED]-(n8:Post) MATCH (n8) RETURN n6, n8, n0",
			"OPTIONAL MATCH (n0:Post) WITH n0 OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) OPTIONAL MATCH (n0)<-[r7:AUTHORED]-(n8:Post) MATCH (n8) RETURN n6, n8, n0",
			"OPTIONAL MATCH (n0:Post) WITH n0 OPTIONAL MATCH (n0)<-[r5:AUTHORED]-(n6:Post) OPTIONAL MATCH (n0)<-[r7:AUTHORED]-(n8:Post) WITH n6, n8, n0 MATCH (n8) RETURN n6, n8, n0",
		}},
		{"b! c?", []string{
			"OPTIONAL MATCH (a:Post)<-[r1:KNOWS]-(b:Person) OPTIONAL MATCH (a)<-[r2:AUTHORED]-(c:Post) MATCH (b) RETURN b, c",
			"OPTIONAL MATCH (a:Post)<-[r1:KNOWS]-(b:Person) OPTIONAL MATCH (a)<-[r2:AUTHORED]-(c:Post) WITH c, b MATCH (b) RETURN b, c",
		}},
		// A zero-hop lower bound means r2 need not exist where its group matched, so it proves nothing about a.
		{"b? c!", []string{
			"OPTIONAL MATCH (a:Post)<-[r1:KNOWS]-(b:Person) OPTIONAL MATCH (a)<-[r2:AUTHORED*0..2]-(c:Post) MATCH (c) RETURN b, c",
			"OPTIONAL MATCH (a:Post)<-[r1:KNOWS]-(b:Person) OPTIONAL MATCH (a)<-[r2:AUTHORED*0..2]-(c:Post) WITH c, b MATCH (c) RETURN b, c",
		}},
		// No edge links b's group to c's, so there is nothing to carry.
		{"b? c!", []string{
			"MATCH (a:Post) OPTIONAL MATCH (a)<-[r2:AUTHORED]-(c:Post) OPTIONAL MATCH (b:Person) MATCH (c) RETURN b, c",
			"MATCH (a:Post) OPTIONAL MATCH (a)<-[r2:AUTHORED]-(c:Post) OPTIONAL MATCH (b:Person) WITH b, c MATCH (c) RETURN b, c",
		}},
		// A chain of three groups, each Part dropping the link before it. In the last
		// spelling the implication crosses a Part that declares no edge at all.
		{"b! d!", []string{
			"OPTIONAL MATCH (a:Post)<-[r1:KNOWS]-(b:Person) OPTIONAL MATCH (a)<-[r2:AUTHORED]-(c:Post) OPTIONAL MATCH (c)<-[r3:AUTHORED]-(d:Post) MATCH (d) RETURN b, d",
			"OPTIONAL MATCH (a:Post)<-[r1:KNOWS]-(b:Person) OPTIONAL MATCH (a)<-[r2:AUTHORED]-(c:Post) WITH b, c OPTIONAL MATCH (c)<-[r3:AUTHORED]-(d:Post) WITH b, d MATCH (d) RETURN b, d",
			"OPTIONAL MATCH (a:Post)<-[r1:KNOWS]-(b:Person) OPTIONAL MATCH (a)<-[r2:AUTHORED]-(c:Post) WITH b, c OPTIONAL MATCH (c)<-[r3:AUTHORED]-(d:Post) WITH b, d WITH b, d MATCH (d) RETURN b, d",
		}},
	} {
		for _, src := range row.queries {
			if got := nullability(src); got != row.want {
				t.Errorf("%s\n got  %s\n want %s", src, got, row.want)
			}
		}
	}
}

// TestUnionWidensADemotedColumn is the #3126 reviewer's query. Its first branch
// proves b (gqlc-jjot2.50), and its second leaves b nullable. Before the UNION
// widened nullability, every such demotion gain turned this into
// ErrUnionColumnMismatch. Now the column is nullable (gqlc-jjot2.53).
func TestUnionWidensADemotedColumn(t *testing.T) {
	s, err := gql.New().Parse(strings.NewReader(demoteOrderSchema))
	if err != nil {
		t.Fatal(err)
	}
	const (
		proved = "OPTIONAL MATCH (a:Post)<-[r1:KNOWS]-(b:Person) OPTIONAL MATCH (a)<-[r2:AUTHORED]-(c:Post) WITH c, b MATCH (c) RETURN b, c"
		open   = "OPTIONAL MATCH (b:Person) OPTIONAL MATCH (c:Post) RETURN b, c"
	)
	nullable := func(src string) []bool {
		t.Helper()
		q, err := cypher.New().Parse(strings.NewReader(src))
		if err != nil {
			t.Fatalf("parse %q: %v", src, err)
		}
		vq, err := resolver.New(s).Resolve(q)
		if err != nil {
			t.Fatalf("resolve %q: %v", src, err)
		}
		var out []bool
		for _, c := range vq.Columns {
			n, ok := c.Type.(resolver.ResolvedNode)
			if !ok {
				t.Fatalf("resolve %q: column %s is %T, want ResolvedNode", src, c.Name, c.Type)
			}
			out = append(out, n.Nullable)
		}
		return out
	}
	if got := nullable(proved); got[0] || got[1] {
		t.Fatalf("%q: b, c nullable = %v, want both proven; the UNION below would not exercise the widening", proved, got)
	}
	if got := nullable(proved + " UNION " + open); !got[0] || !got[1] {
		t.Errorf("UNION of the proven branch and an open one: b, c nullable = %v, want both nullable", got)
	}
	if got := nullable(open + " UNION " + proved); !got[0] || !got[1] {
		t.Errorf("the same UNION with the nullable branch first: b, c nullable = %v, want both nullable", got)
	}
}
