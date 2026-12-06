package gql_test

// TEMPORARY: the differential test of ADR 0052's parity phase (Testing 4, bd
// gqlc-ie2fj.3). It runs both pipelines — the ANTLR listener and the
// hand-written ISO parser with its lowering — over every schema file the tree
// holds and over the FuzzGQLParse and FuzzGQLLoad corpora, and requires them to
// agree on accept or reject, on the resulting Schema, and on the sentinel. The
// cutover (bd gqlc-ie2fj.4) deletes it with the ANTLR pipeline.
//
// Every disagreement is triaged, one of three ways:
//
//   - The ISO parser has not written a production the input reaches yet
//     (parser.ErrUnimplemented). That is the parser growing, not a verdict on
//     either pipeline: the row is logged, naming the production and the area
//     that owns it, and it turns into an agreement, or into a divergence that
//     must be triaged, when the area lands. No table row is needed or allowed.
//   - A row in knownDivergences: the input, the pipelineOutcome each pipeline gives, a
//     reason and a bead. A row is either an ANTLR defect, which the cutover
//     resolves by taking the ISO pipelineOutcome, or a parser question filed under
//     gqlc-ie2fj.2, which is worked around here only until it is settled.
//   - The ANTLR pipeline refused the input before parsing it, at a statement's
//     first token (ErrUnsupportedStatement) or on a pre-scan over the tokens
//     (ErrLikeGraphSource, ErrNestingTooDeep, ErrPathTooLong), and the ISO
//     parser, which parses first, found the input malformed (refusedUnparsed).
//     Both reject; ANTLR never looked at the syntax, so it has no verdict on
//     it to disagree with. That is a class, not an input: as query areas land,
//     inputs that were pending move into it, so it is a rule and not rows.
//   - Anything else fails the test: fix the lowering, or add a row.
//
// The two jjot2.31 rows fall inside the class's pre-scan arm as well. They
// are kept, as explicit pins of the inputs that motivated the class; recorded
// rows are checked first, so they still have to hold exactly.
//
// A row whose input no longer diverges as recorded fails too, so the table
// shrinks as the parser grows rather than collecting stale excuses.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	isoparser "github.com/chibidi-io/gqlc/internal/gql/parser"
	"github.com/chibidi-io/gqlc/internal/schema"
	"github.com/chibidi-io/gqlc/internal/schema/gql"
)

// pipelineOutcome is what one pipeline made of one input, reduced to what the two
// must agree on. Class is "accept", "syntax", "unimplemented", one or more
// sentinel names joined by "+", or "other".
type pipelineOutcome struct {
	class  string
	schema schema.Schema
	err    error
}

func (o pipelineOutcome) String() string {
	if o.err == nil {
		return o.class
	}
	return fmt.Sprintf("%s (%v)", o.class, o.err)
}

// sentinelNames names every sentinel a caller may match, leaves and classes.
var sentinelNames = func() map[string]error {
	out := map[string]error{
		"ErrUnsupportedSource": gql.ErrUnsupportedSource,
		"ErrCopyOfSource":      gql.ErrCopyOfSource,
	}
	for name, err := range allSentinels {
		out[name] = err
	}
	return out
}()

func classify(s schema.Schema, err error) pipelineOutcome {
	if err == nil {
		return pipelineOutcome{class: "accept", schema: s}
	}
	var unimpl isoparser.ErrUnimplemented
	if errors.As(err, &unimpl) {
		return pipelineOutcome{class: "unimplemented", err: err}
	}
	var names []string
	for name, sentinel := range sentinelNames {
		if errors.Is(err, sentinel) {
			names = append(names, name)
		}
	}
	if len(names) > 0 {
		slices.Sort(names)
		return pipelineOutcome{class: strings.Join(names, "+"), err: err}
	}
	if isSyntaxError(err) {
		return pipelineOutcome{class: "syntax", err: err}
	}
	return pipelineOutcome{class: "other", err: err}
}

// agree reports whether two outcomes are the same: the same class, and for an
// accept, the same Schema. Two syntax errors agree wherever they are: the
// pipelines word and place them differently, and what callers branch on is
// that the input is not GQL.
func agree(a, b pipelineOutcome) bool {
	if a.class != b.class {
		return false
	}
	return a.class != "accept" || assert.ObjectsAreEqual(a.schema, b.schema)
}

