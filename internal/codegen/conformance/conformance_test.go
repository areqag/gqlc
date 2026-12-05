// Package conformance holds the golden-corpus suite for code
// generation. It sits above the backend packages and resolves every
// fixture's declared emission targets through the composed registry, so
// it must import no single backend.
package conformance_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"github.com/chibidi-io/gqlc/internal/cli/backends"
	"github.com/chibidi-io/gqlc/internal/codegen"
	"github.com/chibidi-io/gqlc/internal/procsig"
	"github.com/chibidi-io/gqlc/internal/query/cypher"
	"github.com/chibidi-io/gqlc/internal/queryfile"
	"github.com/chibidi-io/gqlc/internal/resolver"
	"github.com/chibidi-io/gqlc/internal/schema"
	"github.com/chibidi-io/gqlc/internal/schema/gql"
)

var update = flag.Bool("update", false, "regenerate codegen golden files")

const (
	// trackedFixtureDir is the committed golden corpus.
	trackedFixtureDir = "../../../test/data/codegen"
	// childRootEnv names the corpus this process reads, overriding the
	// committed one. Only updateCopy sets it, on the run it spawns, so
	// that run's writes land on a throwaway copy. Recursion is not a
	// concern: updateCopy narrows -run to a TestValid subtest path it
	// builds itself, which no top-level test can match.
	childRootEnv = "GQLC_CONFORMANCE_CHILD_ROOT"
)

// fixtureRoot is the corpus root this process reads.
func fixtureRoot() string {
	if root := os.Getenv(childRootEnv); root != "" {
		return root
	}
	return trackedFixtureDir
}

// manifest is the on-disk descriptor per fixture directory. Present in
// both valid and invalid fixtures; the invalid arm additionally carries
// ExpectedError (fully-qualified sentinel name) and, for the hand-
// constructed codegen.ErrInvalidCardinality case, SyntheticZeroCardinality —
// see loadInvalidInput.
//
// Targets names the registry wire keys the fixture is enrolled in, one
// golden subtree each. Required, with no default: a backend reaches a
// fixture only by being named here, so registering one does not enrol
// it across the corpus.
type manifest struct {
	Package                  string   `json:"package"`
	QueryFiles               []string `json:"queryFiles"`
	Targets                  []string `json:"targets"`
	ExpectedError            string   `json:"expectedError,omitempty"`
	SyntheticZeroCardinality bool     `json:"syntheticZeroCardinality,omitempty"`
}

// generate emits in through the backend registered under target. A key
// no backend is registered under fails the suite: a typo must not
// silently fall back to another backend and pass against the wrong
// golden tree.
func (s *ConformanceSuite) generate(target string, in codegen.Input) ([]codegen.File, error) {
	newGen, ok := s.backends.Lookup(target)
	s.Require().True(ok, "manifest enrols target %q, which no backend is registered under", target)
	return newGen("").Generate(in)
}

// codegenSentinels is the core package's canonical reachable set,
// resolved once so the name map, the sweep, and the identity test all
// read the same slice.
var codegenSentinels = codegen.AllSentinels()

// sentinelLanes is every pipeline package a fixture may name a sentinel
// from, paired with the prefix its manifest entries carry. The cypher
// lane covers fixtures the query parser refuses outright: those never
// reach a backend, so their refusal is the whole assertion.
var sentinelLanes = []struct {
	prefix string
	set    []error
}{
	{"codegen.", codegenSentinels},
	{"queryfile.", queryfile.AllSentinels()},
	{"cypher.", cypher.AllSentinels()},
}

// backendSentinels is what the registered backends publish, keyed by the
// spelling a manifest carries. This is how a backend-local refusal
// becomes nameable here at all: the names travel WITH the values through
// the registry, which is the one thing this package holds that reaches a
// backend without importing one.
//
// Panicking at test-binary init is deliberate. NewRegistry's error
// reports a malformed entry list, which its own doc calls a programming
// error; there is no run of this suite in which the right answer is to
// carry on with a registry that failed to compose.
var backendSentinels = func() map[string]error {
	reg, err := backends.Registry()
	if err != nil {
		panic(err)
	}
	return reg.Sentinels()
}()

// sentinelByName maps the manifest's fully-qualified sentinel string
// back to the actual error value at load time. A change to a lane's set
// without a fixture update fails the queryfile / codegen reachability
// sweeps, and a fixture that names a non-canonical sentinel fails
// invalidFixtures' map lookup.
//
// The backend names are merged in already qualified — they arrive with
// their own package prefix and never meet sentinelIdent, which knows
// only the three core lanes' symbols and would answer "unknown" for
// every one of them.
var sentinelByName = func() map[string]error {
	m := make(map[string]error)
	for _, lane := range sentinelLanes {
		for _, s := range lane.set {
			m[lane.prefix+sentinelIdent(s)] = s
		}
	}
	maps.Copy(m, backendSentinels)
	return m
}()

// TestSentinelNameMapIsTotal holds sentinelIdent in step with the lanes
// it is asked about. A sentinel it does not know answers "unknown", so
// the lane's entry is keyed "<pkg>.unknown" — a name no fixture would
// write, which makes the sentinel unnameable rather than misnamed. Two
// such sentinels in one lane collide on that key and the map silently
// holds whichever landed last.
//
// Only the codegen lane is forced by anything else: its reachability
// sweep demands a fixture per sentinel, and a fixture resolves through
// this map. The queryfile and cypher lanes carry entries no fixture
// names, so nothing but this test keeps them honest.
func TestSentinelNameMapIsTotal(t *testing.T) {
	total := 0
	for _, lane := range sentinelLanes {
		require.NotEmpty(t, lane.set, "lane %q contributes no sentinel, so this sweep holds nothing for it", lane.prefix)
		total += len(lane.set)
		for _, s := range lane.set {
			require.NotEqual(t, "unknown", sentinelIdent(s),
				"sentinelIdent does not know %s sentinel %q, so no fixture can name it", lane.prefix, s)
		}
	}

	// The backend lane has no sentinelIdent to hold in step — its names
	// arrive qualified — so what this sweep holds for it is that it
	// arrived at all. An empty read is what a dropped `Sentinels:` at
	// the composition root looks like from here, and every other
	// assertion in this file is quantified over a set that emptying
	// satisfies vacuously.
	require.NotEmpty(t, backendSentinels,
		"no registered backend publishes a sentinel, so no invalid fixture can name a backend refusal")
	total += len(backendSentinels)

	require.Len(t, sentinelByName, total,
		"two sentinels resolved to one name; the map holds whichever was built last")
}

// sentinelIdent recovers the exported symbol name of a sentinel. Kept
// internal to the test so the production types do not need to expose a
// reflection helper. Identity comparison is intentional: fixture-lookup
// callers register the raw package-level values, never wrapped errors.
//
//nolint:errorlint // identity match on package-level sentinels is intended
func sentinelIdent(err error) string {
	switch err {
	case codegen.ErrInvalidPackageName:
		return "ErrInvalidPackageName"
	case codegen.ErrDuplicateSourceFile:
		return "ErrDuplicateSourceFile"
	case codegen.ErrDuplicateQueryName:
		return "ErrDuplicateQueryName"
	case codegen.ErrInvalidCardinality:
		return "ErrInvalidCardinality"
	case codegen.ErrFormatFailure:
		return "ErrFormatFailure"
	case codegen.ErrOutOfC6Scope:
		return "ErrOutOfC6Scope"
	case codegen.ErrExecOnProjection:
		return "ErrExecOnProjection"
	case codegen.ErrCardinalityShapeMismatch:
		return "ErrCardinalityShapeMismatch"
	case codegen.ErrIterOnWrite:
		return "ErrIterOnWrite"
	case codegen.ErrUnrepresentableWidth:
		return "ErrUnrepresentableWidth"
	case codegen.ErrUnstorableProperty:
		return "ErrUnstorableProperty"
	case codegen.ErrUnrepresentableEdgeUnion:
		return "ErrUnrepresentableEdgeUnion"
	case codegen.ErrUnrepresentableTemporal:
		return "ErrUnrepresentableTemporal"
	case codegen.ErrParamNameCollision:
		return "ErrParamNameCollision"
	case codegen.ErrRowFieldCollision:
		return "ErrRowFieldCollision"
	case codegen.ErrAliasRequired:
		return "ErrAliasRequired"
	case codegen.ErrIdentifierCollision:
		return "ErrIdentifierCollision"
	case codegen.ErrInvalidEntityName:
		return "ErrInvalidEntityName"
	case codegen.ErrUnnamedMultiLabelType:
		return "ErrUnnamedMultiLabelType"
	case codegen.ErrPropertyFieldCollision:
		return "ErrPropertyFieldCollision"
	case codegen.ErrRecordFieldCollision:
		return "ErrRecordFieldCollision"
	case queryfile.ErrMissingAnnotation:
		return "ErrMissingAnnotation"
	case queryfile.ErrUnknownCardinality:
		return "ErrUnknownCardinality"
	case queryfile.ErrInvalidQueryName:
		return "ErrInvalidQueryName"
	case queryfile.ErrDuplicateQueryName:
		return "ErrDuplicateQueryName"
	case queryfile.ErrMalformedAnnotation:
		return "ErrMalformedAnnotation"
	case queryfile.ErrTextBeforeAnnotation:
		return "ErrTextBeforeAnnotation"
	case queryfile.ErrNoQueries:
		return "ErrNoQueries"
	case cypher.ErrUnsupportedParameter:
		return "ErrUnsupportedParameter"
	case cypher.ErrUnboundVariable:
		return "ErrUnboundVariable"
	case cypher.ErrVariableKindConflict:
		return "ErrVariableKindConflict"
	case cypher.ErrPatternInProjection:
		return "ErrPatternInProjection"
	case cypher.ErrNestedPropertyTarget:
		return "ErrNestedPropertyTarget"
	case cypher.ErrUnknownProcedure:
		return "ErrUnknownProcedure"
	case cypher.ErrProcedureArity:
		return "ErrProcedureArity"
	case cypher.ErrUnsatisfiableRelationshipType:
		return "ErrUnsatisfiableRelationshipType"
	case cypher.ErrEmptyIdentifier:
		return "ErrEmptyIdentifier"
	case cypher.ErrAggregateArity:
		return "ErrAggregateArity"
	case cypher.ErrIntegerOverflow:
		return "ErrIntegerOverflow"
	case cypher.ErrNestedAggregate:
		return "ErrNestedAggregate"
	case cypher.ErrFunctionArity:
		return "ErrFunctionArity"
	case cypher.ErrNestingTooDeep:
		return "ErrNestingTooDeep"
	default:
		return "unknown"
	}
}

// ConformanceSuite is the testify suite for the golden-corpus tests.
type ConformanceSuite struct {
	suite.Suite

	backends codegen.Registry
}

func TestConformanceSuite(t *testing.T) {
	suite.Run(t, new(ConformanceSuite))
}

func (s *ConformanceSuite) SetupSuite() {
	reg, err := backends.Registry()
	s.Require().NoError(err)
	s.backends = reg
}

// loadManifest reads a manifest.json from the given fixture directory and
// holds its targets to the registry.
//
// The registration check lives here, not at generate(), because generate() is
// on the emitting path and not every fixture reaches it: a fixture the front
// end refuses returns from TestInvalid before any target is looked up, so a
// misspelled target on such a fixture would never be read by anything. That
// is a typo hole, not a missing refusal — the target is exercised the instant
// the front end stops refusing — and it is one every future lane that loads a
// manifest without emitting would re-open. Validating at load time closes it
// for every fixture in every lane at once.
func (s *ConformanceSuite) loadManifest(dir string) manifest {
	src, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	s.Require().NoError(err)
	var m manifest
	s.Require().NoError(json.Unmarshal(src, &m))
	s.Require().NotEmpty(m.Targets,
		"fixture %q declares no targets; every fixture must name the emission targets it is enrolled in "+
			"(one of %v), because there is no default enrolment", dir, s.backends.Keys())
	for _, target := range m.Targets {
		_, ok := s.backends.Lookup(target)
		s.Require().True(ok,
			"fixture %q enrols target %q, which no backend is registered under (registered: %v)",
			dir, target, s.backends.Keys())
	}
	return m
}

// loadSchema parses schema.gql in the given fixture directory.
func (s *ConformanceSuite) loadSchema(dir string) schema.Schema {
	src, err := os.ReadFile(filepath.Join(dir, "schema.gql"))
	s.Require().NoError(err)
	sch, err := gql.New().Parse(bytes.NewReader(src))
	s.Require().NoError(err)
	return sch
}

