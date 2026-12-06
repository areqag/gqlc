package parser_test

import (
	"os"
	"path/filepath"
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
		paths, _ := filepath.Glob(g)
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

// FuzzPrintRoundTrip holds every input that parses to the property, seeded as
// FuzzParseProgram is. An input that does not parse is skipped:
// FuzzParseProgram holds those to their own properties.
func FuzzPrintRoundTrip(f *testing.F) {
	fuzzkit.SeedFiles(f, gqlSeedGlobs...)
	seedCorpora(f, committedCorpora...)
	f.Fuzz(func(t *testing.T, src string) {
		fuzzkit.Skip(t, []byte(src))
		prog, err := parser.ParseProgram([]byte(src))
		if err != nil {
			return
		}
		if problem := parser.ProgramRoundTripProblem(prog); problem != "" {
			t.Fatalf("print, re-parse, compare: %s", problem)
		}
	})
}