// divergence is a recorded disagreement: what each pipeline gives, as an
// pipelineOutcome class, why, and the bead that owns it.
type divergence struct {
	antlr, iso string
	reason     string
	bead       string
}

// Reasons shared by several rows.
const (
	// The ISO parser follows the free BNF, in which a <relative directory
	// path> reaches a solidus and directories only after two double periods
	// or more: ../s/gt is not derivable (..s/gt is), and ../../s/gt is.
	// GQL.g4 admits ../s/gt, and the corpus and loader tests spell a one-level
	// climb that way. Whether gqlc keeps reading it is a parser question.
	reasonRelativePath = "ISO's <relative directory path> admits no ../ before a single climb's directories; GQL.g4 does"

	// UNDIRECTED EDGE ... CONNECTING (a TO b): TO is a <connector pointing
	// right> and a <connector undirected> both. GQL.g4 takes its first
	// alternative, so the pair is always directed and contradicts the kind
	// (ErrEdgeKindArcMismatch); the ISO parser reads TO by the phrase's kind
	// (internal/gql/parser/edge.go), so the edge is a consistently undirected
	// one and is refused as that (ErrUndirectedEdge). The mismatch is an
	// artefact of ANTLR's rule order: an ANTLR defect.
	reasonPrescan = "ANTLR defect: its bracket-depth pre-scan refuses before the parser runs, so input that is not GQL from its first token is reported as too deep; the ISO parser reports the syntax error, and the pre-scan goes at cutover (ADR 0052 Phasing 3)"

	// Invalid UTF-8 (bd gqlc-ie2fj.2.11). ANTLR's input stream turns a byte
	// that is not UTF-8 into U+FFFD, so a bad byte in a comment is accepted
	// and one in a delimited name mints a name holding U+FFFD; the ISO lexer
	// refuses the byte where it stands. Decided: the refusal stands, as a
	// syntax error with no sentinel of its own. A name nobody wrote is the
	// worse outcome, and a schema file is text.
	reasonInvalidUTF8 = "ANTLR defect: invalid UTF-8 becomes U+FFFD and is accepted, even into a name; the ISO lexer refuses it (decided, bd gqlc-ie2fj.2.11)"

	reasonConnectorTO = "ANTLR defect: GQL.g4's rule order reads TO as directed whatever the edge kind; the ISO parser reads it by the kind"
)

// knownDivergences is keyed by input name, as the test names it.
var knownDivergences = map[string]divergence{
	"corpus/17-references/copy_of_relative_up.gql": {
		antlr: "ErrReferenceOutsideCatalogue", iso: "syntax", reason: reasonRelativePath, bead: relativePathBead,
	},
	"corpus/17-references/copy_of_chain_climb.gql": {
		antlr: "accept", iso: "syntax", reason: reasonRelativePath, bead: relativePathBead,
	},
	"corpus/17-references/sub/climber.gql": {
		antlr: "ErrReferenceOutsideCatalogue", iso: "syntax", reason: reasonRelativePath, bead: relativePathBead,
	},
	"fuzz/FuzzGQLParse/gqlc-jjot2.31": {
		antlr: "ErrNestingTooDeep", iso: "syntax", reason: reasonPrescan, bead: cutoverBead,
	},
	"fuzz/FuzzGQLLoad/gqlc-jjot2.31": {
		antlr: "ErrNestingTooDeep", iso: "syntax", reason: reasonPrescan, bead: cutoverBead,
	},
	"utf8/comment": {
		antlr: "accept", iso: "syntax", reason: reasonInvalidUTF8, bead: utf8Bead,
	},
	"utf8/delimited-name": {
		antlr: "accept", iso: "syntax", reason: reasonInvalidUTF8, bead: utf8Bead,
	},
	"corpus/18.3-edge-type/kind_undirected_connector_to.gql": {
		antlr: "ErrEdgeKindArcMismatch", iso: "ErrUndirectedEdge", reason: reasonConnectorTO, bead: cutoverBead,
	},
}

// The beads the rows name.
const (
	relativePathBead = "gqlc-ie2fj.2.23"
	utf8Bead         = "gqlc-ie2fj.2.11"
	cutoverBead      = "gqlc-ie2fj.4"
)

// differentialInput is one input: a name, and how to run it on a pipeline.
type differentialInput struct {
	name string
	run  func(iso bool) pipelineOutcome
}