// buildNamedQueries walks the manifest's queryFiles through the front end
// — queryfile split, cypher parse, resolve — and turns each into a
// NamedQuery. C1 threads the cypher parser and the resolver into the
// pipeline so every read query carries a real Validated shape — Phase A
// and Phase B key on it (spec §2.1).
//
// A front-end refusal is returned, not asserted: an invalid fixture may
// name a front-end sentinel, in which case being refused here is the
// whole point of the fixture. Missing or unreadable files stay fatal —
// those are harness faults, not fixture verdicts.
func (s *ConformanceSuite) buildNamedQueries(dir string, m manifest, sch schema.Schema) ([]codegen.NamedQuery, error) {
	emptyReg, err := procsig.NewRegistry(nil)
	s.Require().NoError(err)
	res := resolver.New(sch, resolver.WithRegistry(emptyReg))
	var out []codegen.NamedQuery
	for _, qf := range m.QueryFiles {
		src, err := os.ReadFile(filepath.Join(dir, qf))
		s.Require().NoError(err)
		parsed, err := queryfile.New().Parse(bytes.NewReader(src))
		if err != nil {
			return nil, err
		}
		for _, aq := range parsed {
			q, err := cypher.New(cypher.WithRegistry(emptyReg)).Parse(bytes.NewReader([]byte(aq.Text)))
			if err != nil {
				return nil, err
			}
			vq, err := res.Resolve(q)
			if err != nil {
				return nil, err
			}
			out = append(out, codegen.NamedQuery{
				Name:        aq.Name,
				Cardinality: aq.Cardinality,
				SourceFile:  qf,
				SourceText:  aq.Text,
				Validated:   vq,
			})
		}
	}
	return out, nil
}

// loadNamedQueries is the accept-path entry to the front end: a fixture
// in valid/ must reach codegen, so a refusal fails the suite here.
func (s *ConformanceSuite) loadNamedQueries(dir string, m manifest, sch schema.Schema) []codegen.NamedQuery {
	out, err := s.buildNamedQueries(dir, m, sch)
	s.Require().NoError(err, "fixture %s must reach codegen", dir)
	return out
}

// validFixtures walks valid/*/.
func (s *ConformanceSuite) validFixtures() []string {
	dirs, err := filepath.Glob(filepath.Join(fixtureRoot(), "valid", "*"))
	s.Require().NoError(err)
	s.Require().NotEmpty(dirs)
	return dirs
}

// invalidFixtures walks invalid/*/.
func (s *ConformanceSuite) invalidFixtures() []string {
	dirs, err := filepath.Glob(filepath.Join(fixtureRoot(), "invalid", "*"))
	s.Require().NoError(err)
	s.Require().NotEmpty(dirs)
	return dirs
}

// TestValid walks valid/*/ x its enrolled targets and either writes the
// target's golden directory (-update) or asserts byte-equality against
// every file it contains. The comparison is bytes.Equal, not JSONEq: the
// output is Go source, and every whitespace character matters (gofmt
// normalises, but the tree it produces is stable).
func (s *ConformanceSuite) TestValid() {
	for _, dir := range s.validFixtures() {
		name := filepath.Base(dir)
		s.Run(name, func() {
			m := s.loadManifest(dir)
			sch := s.loadSchema(dir)
			queries := s.loadNamedQueries(dir, m, sch)

			goldenRoot := filepath.Join(dir, "golden")
			in := codegen.Input{Schema: sch, Queries: queries}

			// -update rewrites the fixture's whole golden root from one
			// emission per declared target, and does so here rather than in
			// the per-target subtests below: those are what `go test -run`
			// filters, and a rewrite that narrowed with the filter while the
			// wipe did not would delete an unselected target's goldens.
			//
			// The wipe precedes the generation it feeds, so a target that
			// fails to generate leaves a hole rather than its previous
			// emission (TestUpdateCannotPreserveGoldensOnFailure).
			if *update {
				s.Require().NoError(os.RemoveAll(goldenRoot))
				for _, target := range m.Targets {
					got, err := s.generate(target, in)
					s.Require().NoError(err)
					s.assertPackage(got, m.Package)
					s.Require().NoError(writeGoldenTarget(goldenRoot, target, got))
				}
				return
			}

			s.assertGoldenTargets(goldenRoot, m.Targets)
			for _, target := range m.Targets {
				s.Run(target, func() {
					got, err := s.generate(target, in)
					s.Require().NoError(err)
					s.assertPackage(got, m.Package)
					s.assertGoldenTree(filepath.Join(goldenRoot, target), got)
				})
			}
		})
	}
}

// TestInvalid walks invalid/*/, resolves the manifest's ExpectedError to
// a sentinel, and asserts the pipeline refuses the fixture with it.
//
// A fixture is refused at one of two stages. The front end (queryfile,
// cypher, resolver) rejects before any backend runs, and that verdict is
// one per fixture — the query never reaches a target, so there is nothing
// per-target to assert. Otherwise the input reaches codegen and each
// enrolled target must refuse it, returning nil files.
//
// The stage is not declared in the manifest; it follows from where the
// refusal actually happens, so a fixture that starts being refused
// earlier (or later) than its sentinel expects fails on the sentinel
// match rather than silently changing which assertion ran.
func (s *ConformanceSuite) TestInvalid() {
	for _, dir := range s.invalidFixtures() {
		name := filepath.Base(dir)
		s.Run(name, func() {
			m := s.loadManifest(dir)
			s.Require().NotEmpty(m.ExpectedError, "invalid fixture %q must declare expectedError", name)

			wantErr, ok := sentinelByName[m.ExpectedError]
			s.Require().True(ok, "unknown sentinel name %q in fixture %q", m.ExpectedError, name)

			in, frontEndErr := s.loadInvalidInput(dir, m)
			if frontEndErr != nil {
				s.Require().ErrorIs(frontEndErr, wantErr)
				return
			}
			for _, target := range m.Targets {
				s.Run(target, func() {
					got, err := s.generate(target, in)
					s.Require().Error(err)
					s.Require().Nil(got, "files must be nil on error")
					s.Require().ErrorIs(err, wantErr)
				})
			}
		})
	}
}

// loadInvalidInput assembles the codegen.Input for an invalid fixture, or
// returns the front end's refusal. Two paths: normal (schema + queryFiles
// pipeline) and synthetic (a hand-constructed codegen.NamedQuery with a
// zero-valued Cardinality, the only way to reach
// codegen.ErrInvalidCardinality — the queryfile front end never emits one).
func (s *ConformanceSuite) loadInvalidInput(dir string, m manifest) (codegen.Input, error) {
	sch := s.loadSchema(dir)
	if m.SyntheticZeroCardinality {
		return codegen.Input{
			Schema: sch,
			Queries: []codegen.NamedQuery{{
				Name:       "ZeroCardinality",
				SourceFile: "synthetic.cypher",
				SourceText: "MATCH (n) RETURN n",
			}},
		}, nil
	}
	queries, err := s.buildNamedQueries(dir, m, sch)
	if err != nil {
		return codegen.Input{}, err
	}
	return codegen.Input{Schema: sch, Queries: queries}, nil
}

// TestDoubleRun asserts Generate is byte-deterministic: same codegen.Input in,
// byte-identical []codegen.File out, twice. Independent of the golden
// comparison — a golden diff catches within-run nondeterminism (map
// iteration) only flakily; this test catches it in a single run.
func (s *ConformanceSuite) TestDoubleRun() {
	for _, dir := range s.validFixtures() {
		name := filepath.Base(dir)
		s.Run(name, func() {
			m := s.loadManifest(dir)
			sch := s.loadSchema(dir)
			in := codegen.Input{Schema: sch, Queries: s.loadNamedQueries(dir, m, sch)}
			for _, target := range m.Targets {
				s.Run(target, func() {
					first, err := s.generate(target, in)
					s.Require().NoError(err)
					second, err := s.generate(target, in)
					s.Require().NoError(err)
					s.Require().Len(second, len(first))
					for i := range first {
						s.Require().Equal(first[i].Path, second[i].Path, "file %d path drift", i)
						s.Require().True(bytes.Equal(first[i].Contents, second[i].Contents),
							"file %s contents drift: %d vs %d bytes",
							first[i].Path, len(first[i].Contents), len(second[i].Contents))
					}
				})
			}
		})
	}
}

// assembledOnlySentinels are the codegen sentinels no invalid fixture
// can reach, because no query TEXT reaches the branch that returns them
// on any enrolled target. They are reached instead by
// TestAssembledInput, from a hand-built codegen.Input — taxonomy §5.1 —
// and TestReachableBranchesAreReached measures the branch itself in the
// same corpus profile, so listing one here moves the obligation rather
// than dropping it.
//
// ErrUnrepresentableTemporal is the member and bd gqlc-dy40s is why. It
// had exactly one fixture, unrepresentable_temporal_duration_column,
// which projected duration.between(...) at apache-age-pgx-v5: the only
// temporal spelling AGE's dialect gate did not hold, so the only text
// that reached Prepare's carrier check with a temporal column. Closing
// the namespace gap refuses that text too, ahead of the carrier, and
// there is now no query an author can write that this backend parses
// and Prepare then refuses for a temporal kind. The fixture was deleted
// with the gap in one PR, and this list is what says so out loud rather
// than letting the sweep quietly stop asking.
//
// ErrFormatFailure is the second member, and it arrives from the
// opposite direction: not a fixture deleted, but a sentinel promoted out
// of taxonomy §4 by bd gqlc-9xiz. Its branch is the FORMATTER rather
// than a check — every other sentinel in the set is returned by
// something that inspected the input, while this one is returned after
// the input was accepted and emitted. That is what makes a fixture
// impossible rather than merely absent: an on-disk fixture reaching it
// would have to be a well-formed schema whose correct emission does not
// parse, which is a bug in this generator, so the fixture would freeze a
// live defect into the corpus and fall due for deletion the day it was
// repaired. Twice it has been exactly that (gqlc-2m2v, gqlc-9xiz) and
// twice the template was fixed. The assembled case
// (format-failure-query-name) reaches the same line with no template
// broken, by setting NamedQuery.Name to a string that is not a Go
// identifier.
//
// The entry is a claim about the whole enrolled corpus, not a waiver,
// which is why the reverse rule below reds the sweep the moment a
// fixture DOES name one of these. A backend that carries no temporal
// kind, or a gate that stops shadowing one, makes a fixture possible
// again — and the fixture is the better witness whenever it exists.
var assembledOnlySentinels = []error{
	codegen.ErrUnrepresentableTemporal,
	codegen.ErrFormatFailure,
}

// TestSentinelReachability is the bidirectional sweep: every
// codegenSentinels member has at least one invalid fixture; every
// mapped codegen sentinel is in codegenSentinels. Queryfile sentinels
// have their own sweep in internal/queryfile — this one is codegen-
// only, matching the two-disjoint-sets discipline (spec §9.3).
//
// Both directions are quantified over a set, so neither has an entry to
// report when the corpus and codegenSentinels are empty together: the
// glob below reads a directory that a rename or a redirected
// childRootEnv can silently make empty. The requireSwept on covered is
// what refuses that reading; without it, emptying codegenSentinels and
// pointing childRootEnv at an empty corpus passes.
//
// assembledOnlySentinels is the one exemption from the first direction,
// and it is fail-closed in both directions of its own: a listed
// sentinel outside codegenSentinels is prose about nothing, and a
// listed sentinel a fixture DOES cover is a stale exemption hiding a
// witness that exists.
func TestSentinelReachability(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(fixtureRoot(), "invalid", "*"))
	require.NoError(t, err)

	covered := make(map[error]bool)
	for _, dir := range dirs {
		src, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
		require.NoError(t, err)
		var m manifest
		require.NoError(t, json.Unmarshal(src, &m))
		if m.ExpectedError == "" {
			continue
		}
		sentinel, ok := sentinelByName[m.ExpectedError]
		require.True(t, ok, "unknown sentinel name %q in fixture %q", m.ExpectedError, dir)
		// Sweep only codegen-side sentinels here.
		if !isCodegenSentinel(sentinel) {
			continue
		}
		covered[sentinel] = true
	}
	requireSwept(t, len(covered), "the invalid corpus",
		"no invalid fixture named a codegen sentinel, so nothing below is reconciled against a fixture this "+
			"run read. What happens without this refusal depends on codegenSentinels: populated, the loop "+
			"below reds on its first member and reads as one fixture missing from a corpus that was read; "+
			"emptied alongside the corpus, both loops range over nothing and reconcile clean")

	canonical := make(map[error]bool, len(codegenSentinels))
	for _, sentinel := range codegenSentinels {
		canonical[sentinel] = true
	}

	assembledOnly := make(map[error]bool, len(assembledOnlySentinels))
	for _, sentinel := range assembledOnlySentinels {
		require.True(t, canonical[sentinel],
			"sentinel %q is listed assembled-only but is not in codegenSentinels, so it is exempted "+
				"from a sweep that never asked about it — the list would be prose against nothing",
			sentinel)
		require.False(t, covered[sentinel],
			"sentinel %q is listed assembled-only, but an invalid fixture names it. A fixture is the "+
				"better witness whenever one exists — drop the entry from assembledOnlySentinels "+
				"rather than keeping an exemption that hides it",
			sentinel)
		assembledOnly[sentinel] = true
	}

	for _, sentinel := range codegenSentinels {
		if assembledOnly[sentinel] {
			continue
		}
		require.True(t, covered[sentinel], "sentinel %q has no negative fixture", sentinel)
	}
	for sentinel := range covered {
		require.True(t, canonical[sentinel], "fixture maps to non-canonical sentinel %q", sentinel)
	}
}