func TestPipelinesAgree(t *testing.T) {
	inputs := differentialInputs(t)
	require.NotEmpty(t, inputs)

	pending := map[string]int{}
	seen := map[string]bool{}
	for _, in := range inputs {
		t.Run(in.name, func(t *testing.T) {
			antlr, iso := in.run(false), in.run(true)
			row, recorded := knownDivergences[in.name]
			seen[in.name] = recorded
			switch {
			case iso.class == "unimplemented" && !recorded:
				pending[unimplementedProduction(iso.err)]++
				t.Logf("pending: the ISO parser does not parse this input yet: %v", iso.err)
			case !recorded && refusedUnparsed(antlr, iso):
				t.Logf("ANTLR refused before parsing, the ISO parser found a syntax error: %v / %v", antlr, iso)
			case recorded:
				require.Equal(t, row.antlr, antlr.class, "row %s: ANTLR pipelineOutcome moved: %v", row.bead, antlr)
				require.Equal(t, row.iso, iso.class, "row %s: ISO pipelineOutcome moved: %v", row.bead, iso)
				t.Logf("known divergence (%s): %s", row.bead, row.reason)
			default:
				require.True(t, agree(antlr, iso),
					"the pipelines disagree:\n  ANTLR: %v\n  ISO:   %v\n%s", antlr, iso, schemaDiff(antlr, iso))
			}
		})
	}
	for name := range knownDivergences {
		require.Contains(t, seen, name, "knownDivergences names %s, which is no input", name)
	}
	productions := make([]string, 0, len(pending))
	for p := range pending {
		productions = append(productions, p)
	}
	slices.Sort(productions)
	for _, p := range productions {
		t.Logf("pending on <%s>: %d inputs", p, pending[p])
	}
}

// refusedUnparsed is the class the package comment describes: ANTLR refused
// without parsing, and the ISO parser found a syntax error.
//
// A pre-scan runs before ANTLR parses anything, so against one any ISO syntax
// error qualifies. ErrUnsupportedStatement does not: ANTLR raises it at a
// statement's first token, after parsing and accepting every statement before
// it, so only an ISO syntax error at or after that token is one ANTLR never
// looked at. One before it is a real disagreement over syntax ANTLR did read,
// and must be triaged like any other (TestRefusedUnparsedStopsAtTheRefusal).
func refusedUnparsed(antlr, iso pipelineOutcome) bool {
	if iso.class != "syntax" {
		return false
	}
	switch antlr.class {
	case "ErrNestingTooDeep", "ErrPathTooLong", "ErrLikeGraphSource+ErrUnsupportedSource":
		return true
	case "ErrUnsupportedStatement":
		line, col, ok := antlrRefusalAt(antlr.err)
		var syn *isoparser.SyntaxError
		if !ok || !errors.As(iso.err, &syn) {
			return false
		}
		// The ISO column counts from 1, ANTLR's from 0.
		isoLine, isoCol := syn.Pos.Line, syn.Pos.Column-1
		return isoLine > line || (isoLine == line && isoCol >= col)
	}
	return false
}

// refusalAt reads the line:column of an ErrUnsupportedStatement message, the
// position of the token ANTLR refused at.
var refusalAt = regexp.MustCompile(`at (\d+):(\d+) (?:opens one|copies)`)

func antlrRefusalAt(err error) (line, col int, ok bool) {
	m := refusalAt.FindStringSubmatch(err.Error())
	if m == nil {
		return 0, 0, false
	}
	line, lineErr := strconv.Atoi(m[1])
	col, colErr := strconv.Atoi(m[2])
	return line, col, lineErr == nil && colErr == nil
}

// TestRefusedUnparsedStopsAtTheRefusal pins the scope of the class: a syntax
// error after ANTLR's refusal is in it, and one before it, inside a statement
// ANTLR parsed, is not, whatever follows (review of PR #3262, round 2).
func TestRefusedUnparsedStopsAtTheRefusal(t *testing.T) {
	run := func(src string) (pipelineOutcome, pipelineOutcome) {
		a, aErr := gql.ParseWith(false, strings.NewReader(src))
		i, iErr := gql.ParseWith(true, strings.NewReader(src))
		return classify(a, aErr), classify(i, iErr)
	}
	for _, src := range []string{
		// Invalid UTF-8 in a name ANTLR parsed, then a refused statement.
		"CREATE GRAPH TYPE g { (a :A {`p\xff` STRING}) } NEXT RETURN 1",
	} {
		antlr, iso := run(src)
		require.Equal(t, "ErrUnsupportedStatement", antlr.class, "%q", src)
		require.Equal(t, "syntax", iso.class, "%q", src)
		require.False(t, refusedUnparsed(antlr, iso), "%q: a syntax error before the refusal is not in the class", src)
	}
	antlr, iso := run(oneGraphType + "NEXT set)n=c:l")
	require.Equal(t, "ErrUnsupportedStatement", antlr.class)
	require.Equal(t, "syntax", iso.class)
	require.True(t, refusedUnparsed(antlr, iso), "a syntax error inside the refused statement is in the class")
}