// TestBackendSentinelReachability is the sibling sweep for the backend
// lane: every name a backend publishes must be named as expectedError by
// at least one invalid fixture.
//
// The rule it enforces is that publication is opt-in and a witness is
// not. A backend may publish nothing — nothing enrolled does today, but
// the registry admits it — and a name it does publish is a claim that
// the corpus records that refusal, and an unwitnessed one is dead
// machinery that reads from the outside exactly like coverage. One witnessing fixture anywhere suffices: this
// asks whether the name is reachable, not whether every target reaches
// it, and TestInvalid's per-target ErrorIs is what holds the fixture to
// the behaviour.
//
// Not the mirror of TestSentinelReachability's second direction, and
// deliberately: a fixture naming a published name that no backend
// publishes cannot exist, because the name would not resolve through
// sentinelByName and TestInvalid reds on the lookup first.
func TestBackendSentinelReachability(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(fixtureRoot(), "invalid", "*"))
	require.NoError(t, err)

	covered := make(map[string]bool)
	for _, dir := range dirs {
		src, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
		require.NoError(t, err)
		var m manifest
		require.NoError(t, json.Unmarshal(src, &m))
		if _, published := backendSentinels[m.ExpectedError]; !published {
			continue
		}
		covered[m.ExpectedError] = true
	}
	requireSwept(t, len(covered), "the invalid corpus",
		"no invalid fixture named a published backend sentinel, so nothing below is reconciled against a "+
			"fixture this run read. The glob above reads a directory a rename or a redirected childRootEnv can "+
			"silently empty, and with backendSentinels populated the loop below would then report every "+
			"published name as unwitnessed — a true failure for the wrong reason, naming the corpus nowhere")

	for name := range backendSentinels {
		require.Truef(t, covered[name],
			"backend sentinel %q is published and no invalid fixture names it, so the corpus does not record "+
				"that refusal; add a fixture or stop publishing the name", name)
	}
}

// isCodegenSentinel reports whether err is one of the codegen package's
// user-input-reachable sentinels (i.e. in codegenSentinels). Identity
// match is intentional — see sentinelIdent.
//
//nolint:errorlint // identity match on package-level sentinels is intended
func isCodegenSentinel(err error) bool {
	for _, s := range codegenSentinels {
		if s == err {
			return true
		}
	}
	return false
}

// assertPackage checks every emitted file's package clause matches the
// manifest's declared package. Cheap; catches a template regression
// that swaps package names between files.
func (s *ConformanceSuite) assertPackage(files []codegen.File, want string) {
	for _, f := range files {
		lines := bytes.SplitN(f.Contents, []byte{'\n'}, 4)
		s.Require().GreaterOrEqual(len(lines), 3, "file %s too short for header + package", f.Path)
		// Line 2 is the mandatory blank; line 3 is the package clause.
		s.Require().Equal([]byte("package "+want), lines[2],
			"file %s has wrong package clause: %q", f.Path, lines[2])
	}
}

// assertGoldenTargets holds the fixture's golden subtrees and its
// enrolled targets in exact correspondence. A target with no subtree is
// the forcing function that keeps a newly enrolled backend inside the
// golden gate; a subtree with no target is a stale tree that nothing
// would otherwise compare.
func (s *ConformanceSuite) assertGoldenTargets(root string, targets []string) {
	entries, err := os.ReadDir(root)
	s.Require().NoError(err, "fixture has no golden directory at %s", root)
	onDisk := make([]string, 0, len(entries))
	for _, e := range entries {
		s.Require().True(e.IsDir(),
			"golden root %s holds file %q; goldens live one directory per target", root, e.Name())
		onDisk = append(onDisk, e.Name())
	}
	want := slices.Sorted(slices.Values(targets))
	slices.Sort(onDisk)
	s.Require().Equal(want, onDisk,
		"golden subtrees under %s do not match the manifest's targets: "+
			"enrol a target only alongside its goldens (go test -update), and delete the subtree of a target you drop",
		root)
}

// assertGoldenTree walks one target's golden directory and asserts every
// file there is present in got with byte-identical contents, and every
// file in got is present on disk. On mismatch, the assertion reports the
// file path and a diff-shaped message.
func (s *ConformanceSuite) assertGoldenTree(dir string, got []codegen.File) {
	gotByPath := make(map[string][]byte, len(got))
	for _, f := range got {
		gotByPath[f.Path] = f.Contents
	}

	entries, err := os.ReadDir(dir)
	s.Require().NoError(err, "missing golden dir %s; run go test -update", dir)

	diskByPath := make(map[string][]byte, len(entries))
	for _, e := range entries {
		s.Require().False(e.IsDir(),
			"golden dir %s holds subdirectory %q; a target's goldens are a flat set of emitted files",
			dir, e.Name())
		contents, err := os.ReadFile(filepath.Join(dir, e.Name()))
		s.Require().NoError(err)
		diskByPath[e.Name()] = contents
	}

	for path, want := range diskByPath {
		gotBytes, ok := gotByPath[path]
		s.Require().True(ok, "golden %q has no emitted counterpart", path)
		s.Require().True(bytes.Equal(want, gotBytes),
			"golden %q mismatch\n--- want (%d bytes) ---\n%s\n--- got (%d bytes) ---\n%s",
			path, len(want), want, len(gotBytes), gotBytes)
	}
	for path := range gotByPath {
		_, ok := diskByPath[path]
		s.Require().True(ok, "emitted file %q missing from golden dir; run go test -update", path)
	}
}

// writeGoldenTarget writes one target's emitted files under root.
//
// It adds to root rather than replacing it, because the caller wipes root
// once before generating any target: that single wipe is what makes a
// dropped target's subtree, and a deleted query's stale .cypher.go,
// disappear, and doing it up front is what stops a failed regeneration
// from leaving the previous emission behind.
func writeGoldenTarget(root, target string, files []codegen.File) error {
	dir := filepath.Join(root, target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.Path), f.Contents, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// connectionSurface names the emitted files that hold a handle and what
// it talks to: a pgx pool and a bound graph on one backend, a driver and
// a managed transaction on the other. Those differ by construction.
// Every other emitted file is compared across targets, so a file some
// future backend adds is held invariant until it is named here on
// purpose.
//
// This is an EXCLUSION, and it is not the only list of emitted basenames
// in the tree: codegen's fixedDeclarationFiles is an inclusion and its
// inputDerivedFiles an exclusion, over the same corpus for a different
// question. None is authoritative over the others — each is held to the
// goldens by its own test, this one by
// TestConnectionSurfaceIsExcludedOnEvidence.
var connectionSurface = map[string]bool{"db.go": true, "graph.go": true}

// TestBackendInvariantSurface pins the property the multi-backend design
// rests on: the Go a caller writes against does not vary by backend. A
// fixture enrolled in more than one target must declare the same types
// under each — fields with their names, types and tags in declaration
// order, interfaces with their method sets, and the marker methods that
// make an edge-union sum type closed — so that porting a program from
// one backend to another is a change of import and constructor and
// nothing else.
//
// Declarations only, never bodies: decoding agtype and reading a
// dbtype.Node is the one thing that must differ, and comparing whole
// files would only assert they are the same backend.
//
// This is the invariant the corpus exists to protect and the one nothing
// else checks. TestValid compares each target against its own golden, so
// a divergence introduced on one backend is regenerated into its golden
// and passes; only a comparison across targets sees it.
//
// It holds nothing about a multi-candidate edge column, and cannot. The
// edge_union_* fixtures enrolled in two targets are enrolled in
// neo4j-go-v5 and neo4j-go-v6, which are one emitter under two version
// options (internal/cli/backends), so the comparison is a golden against
// itself; Apache AGE refuses the column ahead of emission and has no
// golden to enrol. Even enrolled it would add nothing here: the sealed
// interface and its marker methods are declarations and would match,
// while the label dispatch that decides which candidate fills the column
// is a body, which this test does not read by design. A dispatch that
// picked the wrong candidate is a live-run question, and that is where it
// is asked (test/data/codegen, edgeUnionDispatch).
//
// # Scope, and what covers the residual
//
// The subject is what a caller writes against, so the comparison is over
// caller-visible declarations and deliberately no wider: type declarations
// and methods, which a caller can name, and not the unexported
// receiver-less functions the emitted decoders are. That exclusion is a
// decision and not an oversight. Widening it would point the gate at the
// encode/decode path, which is the one part of the emission that is
// supposed to differ per backend, so it would redden on legitimate
// divergence — and a gate that cries wolf gets weakened until it says
// nothing.
//
// The cost is real and is covered elsewhere. A backend can declare a
// struct whose surface matches under every target while the decoder that
// fills it can never fire — an emitted decodeFoo guarding on a label no
// value that backend can stamp leaves this comparison green, because
// decodeFoo is not a declaration it reads. That residual belongs to
// TestEmittedDecodersGuardOnlyOnStampableLabels (decoder_reachability_test.go),
// which sweeps the emitted decoder bodies for label guards no value on the
// decoded entity's own axis can carry. This gate owns the caller-visible
// surface; that one owns the decoders underneath it.
func TestBackendInvariantSurface(t *testing.T) {
	goldens, err := filepath.Glob(filepath.Join(fixtureRoot(), "valid", "*", "golden"))
	require.NoError(t, err)
	require.NotEmpty(t, goldens, "valid goldens must exist")

	compared := 0
	for _, golden := range goldens {
		targets, err := os.ReadDir(golden)
		require.NoError(t, err)
		if len(targets) < 2 {
			continue
		}
		compared++
		fixture := filepath.Base(filepath.Dir(golden))
		t.Run(fixture, func(t *testing.T) {
			ref := targets[0].Name()
			// A surface read as empty would agree with every other
			// empty one, so an extractor that stopped seeing
			// declarations would pass the corpus silently.
			want := declaredSurface(t, filepath.Join(golden, ref))
			require.NotEmpty(t, want, "%s/%s declares nothing outside the connection surface", fixture, ref)
			for _, target := range targets[1:] {
				got := declaredSurface(t, filepath.Join(golden, target.Name()))
				require.Equal(t, want, got,
					"%s declares a different Go surface under %s than under %s",
					fixture, target.Name(), ref)
			}
		})
	}
	require.NotZero(t, compared, "no fixture is enrolled in two targets, so this test holds nothing")
}

// TestConnectionSurfaceIsExcludedOnEvidence holds connectionSurface to
// the corpus, which nothing did before (gqlc-6ynu).
//
// Every name in that map is subtracted from the backend-invariance
// comparison above, so the map is the one place where that property can
// be narrowed silently. Measured: adding models.go to it leaves the whole
// conformance package green while every entity struct stops being
// compared across backends. A stale entry is the milder half of the same
// hole — the file it names is no longer emitted, and the exclusion sits
// there ready to fire against whatever later takes the name.
//
// The justification for excluding a file is that it "differs by
// construction", so that is what gets asserted. Two grounds count, and
// the corpus supplies one each:
//
//  1. ASYMMETRIC EMISSION — some target emits it and another does not.
//     Comparing it would then fail on presence alone. graph.go is this:
//     Apache AGE emits it, neo4j does not.
//  2. DIFFERING SURFACE — every target emits it, but the declarations
//     disagree. db.go is this: a pgx pool on one backend, a driver and a
//     managed transaction on the other.
//
// A file that satisfies neither is emitted everywhere and declares the
// same surface everywhere, so excluding it hides nothing and only
// shrinks the invariant. That is the models.go case.
//
// Difference is read with the same extractor the comparison uses, not
// over bytes. Bytes differ between targets for reasons the invariant
// deliberately ignores — imports, bodies, query text — so a byte
// comparison would call almost any file "differing" and accept exactly
// the entries this exists to refuse.
func TestConnectionSurfaceIsExcludedOnEvidence(t *testing.T) {
	goldens, err := filepath.Glob(filepath.Join(fixtureRoot(), "valid", "*", "golden"))
	require.NoError(t, err)
	require.NotEmpty(t, goldens, "valid goldens must exist")

	emitted := map[string]bool{}
	// basename -> the fixture witnessing each ground, for the fail message.
	asymmetric, differs := map[string]string{}, map[string]string{}
	for _, golden := range goldens {
		targets, err := os.ReadDir(golden)
		require.NoError(t, err)
		if len(targets) < 2 {
			continue
		}
		fixture := filepath.Base(filepath.Dir(golden))
		for _, base := range slices.Sorted(maps.Keys(connectionSurface)) {
			var surfaces []map[string]string
			for _, target := range targets {
				path := filepath.Join(golden, target.Name(), base)
				if _, err := os.Stat(path); err != nil {
					continue
				}
				emitted[base] = true
				out := map[string]string{}
				fileSurface(t, out, token.NewFileSet(), path)
				surfaces = append(surfaces, out)
			}
			if len(surfaces) == 0 {
				continue
			}
			if len(surfaces) < len(targets) {
				asymmetric[base] = fixture
			}
			for _, s := range surfaces[1:] {
				if !maps.Equal(s, surfaces[0]) {
					differs[base] = fixture
				}
			}
		}
	}

	for _, base := range slices.Sorted(maps.Keys(connectionSurface)) {
		require.Truef(t, emitted[base],
			"connectionSurface excludes %s, which no golden under a two-target fixture emits; the emitter renamed it and this map kept the old name, so the exclusion now protects nothing and will fire against whatever next takes that name",
			base)
		require.Truef(t, asymmetric[base] != "" || differs[base] != "",
			"connectionSurface excludes %s on no evidence: every two-target fixture emits it under EVERY target and declares the SAME surface under each. The exclusion therefore hides no difference and only narrows TestBackendInvariantSurface, which is how that property gets weakened silently. Either %s genuinely varies by backend and some fixture must show it, or it belongs in the comparison",
			base, base)
	}
}

// declaredSurface is one golden target's declared Go surface: every type
// declaration and every method signature outside the connection surface,
// keyed by what declares it and valued as rendered source. The doc
// comment is part of the value so that a directive such as
// //sumtype:decl, which is what makes an exhaustiveness check bind,
// counts as surface rather than as prose.
func declaredSurface(t *testing.T, dir string) map[string]string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	require.NoError(t, err)
	require.NotEmpty(t, paths, "%s holds no Go", dir)

	out := make(map[string]string)
	fset := token.NewFileSet()
	for _, path := range paths {
		if connectionSurface[filepath.Base(path)] {
			continue
		}
		exported := fileSurface(t, out, fset, path)
		require.Emptyf(t, exported,
			"%s: package-level func(s) %v are exported, so they are caller-facing surface this comparison skips",
			path, exported)
	}
	return out
}

// fileSurface adds one file's declared surface to out and returns the
// exported package-level funcs it declared. Split out of declaredSurface
// so one excluded file can be surfaced on its own, which declaredSurface
// cannot do by construction.
//
// The exportedness check is the caller's rather than this function's: it
// is a property of a file being COMPARED, and the connection-surface
// files this exists to read legitimately declare an exported New.
func fileSurface(t *testing.T, out map[string]string, fset *token.FileSet, path string) []string {
	t.Helper()

	var exported []string
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments|parser.SkipObjectResolution)
	require.NoError(t, err, "parsing %s", path)
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			// A const or a var declares no surface a caller
			// writes against: the query texts are unexported
			// and the interface assertions are compile-time.
			if d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				require.True(t, ok, "%s: type declaration holds a %T", path, spec)
				doc := ts.Doc
				if doc == nil && len(d.Specs) == 1 {
					doc = d.Doc
				}
				addDeclaration(t, out, path, "type "+ts.Name.Name, docLines(doc)+render(t, fset, ts))
			}
		case *ast.FuncDecl:
			// A receiver-less function is a decode helper. Passing
			// over it is sound only while it stays unexported: an
			// exported one is surface a caller writes against, and
			// one skipped here could diverge between backends with
			// nothing to see it.
			//
			// What is skipped here is not unwatched. The decoders
			// this passes over are swept for unsatisfiable label
			// guards by TestEmittedDecodersGuardOnlyOnStampableLabels;
			// their per-backend divergence is what that gate assumes
			// and this one must not assert.
			if d.Recv == nil {
				if ast.IsExported(d.Name.Name) {
					exported = append(exported, d.Name.Name)
				}
				continue
			}
			doc := d.Doc
			d.Doc, d.Body = nil, nil
			addDeclaration(t, out, path, "method "+receiverName(t, path, d)+"."+d.Name.Name, docLines(doc)+render(t, fset, d))
		}
	}
	return exported
}

// addDeclaration records one declaration, failing a name declared twice:
// two entries under one key would compare as whichever landed last.
func addDeclaration(t *testing.T, out map[string]string, path, key, body string) {
	t.Helper()
	_, dup := out[key]
	require.False(t, dup, "%s: %s is declared twice in one target", path, key)
	out[key] = body
}

// render prints a node as source, so that comparison is over what the
// declaration says and not over the byte offsets it says it at.
func render(t *testing.T, fset *token.FileSet, node ast.Node) string {
	t.Helper()
	var b strings.Builder
	require.NoError(t, printer.Fprint(&b, fset, node))
	return b.String()
}

// docLines is a doc comment as written. Built by hand rather than with
// CommentGroup.Text, which drops directive lines — exactly the lines
// that carry meaning to a linter.
func docLines(c *ast.CommentGroup) string {
	if c == nil {
		return ""
	}
	var b strings.Builder
	for _, line := range c.List {
		b.WriteString(line.Text)
		b.WriteByte('\n')
	}
	return b.String()
}

// receiverName is the base type a method hangs off, pointer receiver or
// not: the two forms name the same method set to a caller.
func receiverName(t *testing.T, path string, d *ast.FuncDecl) string {
	t.Helper()
	expr := d.Recv.List[0].Type
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	ident, ok := expr.(*ast.Ident)
	require.True(t, ok, "%s: %s hangs off a %T", path, d.Name.Name, expr)
	return ident.Name
}

// driverModulePrefixes names the modules whose types are the backend's
// business and not the caller's. Prefixes rather than exact paths: one
// module publishes several importable packages (neo4j, dbtype, pgxpool),
// and a new one appearing is exactly the case this must catch.
var driverModulePrefixes = []string{
	"github.com/neo4j/neo4j-go-driver",
	"github.com/jackc/pgx",
}

// TestGoldenExportedSurfaceIsDriverFree pins the property ADR 0033 buys:
// a caller writes against gqlc's vocabulary, so swapping the target
// recompiles their program untouched. Before this gate nothing failed
// when a driver type reached the emitted public surface, and the neo4j
// goldens were the counterexample — `Dob dbtype.Date` on an exported
// struct in property_date/models.go.
//
// Exported positions only, and bodies never. The conversions live in
// unexported helpers and must name the driver; that is where the
// dependency belongs. What may not name it is anything a caller can
// write down: an exported type's exported fields, an exported function
// or method signature, an exported var or const's declared type.
//
// db.go and graph.go are excluded through connectionSurface, the same
// two files TestBackendInvariantSurface excludes and for the same
// reason: they hold the handle and what it talks to, so the driver is
// their subject, not a leak.
func TestGoldenExportedSurfaceIsDriverFree(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join(fixtureRoot(), "valid", "*", "golden", "*", "*.go"))
	require.NoError(t, err)
	require.NotEmpty(t, paths, "no golden was swept, so this test holds nothing")

	var offenders []string
	scanned := 0
	witnessed := map[string]int{}
	fset := token.NewFileSet()
	for _, path := range paths {
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		require.NoError(t, err, "parsing %s", path)
		qualifiers := driverQualifiers(t, path, file)
		target := filepath.Base(filepath.Dir(path))
		where := filepath.Join(filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(path)))), target, filepath.Base(path))
		connection := connectionSurface[filepath.Base(path)]
		if _, seen := witnessed[target]; !seen {
			witnessed[target] = 0
		}
		for _, decl := range file.Decls {
			for _, exported := range exportedPositions(decl) {
				named := namedDrivers(t, fset, qualifiers, where, exported)
				// The connection surface is where the driver belongs, so
				// what it names there is the detector's positive control
				// rather than a finding.
				if connection {
					witnessed[target] += len(named)
					continue
				}
				scanned++
				offenders = append(offenders, named...)
			}
		}
	}
	// A sweep that read no exported declaration would agree with every
	// corpus, including one whose extractor had stopped seeing them.
	require.NotZero(t, scanned, "no exported declaration was read, so this sweep holds nothing")
	// And one that read them all but recognised no driver would agree
	// with a corpus that leaked in every file. Every target's db.go names
	// that target's driver in an exported signature by construction, so
	// each target has to witness at least one — keyed on the targets the
	// corpus has and not on driverModulePrefixes, because a control the
	// prefix list indexes is vacuous exactly when that list is what
	// broke.
	for target, count := range witnessed {
		require.NotZero(t, count,
			"no exported position on %s's connection surface named a driver type, so this sweep would not recognise that backend's driver anywhere", target)
	}
	require.Empty(t, offenders,
		"the emitted public surface names driver types, so a caller cannot swap targets without editing their program:\n%s",
		strings.Join(offenders, "\n"))
}

// exportedPosition is one caller-writable declaration: what to call it in
// a failure, and the syntax that must not name a driver.
type exportedPosition struct {
	what string
	node ast.Node
}

// exportedPositions is the caller-writable syntax a declaration puts in
// the package, or nothing when the declaration is unexported. Bodies are
// never returned: an unexported helper's use of the driver is the point.
func exportedPositions(decl ast.Decl) []exportedPosition {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		if !ast.IsExported(d.Name.Name) {
			return nil
		}
		// A method on an unexported type is unreachable from outside
		// the package however exported its own name is.
		if d.Recv != nil && !ast.IsExported(receiverBase(d.Recv)) {
			return nil
		}
		return []exportedPosition{{"func " + d.Name.Name, d.Type}}
	case *ast.GenDecl:
		var out []exportedPosition
		for _, spec := range d.Specs {
			switch s := spec.(type) {
			case *ast.TypeSpec:
				if !ast.IsExported(s.Name.Name) {
					continue
				}
				out = append(out, []exportedPosition{{"type " + s.Name.Name, s.Type}}...)
			case *ast.ValueSpec:
				// The declared type only. An initialiser is a body by
				// another name, and the compile-time interface
				// assertions the emission writes are unexported anyway.
				if s.Type == nil || !slices.ContainsFunc(s.Names, func(n *ast.Ident) bool { return ast.IsExported(n.Name) }) {
					continue
				}
				out = append(out, exportedPosition{"var " + s.Names[0].Name, s.Type})
			}
		}
		return out
	}
	return nil
}

// receiverBase is the type a method hangs off, pointer or not.
func receiverBase(recv *ast.FieldList) string {
	expr := recv.List[0].Type
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	if ident, ok := expr.(*ast.Ident); ok {
		return ident.Name
	}
	return ""
}

// namedDrivers is every driver type the caller-writable half of one
// declaration names. Unexported struct fields and unexported interface
// methods are pruned as it walks: they are in the declaration but not
// in the surface, since no caller outside the package can name either.
//
// The prune is on those two node kinds and not on *ast.Field generally,
// because a function's parameters and results are *ast.Field too and
// their names are lowercase by convention. Pruning by name there hid
// every exported signature that took a driver value — `func New(driver
// neo4j.DriverWithContext)` and, the case this gate exists for, a
// method taking `arg dbtype.Date`. What a caller has to be able to
// write is the TYPE; the parameter's own name is not theirs to say.
func namedDrivers(t *testing.T, fset *token.FileSet, qualifiers map[string]string, where string, pos exportedPosition) []string {
	t.Helper()
	var found []string
	var walk func(ast.Node)
	walk = func(node ast.Node) {
		ast.Inspect(node, func(n ast.Node) bool {
			switch f := n.(type) {
			case *ast.StructType:
				walkExportedFields(f.Fields, walk)
				return false
			case *ast.InterfaceType:
				walkExportedFields(f.Methods, walk)
				return false
			case *ast.SelectorExpr:
				ident, ok := f.X.(*ast.Ident)
				if !ok {
					return true
				}
				if path, isDriver := qualifiers[ident.Name]; isDriver {
					found = append(found, fmt.Sprintf("%s: %s names %s (%s)", where, pos.what, render(t, fset, f), path))
				}
				return true
			}
			return true
		})
	}
	walk(pos.node)
	return found
}