func schemaDiff(a, b pipelineOutcome) string {
	if a.class != "accept" || b.class != "accept" {
		return ""
	}
	return fmt.Sprintf("  ANTLR schema: %+v\n  ISO schema:   %+v", a.schema, b.schema)
}

func unimplementedProduction(err error) string {
	var unimpl isoparser.ErrUnimplemented
	if errors.As(err, &unimpl) {
		return unimpl.Production
	}
	return "?"
}

// differentialInputs is every input the test runs: each schema file in the
// tree, parsed and loaded; each committed fuzz corpus entry; and each load
// seed.
func differentialInputs(t *testing.T) []differentialInput {
	t.Helper()
	var inputs []differentialInput
	for _, glob := range gqlSeedGlobs {
		paths, err := filepath.Glob(glob)
		require.NoError(t, err)
		for _, path := range paths {
			name := strings.TrimPrefix(filepath.ToSlash(path), "../../../test/data/schema/gql/")
			name = strings.TrimPrefix(name, "../../../")
			name = strings.TrimPrefix(name, "../../")
			dir, base := filepath.Dir(path), filepath.Base(path)
			inputs = append(inputs, differentialInput{
				name: name,
				// Loaded, as loadFixture loads a fixture: a file with no COPY OF
				// loads to what Parse returns, and one with a COPY OF needs its
				// directory as the catalogue.
				run: func(iso bool) pipelineOutcome {
					return classify(gql.NewLoaderWith(os.DirFS(dir), iso).Load(base))
				},
			})
		}
	}
	for _, target := range []string{"FuzzGQLParse", "FuzzGQLLoad"} {
		entries, err := filepath.Glob(filepath.Join("testdata", "fuzz", target, "*"))
		require.NoError(t, err)
		for _, entry := range entries {
			args := fuzzCorpusArgs(t, entry)
			inputs = append(inputs, catalogueInput("fuzz/"+target+"/"+filepath.Base(entry), args))
		}
	}
	// The two inputs of bd gqlc-ie2fj.2.11, which no file in the tree holds.
	inputs = append(inputs,
		catalogueInput("utf8/comment", []string{"CREATE GRAPH TYPE g { (a :A) } -- \xff\n"}),
		catalogueInput("utf8/delimited-name", []string{"CREATE GRAPH TYPE g { (a :A {`p\xff` STRING}) }"}),
	)
	for i, seed := range loadSeeds {
		inputs = append(inputs, catalogueInput(fmt.Sprintf("loadSeeds[%d]", i), seed[:]))
	}
	return inputs
}

// catalogueInput loads files[0] from a catalogue of a.gql, b.gql and c.gql,
// as FuzzGQLLoad does; a single file is the FuzzGQLParse shape.
func catalogueInput(name string, files []string) differentialInput {
	fsys := fstest.MapFS{}
	for i, f := range files {
		fsys[string(rune('a'+i))+".gql"] = file(f)
	}
	return differentialInput{
		name: name,
		run: func(iso bool) pipelineOutcome {
			if len(files) == 1 {
				return classify(gql.ParseWith(iso, strings.NewReader(files[0])))
			}
			return classify(gql.NewLoaderWith(fs.FS(fsys), iso).Load("a.gql"))
		},
	}
}

// fuzzCorpusArgs decodes a committed corpus entry, the "go test fuzz v1"
// format with one string(...) line per argument.
func fuzzCorpusArgs(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	require.Equal(t, "go test fuzz v1", lines[0], "%s is not a fuzz corpus entry", path)
	var args []string
	for _, line := range lines[1:] {
		quoted, ok := strings.CutPrefix(line, "string(")
		require.True(t, ok, "%s: an argument that is not a string: %s", path, line)
		s, err := strconv.Unquote(strings.TrimSuffix(quoted, ")"))
		require.NoError(t, err, "%s", path)
		args = append(args, s)
	}
	return args
}