// walkExportedFields descends into the members of a struct or interface
// a caller can reach: the exported ones, plus embedded members, which
// declare no name and are promoted.
func walkExportedFields(list *ast.FieldList, walk func(ast.Node)) {
	if list == nil {
		return
	}
	for _, field := range list.List {
		if len(field.Names) == 0 ||
			slices.ContainsFunc(field.Names, func(n *ast.Ident) bool { return ast.IsExported(n.Name) }) {
			walk(field.Type)
		}
	}
}

// driverQualifiers is the package qualifiers one file binds to driver
// modules — `dbtype` for the neo4j driver's type package, and so on.
func driverQualifiers(t *testing.T, path string, file *ast.File) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, imp := range file.Imports {
		quoted, err := strconv.Unquote(imp.Path.Value)
		require.NoError(t, err, "%s: import path %s", path, imp.Path.Value)
		if !slices.ContainsFunc(driverModulePrefixes, func(p string) bool { return strings.HasPrefix(quoted, p) }) {
			continue
		}
		// A dot-import would put driver names into the file's own
		// namespace as bare identifiers, where a qualifier sweep cannot
		// see them. The emission writes none; if one ever appears this
		// stops rather than passing blind.
		require.False(t, imp.Name != nil && imp.Name.Name == ".",
			"%s: dot-imports %s, which this sweep cannot follow", path, quoted)
		out[importQualifier(imp, quoted)] = quoted
	}
	return out
}

// importQualifier is the name a file writes an import under: the alias
// when it has one, and otherwise the path's last element — stepping over
// a `/vN` module-version element, which is why `github.com/jackc/pgx/v5`
// is written `pgx`.
func importQualifier(imp *ast.ImportSpec, path string) string {
	if imp.Name != nil {
		return imp.Name.Name
	}
	parts := strings.Split(path, "/")
	last := parts[len(parts)-1]
	if len(parts) > 1 && regexp.MustCompile(`^v[0-9]+$`).MatchString(last) {
		return parts[len(parts)-2]
	}
	return last
}

// The Bolt driver's own carrier vocabulary, split by the shape the
// emitted assertion takes. neo4j.PropertyValue is
//
//	bool | int64 | float64 | string | Point2D | Point3D |
//	Date | LocalTime | LocalDateTime | Time | Duration | time.Time |
//	[]byte | []any
//
// (the PropertyValue constraint in the driver's neo4j/graph.go under v5,
// the same plus the Vector and UUID named types under v6) and
// neo4j.RecordValue (the RecordValue constraint in neo4j/record.go) is
// that set plus map[string]any, Node, Relationship and Path. A value the
// driver hands to generated code came off one of those two constraints,
// so a type assertion on it can only be true for a member of them —
// every other name is an assertion that is false for every value the
// driver can produce, which is not a decode but a decode that always
// fails.
//
// Two sets rather than one because the two axes fail differently: a
// wrong slice carrier is caught by the compiler wherever it reaches
// neo4j.GetProperty[T], and a wrong element carrier is caught by nothing
// at all (see TestNeo4jGoldensAssertOnlyDriverCarriers).
//
// The value is a witness flag: true says a golden in this corpus asserts
// this carrier, false says the driver allows it and no golden reaches
// it. Both halves are checked, so each entry is a claim about the corpus
// that a corpus edit can falsify — which is what a bare allow-list could
// not be. An allow-list only ever says "not this", and a corpus that
// asserted nothing at all would satisfy it; it is also how the []byte
// entry sat here through a fixture's worth of BYTES properties without
// one golden ever reaching it, because a non-nullable BYTES decodes
// through GetProperty[[]byte] and never emits an assertion.
//
// The ledger lives here rather than beside the goldens on purpose:
// -update rewrites goldens and cannot touch this file, so deleting the
// one fixture that witnesses a carrier still reddens after a
// regeneration.
//
// Slice axis: GetProperty's own doc says "any property array value other
// than byte array is typed as []any", and the hydrator builds exactly
// that — `func (h *hydrator) array() []any` (internal/bolt/hydrator.go).
// So these two are the whole set, whatever the schema declared the
// element width to be.
var driverSliceCarriers = map[string]bool{
	"[]any":  true,
	"[]byte": true,
}

// Scalar axis: the named types of the two constraints, spelled as the
// emission spells them. `any` is deliberately absent. It is a member of
// neither constraint, and `x.(any)` is not a widening no-op: a type
// assertion on a nil interface value is false whatever type it names, so
// asserting to `any` fails on exactly the null the property or element
// was declared able to hold. The emission has to omit the assertion
// rather than name `any` in one.
//
// The unwitnessed half below is not a backlog. Most of those carriers
// are only ever named by an assertion inside a list walk — a scalar
// column of the same width decodes through neo4j.GetRecordValue[T],
// whose constraint the compiler checks — so their flags flip the day a
// fixture declares LIST<POINT> or a projected list of nodes, and not
// before. dbtype.Duration flipped that way: temporal_list_param declares
// LIST<DURATION> for its nullable list parameter, and the property side
// of that declaration walks the list and asserts the element.
// dbtype.LocalTime and dbtype.Time flipped the same way, from inside a
// union member: union_list_temporal_member declares ANY<LIST<LOCAL TIME>
// | INT64> and its ZONED TIME sibling, and the union's decode walks the
// member list and asserts each element (bd gqlc-oo5p). dbtype.LocalDateTime
// has no such route — LOCAL DATETIME folds to TIMESTAMP as a declared
// property width — so only a projected list could flip it.
//
// dbtype.UUID is the one unwitnessed entry that IS settled, and settled
// the other way: v6's driver can produce it, so it belongs to the
// vocabulary, and no emission asserts it because gqlc carries a UUID as
// a string on both neo4j majors (ADR 0047), the only targets this sweep
// reads. Its flag flipping to true is a
// driver type returning to the emitted code, which is what the row is
// kept to catch.
//
// dbtype.Vector[T] is spelled as the emission spells it: the assertion is
// inside the generic toVector of vector_neo4j.go (ADR 0051), over a type
// parameter constrained to dbtype.VectorElement. neo4j.PropertyValue names
// all six instantiations that constraint admits, so the assertion is true
// for every vector the v6 driver can hand back.
var driverScalarCarriers = map[string]bool{
	"bool":                true,
	"int64":               true,
	"float64":             true,
	"string":              true,
	"time.Time":           true,
	"dbtype.Date":         true,
	"dbtype.Duration":     true,
	"dbtype.LocalTime":    true,
	"dbtype.Time":         true,
	"dbtype.Relationship": true,
	"dbtype.Vector[T]":    true,

	"map[string]any":       false,
	"dbtype.UUID":          false,
	"dbtype.Point2D":       false,
	"dbtype.Point3D":       false,
	"dbtype.LocalDateTime": false,
	"dbtype.Node":          false,
	"dbtype.Path":          false,
}

// Seam axis: the generator's OWN types, asserted on the generator's own
// unexported driverOrTx interface. These are not decodes and the Bolt
// driver never produces them — gqlc constructs every value that reaches
// such an assertion, in the same db.go that declares the type — so the
// two ledgers above are the wrong question to ask of them and would
// answer "false for every value the driver can produce", which is true
// and irrelevant.
//
// This axis exists because the sweep below rests on a premise that was
// true when it was written and stopped being true when Queries.Begin
// landed: that every type assertion in an emitted neo4j file is a decode
// on something Bolt handed back. Begin's `q.db.(driverDB)` is the first
// that is not. The premise is not restored by excluding db.go from the
// sweep — that would blind it to any decode a later change emits there —
// so the assertions are enumerated instead, on the same terms as the
// other two axes: a witness flag, both halves checked, so an emission
// that stops asserting driverDB reddens and one that starts asserting
// txDB reddens too.
var generatorSeamCarriers = map[string]bool{
	// Begin refuses a transaction-bound handle by asking whether the
	// bound seam is the driver arm.
	"driverDB": true,

	// The other implementation of driverOrTx. Nothing asserts it today:
	// WithTx and Tx.Queries both construct it directly, and Begin needs
	// to know only that it is NOT looking at driverDB.
	"txDB": false,
}

// witnessedCarriers names the carriers a ledger claims some golden in
// the corpus asserts.
func witnessedCarriers(ledger map[string]bool) []string {
	var names []string
	for name, witnessed := range ledger {
		if witnessed {
			names = append(names, name)
		}
	}
	return names
}

// TestNeo4jGoldensAssertOnlyDriverCarriers pins the emitted decode
// against the driver's type set rather than against the schema's. A
// property declared LIST<STRING> is a []string in the struct the caller
// writes against, but it never arrives as one: Bolt hydrates every
// array but a byte array into []any and narrows nothing, so `v.([]string)`
// is an assertion that is false for every value the driver can produce.
// Such an assertion is not a decode, it is a decode that always fails,
// and the emission has to walk the []any and convert element by element
// instead.
//
// The same defect lands one axis over, on the element the walk reaches:
// `elem.(int32)` for a LIST<INT32> is as false as `v.([]int32)` was, and
// nothing but this sweep can see it. The slice arm is held up by the
// compiler wherever a wrong carrier reaches neo4j.GetProperty[T], whose
// PropertyValue constraint refuses it; inside the walk there is no such
// constraint, because a []any element is an `any` and asserting an `any`
// to anything at all compiles.
//
// What the sweep finds is then compared against the ledger's witness
// flags rather than only counted. A count says an assertion was
// examined; it does not say which, and there is no corpus this repo
// would accept in which the scalar count reaches zero, so counting it
// guarded nothing. Set equality names each carrier separately, so
// deleting the one fixture that reaches a carrier reddens naming that
// carrier — and a fixture that reaches a new one reddens too, which is
// what keeps the ledger's "no golden asserts this" half from quietly
// becoming false.
//
// Swept syntactically over every neo4j golden rather than checked on one
// fixture, because the defect is a missing arm and a missing arm is
// invisible wherever no fixture reaches it. The sweep asserts a property
// of the text and not equality with a stored blob, so -update cannot
// bless a violation: regeneration rewrites the goldens from the same
// emission, and an emission that still names []string still fails here.
func TestNeo4jGoldensAssertOnlyDriverCarriers(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join(fixtureRoot(), "valid", "*", "golden", "neo4j-go-v*", "*.go"))
	require.NoError(t, err)
	require.NotEmpty(t, paths, "no neo4j golden was swept, so this test holds nothing")

	var offenders []string
	sweptSlice, sweptScalar := map[string]bool{}, map[string]bool{}
	sweptSeam := map[string]bool{}
	fset := token.NewFileSet()
	for _, path := range paths {
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		require.NoError(t, err, "parsing %s", path)
		ast.Inspect(file, func(n ast.Node) bool {
			assertion, ok := n.(*ast.TypeAssertExpr)
			if !ok || assertion.Type == nil {
				return true
			}
			named := render(t, fset, assertion.Type)
			// The generator's own seam is answered first: it is not a
			// decode, so neither driver ledger can judge it.
			if _, isSeam := generatorSeamCarriers[named]; isSeam {
				sweptSeam[named] = true
				return true
			}
			// A carrier counts as swept only once the assertion is known
			// to be on its axis and known to be one the ledger admits, so
			// an offender is never recorded as its own witness.
			ledger, swept := driverScalarCarriers, sweptScalar
			if _, isSlice := assertion.Type.(*ast.ArrayType); isSlice {
				ledger, swept = driverSliceCarriers, sweptSlice
			}
			if _, admitted := ledger[named]; admitted {
				swept[named] = true
				return true
			}
			offenders = append(offenders, fmt.Sprintf("%s:%d: %s",
				path, fset.Position(assertion.Pos()).Line, render(t, fset, assertion)))
			return true
		})
	}
	require.Empty(t, offenders,
		"a Bolt driver hands back only what neo4j.PropertyValue and neo4j.RecordValue name, so these assertions are false for every value it can produce")

	for _, axis := range []struct {
		name   string
		ledger map[string]bool
		swept  map[string]bool
	}{
		{"slice", driverSliceCarriers, sweptSlice},
		{"scalar", driverScalarCarriers, sweptScalar},
		{"generator seam", generatorSeamCarriers, sweptSeam},
	} {
		want := witnessedCarriers(axis.ledger)
		require.NotEmpty(t, want,
			"the %s ledger claims no witness at all, so its half of this sweep would hold on a corpus that asserts nothing", axis.name)
		require.ElementsMatch(t, want, slices.Collect(maps.Keys(axis.swept)),
			"the %s carriers the goldens assert are no longer the ones this ledger claims: a name only the first list holds "+
				"has lost the fixture that reached it, and a name only the second holds is one a golden now reaches and the "+
				"ledger still calls unwitnessed", axis.name)
	}
}

// TestGoldenBuild compiles the nested test/data/codegen module so that
// spurious or missing imports in generated golden packages are caught by
// go test ./internal/codegen/... rather than only by just test-codegen-fence.
func TestGoldenBuild(t *testing.T) {
	abs, err := filepath.Abs(fixtureRoot())
	require.NoError(t, err)
	cmd := exec.CommandContext(t.Context(), "go", "build", "./...")
	cmd.Dir = abs
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "generated golden packages do not compile:\n%s", out)
}

// TestUpdateIgnoresTheTargetFilter pins the blast radius of -update: a
// run narrowed to one target must leave the fixture's other targets
// byte-for-byte alone. A rewrite driven by the per-target subtests
// narrows with `go test -run` while a wipe in the fixture body does
// not, so such a run exits 0 having deleted the unselected target's
// goldens.
//
// Runs the suite as a subprocess because nothing else exercises the
// interaction between -run's filtering and the update path, and points
// that subprocess at a throwaway copy: -update writes, and a test run
// that did not ask for -update must leave the committed corpus alone.
// The copy is brought into sync before the measurement so that corpus
// drift, whose regeneration is legitimate, cannot present as a target-
// filter failure. Whether -update is a no-op on the committed corpus is
// TestValid's question, not this one's.
func TestUpdateIgnoresTheTargetFilter(t *testing.T) {
	const (
		fixture  = "many_col_many"
		selected = "neo4j-go-v5"
	)
	root := t.TempDir()
	require.NoError(t, os.CopyFS(root, os.DirFS(trackedFixtureDir)))
	golden := filepath.Join(root, "valid", fixture, "golden")

	updateCopy(t, root, fixture)
	before := snapshotTree(t, golden)
	require.Contains(t, before, filepath.Join("neo4j-go-v6", "db.go"),
		"fixture %s must be enrolled in a second target for this test to mean anything", fixture)

	updateCopy(t, root, fixture+"/"+selected)

	require.Equal(t, before, snapshotTree(t, golden),
		"-update narrowed to %q changed %s's golden tree", selected, fixture)
}

// TestUpdateCannotPreserveGoldensOnFailure pins the other half of
// -update's blast radius: a run that fails to generate must not leave a
// golden tree behind that a later run will accept.
//
// Regenerating into memory and writing only once every target succeeded
// looks like the safe ordering and is the dangerous one. Generation
// aborts the fixture before anything is written, so the previous
// emission survives intact — and the corpus's compile gate then builds
// those stale goldens and passes. The evidence for a change lives in the
// golden diff, so a change whose regeneration failed presents as a change
// with no diff: indistinguishable from one that legitimately emits the
// same bytes.
//
// Wiping first makes the failure visible in the corpus instead. A fixture
// whose regeneration did not finish has no goldens, so the next ordinary
// run fails on the missing tree rather than passing on the old one.
//
// Runs as a subprocess for the same reason the target-filter test does:
// -update writes, and it must write to a throwaway copy.
func TestUpdateCannotPreserveGoldensOnFailure(t *testing.T) {
	const fixture = "many_col_many"
	root := t.TempDir()
	require.NoError(t, os.CopyFS(root, os.DirFS(trackedFixtureDir)))
	golden := filepath.Join(root, "valid", fixture, "golden")

	updateCopy(t, root, fixture)
	require.NotEmpty(t, snapshotTree(t, golden),
		"fixture %s must have goldens for this test to mean anything", fixture)

	// An unaliased expression column: it parses and resolves, so the
	// failure lands in generation rather than in the fixture loader, which
	// is the case the ordering has to survive.
	queries := filepath.Join(root, "valid", fixture, "queries.cypher")
	text, err := os.ReadFile(queries)
	require.NoError(t, err)
	broken := string(text) + "\n// name: ProbeUngeneratable :one\nMATCH (p:Person) RETURN p.age + 1\n"
	require.NoError(t, os.WriteFile(queries, []byte(broken), 0o644))

	out, err := runUpdate(t, root, fixture)
	require.Error(t, err, "-update accepted a fixture it cannot generate:\n%s", out)

	require.Empty(t, snapshotTree(t, golden),
		"-update failed and left %s's previous goldens in place, so the corpus still compiles and diffs clean", fixture)
}

// updateCopy runs the suite under -update against the corpus at root,
// narrowed to the named TestValid subtest path, and requires it to
// succeed.
func updateCopy(t *testing.T, root, subtest string) {
	t.Helper()
	out, err := runUpdate(t, root, subtest)
	require.NoError(t, err, "-update run over %q failed:\n%s", subtest, out)
}

// runUpdate is updateCopy without the verdict, for the caller that wants
// the failure.
func runUpdate(t *testing.T, root, subtest string) ([]byte, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", "test", ".", "-count=1", "-update",
		"-run", "TestConformanceSuite/TestValid/"+subtest)
	cmd.Env = append(os.Environ(), childRootEnv+"="+root)
	return cmd.CombinedOutput()
}

// snapshotTree reads every file under root into a map keyed by path
// relative to root. A root that does not exist is the empty tree, so that
// "these goldens are gone" and "these goldens are empty" are the same
// answer to a caller comparing trees.
func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := make(map[string]string)
	if _, err := os.Stat(root); errors.Is(err, os.ErrNotExist) {
		return out
	}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		contents, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		out[rel] = string(contents)
		return nil
	})
	require.NoError(t, err)
	return out
}

// TestGeneratedHeaderFormat fences the emitted-file header format (spec
// §5.2, §6.1) byte-level: fixed prefix, one non-whitespace version token,
// fixed suffix, LF, blank line. Walks every valid fixture's golden .go
// files so a future template regression that smuggled a build timestamp,
// UUID, hostname, doc comment, or //go:build line between the header and
// the package clause fails at unit-test time — not at the golden-diff
// review surface. Regex-anchored: pathological version overrides with
// embedded whitespace (`v1.0 dev`) fail the match.
func TestGeneratedHeaderFormat(t *testing.T) {
	headerRe := regexp.MustCompile(`^// Code generated by gqlc \S+\. DO NOT EDIT\.\n\n`)

	// The skeleton fixture's db.go carries the header at its most minimal
	// form; assert the exact byte layout the current binary's "dev" default
	// produces so a template regression that dropped the trailing blank
	// line or the LF still fails even if the regex accidentally accepts.
	// Every target the fixture is enrolled in gets the same treatment.
	const skeletonExpected = "// Code generated by gqlc dev. DO NOT EDIT.\n\n"
	skeletonDBs, err := filepath.Glob(filepath.Join(fixtureRoot(), "valid", "skeleton", "golden", "*", "db.go"))
	require.NoError(t, err)
	require.NotEmpty(t, skeletonDBs, "skeleton golden must exist")
	for _, path := range skeletonDBs {
		skeletonBytes, err := os.ReadFile(path)
		require.NoError(t, err)
		require.True(t,
			strings.HasPrefix(string(skeletonBytes), skeletonExpected),
			"%s must open with byte-exact header %q; got %q",
			path, skeletonExpected, string(skeletonBytes[:min(len(skeletonBytes), len(skeletonExpected))]))
	}

	// Walk every valid fixture's golden tree. Every .go file in every
	// golden subtree carries the header; a fixture with no .go file
	// (unlikely but not forbidden) just contributes nothing.
	validDirs, err := filepath.Glob(filepath.Join(fixtureRoot(), "valid", "*"))
	require.NoError(t, err)
	require.NotEmpty(t, validDirs, "valid fixtures must exist")

	sawAny := false
	for _, dir := range validDirs {
		goldens, err := filepath.Glob(filepath.Join(dir, "golden", "*", "*.go"))
		require.NoError(t, err)
		for _, path := range goldens {
			sawAny = true
			contents, err := os.ReadFile(path)
			require.NoError(t, err, "reading %s", path)
			// Longest expected header comfortably under 128 bytes:
			// `// Code generated by gqlc v0.0.0-20260711-<40chars>. DO NOT EDIT.\n\n`
			// weighs ~85; 128 gives slack for future release-recipe forms.
			window := contents
			if len(window) > 128 {
				window = window[:128]
			}
			require.True(t, headerRe.Match(window),
				"golden %s does not match header regex; first 128 bytes: %q",
				path, string(window))
		}
	}
	require.True(t, sawAny, "walk must encounter at least one golden .go file")
}

// carrierFamily is one neutral carrier file and what is emitted on its
// terms. ADR 0033 gives the terms — the file lands only when the package
// names a carrier, and never without the target's conversions — and ADR
// 0047 puts uuid.go on them beside temporal.go. The two are triggered
// apart (codegen.ReferencesTemporalCarrier, codegen.ReferencesUUIDCarrier),
// so each is swept on its own and one package can hold either, both or
// neither.
type carrierFamily struct {
	// name says which family a failure is about.
	name string
	// file is the neutral half, byte-identical across the three enrolled
	// targets.
	file string
	// carriers are the exported names file declares.
	carriers []string
	// bridges names the driver bridges that are files of their own — see
	// carrierFamilies for the rule they are read by.
	bridges []string
	// subject and cost are the two places a breach reads differently per
	// family: what was named, and what an unreferenced file takes from
	// the caller's package.
	subject, cost string
}

// carrierFamilies is the table the emission sweeps and the per-target rows
// are both driven from.
//
// bridges is by the path the backend hands codegen.File:
// internal/codegen/neo4j's Generate emits temporal_neo4j.go and
// uuid_neo4j.go for both neo4j targets, and internal/codegen/age emits
// neither — see inPlaceCarrierBridges.
//
// By name and not by the temporal_*.go shape, because a query source's
// basename is the author's: temporal_x.cypher emits temporal_x.cypher.go,
// and read as a bridge that file was left out of the reference scan and
// lent its function names to the trigger (bd gqlc-npmf). Dropping the
// .cypher.go suffix from the shape would hold only while both backends'
// groupBySource keep spelling that suffix, and nothing here would redden
// when one stopped.
//
// A name missing from a list is refused by name — see isUnlistedBridge.
// The bridge arm does not do that on its own: the unlisted file is
// counted as no bridge, which breaches on the two neo4j targets and
// passes on AGE, where inPlaceCarrierBridges satisfies the arm from
// models.go. A name listed here that no backend emits any more is caught
// by the sweep, which requires each one to have been seen.
var (
	temporalFamily = carrierFamily{
		name:     "temporal",
		file:     "temporal.go",
		carriers: codegen.TemporalCarriers,
		bridges:  []string{"temporal_neo4j.go"},
		subject:  "a temporal carrier",
		cost:     "five exported names are",
	}
	uuidFamily = carrierFamily{
		name:     "UUID",
		file:     "uuid.go",
		carriers: []string{codegen.UUIDCarrier},
		bridges:  []string{"uuid_neo4j.go"},
		subject:  "the UUID carrier",
		cost:     "one exported name is",
	}
	carrierFamilies = []carrierFamily{temporalFamily, uuidFamily}
)

// isBridge reports whether a golden package's file is this family's driver
// bridge, as a file of its own. A target need not bring one — see
// inPlaceCarrierBridges.
func (f carrierFamily) isBridge(base string) bool {
	return slices.Contains(f.bridges, base)
}

// isUnlistedBridge reports whether a file has a bridge's shape —
// temporal_*.go, uuid_*.go — and is neither listed nor a query file. Such
// a file is a breach on every target, whatever the other arms say, so
// that the backend which adds or renames a bridge is sent to
// carrierFamilies.
//
// A query file is told apart by the .cypher.go both backends' groupBySource
// append to the source's stem — the only emitted names an author chooses,
// and the suffix no fixed name in either Generate carries. This is the
// suffix the lists above decline to classify bridges by, used here where
// its drift is loud: a backend that stopped spelling it would have its
// temporal_x query file refused by name, not read as a bridge.
func (f carrierFamily) isUnlistedBridge(base string) bool {
	return strings.HasPrefix(base, strings.TrimSuffix(f.file, ".go")+"_") && strings.HasSuffix(base, ".go") &&
		!strings.HasSuffix(base, ".cypher.go") && !f.isBridge(base)
}

// unlistedBridge is the breach for a file isUnlistedBridge answered for.
// It names both repairs, because listing is the wrong one for a query
// file whose backend dropped the suffix: on the list it would be left out
// of the reference scan, which is bd gqlc-npmf again.
func (f carrierFamily) unlistedBridge(base string) string {
	return fmt.Sprintf("emits %s, which is named like a driver bridge and is not among the %s family's bridges in carrierFamilies. If it is a bridge, list it there, so that it is left out of the reference scan and the functions it declares count as naming a carrier. If it is a query file, do not: a backend has stopped ending query files in .cypher.go, which is what isUnlistedBridge tells one from a bridge by", base, f.name)
}

// inPlaceCarrierBridges names, per target, the file a backend converts in
// when its bridge is not a file of its own. agtype has no temporal value
// at all, so AGE's conversions are the encode and decode helpers in
// models.go, beside every other encoding it emits — ADR 0033 puts the
// conversions in unexported positions and does not place them in a file,
// and gqlc-fg0r left the name to whatever the AGE renderer chose. The
// same file serves both families: agtype has no UUID either, and AGE's
// half of that width is the decoder agtypeUUID in models.go. It has no
// encoder — a UUID argument marshals itself through the JSON encoder
// every argument takes (ADR 0047).
//
// The limit this carries: for such a target the bridge arm confirms the
// named file references a carrier, and cannot tell a conversion from a
// struct field. What holds AGE's conversions themselves is the encode and
// decode tests in internal/codegen/age.
var inPlaceCarrierBridges = map[string]string{"apache-age-pgx-v5": "models.go"}

// carrierEmission is what one golden package says about one family's
// emission trigger: where the package first names a carrier outside the
// declaration files, whether it emitted the carriers, and which driver
// bridges stand beside them.
type carrierEmission struct {
	family       carrierFamily
	referencedBy string
	carriers     bool
	bridges      []string
	// unlisted holds the files isUnlistedBridge answered for.
	unlisted []string
}

// noCarrierBridge is the bridge arm's breach. It names the table because a
// bridge emitted under a name that is not in it reads here as no bridge.
const noCarrierBridge = "emits the carrier declarations with no driver bridge beside them, so nothing converts what the driver hands over; a bridge that is a file of its own is read by name from carrierFamilies"

// breach reports how a golden package violates ADR 0033's emission
// trigger, or "" when it holds. A string rather than an assertion so
// that the requirement itself, and not only the classification it reads,
// can be run over package shapes the committed corpus does not hold —
// every golden in the corpus satisfies all four arms, so an assertion
// written against the corpus alone is one nothing can redden.
func (e carrierEmission) breach() string {
	if len(e.unlisted) > 0 {
		return e.family.unlistedBridge(e.unlisted[0])
	}
	if e.referencedBy != "" {
		switch {
		case !e.carriers:
			return e.family.undeclared(e.referencedBy)
		case len(e.bridges) == 0:
			return noCarrierBridge
		}
		return ""
	}
	if e.carriers {
		return e.family.unreferenced()
	}
	return ""
}

// undeclared is the emit half's breach, for a carrier named at ref.
func (f carrierFamily) undeclared(ref string) string {
	return fmt.Sprintf("names %s at %s and emits no %s, so the package does not compile", f.subject, ref, f.file)
}

// unreferenced is the do-not-emit half's breach.
func (f carrierFamily) unreferenced() string {
	return fmt.Sprintf("emits %s and names no carrier anywhere else, so %s taken out of the caller's package for nothing", f.file, f.cost)
}

// readCarrierEmission classifies one golden package directory. It
// asserts nothing; the requirements are held by the caller, so the
// classification can be witnessed on package shapes the committed corpus
// does not yet hold.
//
// A carrier is looked for as an identifier and never as a substring:
// Date sits inside LocalDateTime and inside entity names a schema chose,
// and the Sel of a qualified type belongs to another package — time.Time
// is the TIMESTAMP carrier and would otherwise match Time on every
// fixture that projects a timestamp.
//
// A function a bridge file declares counts as naming a carrier too. A
// neo4j package that only DECODES a closed union with a DATE member
// spells `case dbtype.Date: v1 := toDate(t)` and returns the result as
// `any`: it names toDate and never Date, and does not compile without
// temporal.go, which declares toDate's result type. Read for the type
// names alone, that package breached the do-not-emit half, and the
// breach text pointed at narrowing the trigger that keeps it compiling
// (bd gqlc-o8p3). The names are read off the bridge files rather than
// spelled here, so a conversion added to a bridge is covered when it is
// added. uuid.go has the same shape one line over: that decode reads
// `case string: v1, err := toUUID(t)` and names toUUID and never UUID
// (fixture union_only_uuid_carrier_decode_only).
//
// The carrier file and the bridge files are themselves left out
// of the reference scan, because they name the carriers by being what
// they are and would make the trigger read as satisfied by its own
// presence. An in-place bridge contributes none: its file is not set apart
// from the package, so there is no declaration list to read.
func readCarrierEmission(dir string, family carrierFamily) (carrierEmission, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return carrierEmission{}, err
	}

	out := carrierEmission{family: family}
	fset := token.NewFileSet()
	scanned := map[string]*ast.File{}
	names := map[string]bool{}
	for _, name := range family.carriers {
		names[name] = true
	}
	for _, path := range paths {
		base := filepath.Base(path)
		if base == family.file {
			out.carriers = true
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return carrierEmission{}, fmt.Errorf("parsing %s: %w", path, err)
		}
		if !family.isBridge(base) {
			if family.isUnlistedBridge(base) {
				out.unlisted = append(out.unlisted, base)
			}
			scanned[path] = file
			continue
		}
		out.bridges = append(out.bridges, base)
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil {
				names[fn.Name.Name] = true
			}
		}
	}

	inPlace := inPlaceCarrierBridges[filepath.Base(dir)]
	for _, path := range paths {
		file, ok := scanned[path]
		if !ok {
			continue
		}
		line := firstNamed(file, names)
		if line == token.NoPos {
			continue
		}
		if out.referencedBy == "" {
			out.referencedBy = fmt.Sprintf("%s:%d", path, fset.Position(line).Line)
		}
		if filepath.Base(path) == inPlace {
			out.bridges = append(out.bridges, inPlace)
		}
	}
	return out, nil
}

// firstNamed answers where a file first spells an unqualified identifier
// in names, or token.NoPos when it spells none.
func firstNamed(file *ast.File, names map[string]bool) token.Pos {
	found := token.NoPos
	ast.Inspect(file, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.SelectorExpr:
			return false
		case *ast.Ident:
			if names[node.Name] && found == token.NoPos {
				found = node.Pos()
			}
		}
		return found == token.NoPos
	})
	return found
}

// TestTemporalCarriersAreEmittedExactlyWhenReferenced holds ADR 0033's
// emission trigger in both directions, per golden package: temporal.go
// is present when the rest of the package names a carrier or a function
// its bridge file declares, absent when it does neither, and never alone — a package that emits the carriers emits
// the target's driver bridge beside them.
//
// Both halves are load-bearing and they fail differently. Omission is a
// package that does not compile — a Date field with no Date declared.
// Emission with nothing referencing it is five exported names taken out
// of the caller's package for no reason, and reservedIdentifiers refuses
// a schema element of any of those names whether or not the file lands,
// so the cost is paid by every batch.
//
// The trigger is read off the corpus rather than off the predicate, so a
// mutant predicate that answers true unconditionally does not redden
// here while the committed goldens stand: what kills it first is
// TestValid's golden comparison (an emitted temporal.go no golden dir
// holds). This test reddens on the second pass only, after -update has
// written temporal.go into every carrier-free fixture's goldens and its
// absent half can see the damage.
//
// No golden breaches, so that the arms can fire at all is held by
// TestTemporalEmissionIsReadPerTarget, which runs the classification over
// shapes this corpus does not hold.
func TestTemporalCarriersAreEmittedExactlyWhenReferenced(t *testing.T) {
	sweepCarrierEmission(t, temporalFamily)
}

// TestUUIDCarrierIsEmittedExactlyWhenReferenced is the sweep above for
// uuid.go, which ADR 0047 emits on the same terms and
// codegen.ReferencesUUIDCarrier triggers apart from temporal.go.
//
// Before it, only the omission half was held, by TestGoldenBuild. A
// uuid.go emitted with nothing naming UUID compiles, and the golden
// comparison that would refuse it is satisfied by regenerating the
// goldens, which is the step a change to the trigger takes anyway
// (bd gqlc-51b0). The order of reddening is the one described above: an
// over-emitting trigger fails TestValid first and this test once -update
// has written the file in.
func TestUUIDCarrierIsEmittedExactlyWhenReferenced(t *testing.T) {
	sweepCarrierEmission(t, uuidFamily)
}

// sweepCarrierEmission holds one family's trigger over every golden
// package, and then holds that the sweep was not vacuous.
//
// The witnesses are counted per target and never as a total. A target
// whose goldens all lack the carrier passes the requirement on every
// package, and a total would let the other two targets' packages stand
// in for it — so the bridge arm, which is read differently per target
// (a file of its own on the two neo4j majors, in place on AGE), would go
// unreached there behind a green count. The targets are the registry's
// keys rather than the directory names found, so a target with no golden
// at all is a zero here and not an absent row.
func sweepCarrierEmission(t *testing.T, family carrierFamily) {
	t.Helper()

	goldens, err := filepath.Glob(filepath.Join(fixtureRoot(), "valid", "*", "golden", "*"))
	require.NoError(t, err)
	require.NotEmpty(t, goldens, "no golden package was swept, so this test holds nothing")

	withCarrier, without := map[string]int{}, map[string]int{}
	bridgesSeen := map[string]bool{}
	for _, dir := range goldens {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		require.NoError(t, err)
		if len(files) == 0 {
			continue
		}
		emission, err := readCarrierEmission(dir, family)
		require.NoError(t, err)
		require.Empty(t, emission.breach(), "%s %s", dir, emission.breach())
		for _, bridge := range emission.bridges {
			bridgesSeen[bridge] = true
		}
		if emission.referencedBy != "" {
			withCarrier[filepath.Base(dir)]++
			continue
		}
		without[filepath.Base(dir)]++
	}

	reg, err := backends.Registry()
	require.NoError(t, err)
	for _, target := range reg.Keys() {
		require.NotZero(t, withCarrier[target], "no %s golden references %s, so the emit half of the %s trigger is unwitnessed on that target", target, family.subject, family.name)
		require.NotZero(t, without[target], "every %s golden references %s, so the do-not-emit half of the %s trigger is unwitnessed on that target", target, family.subject, family.name)
	}
	for _, bridge := range family.bridges {
		require.True(t, bridgesSeen[bridge], "no golden package emits %s, so the %s family lists a bridge no backend writes", bridge, family.name)
	}
}

// TestTemporalEmissionIsReadPerTarget holds the classification above
// against package shapes the committed corpus does not hold: every
// breaching one, and a query file named like a bridge.
//
// What the requirement wants is that the target emitted ITS bridge. A
// bridge file is read by the names its family lists, and a package that
// emits a temporal_<driver>.go nobody listed is refused for that, on a
// target that bridges in place as on one that does not. A file of its
// own is not the whole rule — a target may bridge in a file it already
// emits, which the apache-age-pgx-v5 rows hold and which is what AGE does
// (bd gqlc-fg0r, gqlc-mv3r).
func TestTemporalEmissionIsReadPerTarget(t *testing.T) {
	// The rows take three texts from the family — the emit half's, the
	// do-not-emit half's and the unlisted bridge's — so each is spelled
	// once here for them to be held against.
	require.Equal(t,
		"names a temporal carrier at models.go:3 and emits no temporal.go, so the package does not compile",
		temporalFamily.undeclared("models.go:3"))
	require.Equal(t,
		"emits temporal.go and names no carrier anywhere else, so five exported names are taken out of the caller's package for nothing",
		temporalFamily.unreferenced())
	require.Equal(t,
		"emits temporal_age.go, which is named like a driver bridge and is not among the temporal family's bridges in carrierFamilies. If it is a bridge, list it there, so that it is left out of the reference scan and the functions it declares count as naming a carrier. If it is a query file, do not: a backend has stopped ending query files in .cypher.go, which is what isUnlistedBridge tells one from a bridge by",
		temporalFamily.unlistedBridge("temporal_age.go"))
	runCarrierEmissionRows(t, temporalFamily)
}

// TestUUIDEmissionIsReadPerTarget runs the same rows for uuid.go, spelled
// with UUID, toUUID and uuid_neo4j.go. The corpus holds no breaching UUID
// package either, so these are what show TestUUIDCarrierIsEmittedExactlyWhenReferenced
// can fire.
func TestUUIDEmissionIsReadPerTarget(t *testing.T) {
	require.Equal(t,
		"names the UUID carrier at models.go:3 and emits no uuid.go, so the package does not compile",
		uuidFamily.undeclared("models.go:3"))
	require.Equal(t,
		"emits uuid.go and names no carrier anywhere else, so one exported name is taken out of the caller's package for nothing",
		uuidFamily.unreferenced())
	require.Equal(t,
		"emits uuid_age.go, which is named like a driver bridge and is not among the UUID family's bridges in carrierFamilies. If it is a bridge, list it there, so that it is left out of the reference scan and the functions it declares count as naming a carrier. If it is a query file, do not: a backend has stopped ending query files in .cypher.go, which is what isUnlistedBridge tells one from a bridge by",
		uuidFamily.unlistedBridge("uuid_age.go"))
	runCarrierEmissionRows(t, uuidFamily)
}

// carrierEmissionRow is one synthetic package and what readCarrierEmission
// and breach must say of it.
type carrierEmissionRow struct {
	name string
	// target names the directory the row's package is written to, for
	// the rows that turn on which target it is. Empty means the temp
	// directory itself, whose random name matches no target.
	target string
	files  map[string]string
	// wantRef names the file the first reference is read in, at line 3
	// of it, which is where each source below spells its name. Empty
	// means the package references no carrier.
	wantRef      string
	wantCarriers bool
	wantBridges  []string
	// wantBreach may hold one %s, filled with the reference.
	wantBreach string
}

// carrierEmissionRows spells the rows for one family, from its first
// carrier, that carrier's to<Carrier> conversion and its first bridge
// file.
//
// The sources are parsed and never compiled, so a carrier is declared as
// an empty struct whatever the generator declares it as.
func carrierEmissionRows(family carrierFamily) []carrierEmissionRow {
	carrier := family.carriers[0]
	convert := "to" + carrier
	bridge := family.bridges[0]
	stem := strings.TrimSuffix(family.file, ".go")
	unlisted := stem + "_age.go"
	// What a query source named temporal_x would emit from a backend that
	// ended query files in _query.go and not in .cypher.go.
	drifted := stem + "_x_query.go"
	// The listed bridge's whole stem, so that a rule matching on
	// temporal_neo4j*.go fails the query-file rows as the shape rule does.
	queryFile := strings.TrimSuffix(bridge, ".go") + ".cypher.go"

	namesCarrier := "package p\n\ntype Row struct{ At " + carrier + " }\n"
	namesQualified := "package p\n\ntype Row struct{ At other." + carrier + " }\n"
	const namesNothing = "package p\n\ntype Row struct{ ID string }\n"
	declaresCarriers := "package p\n\ntype " + carrier + " struct{}\n"
	bridgesCarriers := "package p\n\nfunc " + convert + "(v any) " + carrier + " { return " + carrier + "{} }\n"
	callsBridge := "package p\n\nfunc decode(v any) any { return " + convert + "(v) }\n"
	const callsElsewhere = "package p\n\nfunc decode(v any) any { return toInstant(v) }\n"
	const declaresElsewhere = "package p\n\nfunc toInstant(v any) any { return v }\n"

	const noBridge = "emits the carrier declarations with no driver bridge beside them, so nothing converts what the driver hands over; a bridge that is a file of its own is read by name from carrierFamilies"

	rows := []carrierEmissionRow{
		{
			name: "neo4j bridge",
			files: map[string]string{
				"models.go": namesCarrier,
				family.file: declaresCarriers,
				bridge:      bridgesCarriers,
			},
			wantRef: "models.go", wantCarriers: true, wantBridges: []string{bridge},
		},
		{
			// The exclusion: a bridge names the carriers it converts, so a
			// scan that read it would report the trigger satisfied by its
			// own presence and the do-not-emit half would never fire. Here
			// it does fire, which is what says the bridge was excluded.
			name: "a bridge does not satisfy the trigger itself",
			files: map[string]string{
				"models.go": namesNothing,
				family.file: declaresCarriers,
				bridge:      bridgesCarriers,
			},
			wantRef: "", wantCarriers: true, wantBridges: []string{bridge},
			wantBreach: family.unreferenced(),
		},
		{
			// A bridge the family does not list is refused by name, ahead
			// of the bridge arm it would also breach here. This row, the
			// next, and the in-place one further down are what send a
			// backend's new or renamed bridge file to the table.
			name: "a bridge file no backend is listed as emitting",
			files: map[string]string{
				"models.go": namesCarrier,
				family.file: declaresCarriers,
				unlisted:    bridgesCarriers,
			},
			wantRef: "models.go", wantCarriers: true, wantBridges: nil,
			wantBreach: family.unlistedBridge(unlisted),
		},
		{
			// The same file in a package that names no carrier elsewhere.
			// It is scanned, being no bridge, and is itself the reference.
			name: "an unlisted bridge file in a package that names no carrier",
			files: map[string]string{
				"models.go": namesNothing,
				family.file: declaresCarriers,
				unlisted:    bridgesCarriers,
			},
			wantRef: unlisted, wantCarriers: true, wantBridges: nil,
			wantBreach: family.unlistedBridge(unlisted),
		},
		{
			// A decode-only closed union on neo4j: the package spells the
			// bridge's function and never a carrier's type, and owes the
			// carrier file for that function's result (bd gqlc-o8p3).
			name: "a bridge function called with no carrier type named",
			files: map[string]string{
				"models.go": callsBridge,
				family.file: declaresCarriers,
				bridge:      bridgesCarriers,
			},
			wantRef: "models.go", wantCarriers: true, wantBridges: []string{bridge},
		},
		{
			// The control for the row above: the function names counted
			// are the ones a bridge file declares, not a spelling.
			name: "a call to a function no bridge declares",
			files: map[string]string{
				"models.go": callsElsewhere,
				family.file: declaresCarriers,
				bridge:      bridgesCarriers,
			},
			wantRef: "", wantCarriers: true, wantBridges: []string{bridge},
			wantBreach: family.unreferenced(),
		},
		{
			// The Sel of a qualified name is another package's. For
			// uuid.go that package is the standard library's: uuid.UUID
			// spelled in full names no alias, and a package that spells
			// it so has no use for uuid.go.
			name: "a qualified name is not the carrier",
			files: map[string]string{
				"models.go": namesQualified,
				family.file: declaresCarriers,
				bridge:      bridgesCarriers,
			},
			wantRef: "", wantCarriers: true, wantBridges: []string{bridge},
			wantBreach: family.unreferenced(),
		},
		{
			// A query source named temporal_neo4j.cypher emits
			// temporal_neo4j.cypher.go, which has a bridge's prefix and is
			// a query file, which isUnlistedBridge must not refuse either.
			// Here it is the one file naming a carrier, so
			// reading it as a bridge leaves it out of the scan and the
			// do-not-emit half fires on a package that needs the carrier
			// file (bd gqlc-npmf).
			name: "a query file named like a bridge is scanned for references",
			files: map[string]string{
				"models.go": namesNothing,
				family.file: declaresCarriers,
				bridge:      bridgesCarriers,
				queryFile:   namesCarrier,
			},
			wantRef: queryFile, wantCarriers: true, wantBridges: []string{bridge},
		},
		{
			// The other effect of the same misreading: toInstant is
			// declared by a query file, so a call to it names no carrier
			// and the do-not-emit half must still fire. Read as a bridge,
			// the query file lends its function names to the trigger and
			// this package passes.
			name: "a function a query file named like a bridge declares is not a bridge function",
			files: map[string]string{
				"models.go": callsElsewhere,
				family.file: declaresCarriers,
				bridge:      bridgesCarriers,
				queryFile:   declaresElsewhere,
			},
			wantRef: "", wantCarriers: true, wantBridges: []string{bridge},
			wantBreach: family.unreferenced(),
		},
		{
			// The suffix drifting: the file is an ordinary query file and
			// this package is a correct one, and it is refused by name
			// all the same, because nothing else here would say that
			// isUnlistedBridge's reading of a query file had gone stale.
			name: "a query file named like a bridge from a backend that dropped the query suffix",
			files: map[string]string{
				"models.go": namesNothing,
				family.file: declaresCarriers,
				bridge:      bridgesCarriers,
				drifted:     namesCarrier,
			},
			wantRef: drifted, wantCarriers: true, wantBridges: []string{bridge},
			wantBreach: family.unlistedBridge(drifted),
		},
		{
			name: "carriers with no bridge beside them",
			files: map[string]string{
				"models.go": namesCarrier,
				family.file: declaresCarriers,
			},
			wantRef: "models.go", wantCarriers: true, wantBridges: nil,
			wantBreach: noBridge,
		},
		{
			name: "a carrier named with nothing declaring it",
			files: map[string]string{
				"models.go": namesCarrier,
				bridge:      bridgesCarriers,
			},
			wantRef: "models.go", wantBridges: []string{bridge},
			wantBreach: family.undeclared("%s"),
		},
		{
			name:  "no carrier at all",
			files: map[string]string{"models.go": namesNothing},
		},
		{
			// AGE's bridge is not a file of its own, so the file rule
			// alone reads this package as carriers with nothing beside
			// them. This is the shape every AGE golden bearing a temporal
			// width actually has (gqlc-mv3r), and a UUID one: its models.go
			// names UUID in a struct field or in agtypeUUID's result.
			name:   "a target that bridges in place",
			target: "apache-age-pgx-v5",
			files: map[string]string{
				"models.go": namesCarrier,
				family.file: declaresCarriers,
			},
			wantRef: "models.go", wantCarriers: true, wantBridges: []string{"models.go"},
		},
		{
			// The unlisted-bridge refusal on the target where the bridge
			// arm cannot make it: models.go names a carrier, so the
			// in-place bridge is satisfied and this package held every
			// other arm. Planted beside temporal.go in all 17
			// apache-age-pgx-v5 goldens that carry it, an unlisted
			// temporal_age.go passed the sweep (review of PR #2948).
			name:   "an unlisted bridge file on a target that bridges in place",
			target: "apache-age-pgx-v5",
			files: map[string]string{
				"models.go": namesCarrier,
				family.file: declaresCarriers,
				unlisted:    bridgesCarriers,
			},
			wantRef: "models.go", wantCarriers: true, wantBridges: []string{"models.go"},
			wantBreach: family.unlistedBridge(unlisted),
		},
		{
			// The in-place bridge is not free: it counts only when the
			// named file references a carrier. Here models.go does not,
			// so the do-not-emit half still fires against the same target.
			name:   "a target that bridges in place, in a package that names no carrier",
			target: "apache-age-pgx-v5",
			files: map[string]string{
				"models.go": namesNothing,
				family.file: declaresCarriers,
			},
			wantRef: "", wantCarriers: true, wantBridges: nil,
			wantBreach: family.unreferenced(),
		},
	}

	// The bridge lists are per family. temporal_neo4j.go beside uuid.go
	// converts no UUID, and the reverse; a package can hold both pairs,
	// so one family's bridge standing in for another's would pass a
	// package that emitted three of the four files.
	for _, other := range carrierFamilies {
		if other.name == family.name {
			continue
		}
		rows = append(rows, carrierEmissionRow{
			name: "the " + other.name + " family's bridge is not this family's",
			files: map[string]string{
				"models.go":      namesCarrier,
				family.file:      declaresCarriers,
				other.bridges[0]: namesNothing,
			},
			wantRef: "models.go", wantCarriers: true, wantBridges: nil,
			wantBreach: noBridge,
		})
	}
	return rows
}

func runCarrierEmissionRows(t *testing.T, family carrierFamily) {
	t.Helper()

	for _, row := range carrierEmissionRows(family) {
		t.Run(row.name, func(t *testing.T) {
			dir := t.TempDir()
			if row.target != "" {
				dir = filepath.Join(dir, row.target)
				require.NoError(t, os.Mkdir(dir, 0o755))
			}
			for base, contents := range row.files {
				require.NoError(t, os.WriteFile(filepath.Join(dir, base), []byte(contents), 0o644))
			}

			emission, err := readCarrierEmission(dir, family)
			require.NoError(t, err)

			reference := ""
			if row.wantRef != "" {
				reference = filepath.Join(dir, row.wantRef) + ":3"
			}
			require.Equal(t, reference, emission.referencedBy)
			require.Equal(t, row.wantCarriers, emission.carriers)
			require.Equal(t, row.wantBridges, emission.bridges)

			wantBreach := row.wantBreach
			if strings.Contains(wantBreach, "%s") {
				wantBreach = fmt.Sprintf(wantBreach, reference)
			}
			require.Equal(t, wantBreach, emission.breach())
		})
	}
}
