package parser_test

import (
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/chibidi-io/gqlc/internal/fuzzkit"
	"github.com/chibidi-io/gqlc/internal/gql/parser"
)

// linearShapes are programs that parse to the end at any size, so that what is
// timed is a whole parse and not an early stop: each is checked to succeed at
// every size it is timed at. They are built from productions that have landed;
// shapes through areas still open stop at a stub and would time nothing.
var linearShapes = []blowUp{
	{"", "node types", run("CREATE GRAPH TYPE g {(:A {p INT})", ", (:A {p INT, q LIST<STRING>, r ANY<INT | STRING>, s RECORD {t DATE}})", "}")},
	{"", "property types", run("CREATE GRAPH TYPE g {(:A {p INT", ", p ARRAY<LIST<INT>>[3]", "})}")},
	{"", "inserted path", run("INSERT (a)", "-[e :R]->(b :B)<-[f]-(c)", "")},
	{"", "inserted patterns", run("INSERT (a)", ", (b :B)", "")},
	{"", "absolute paths", run("SESSION SET SCHEMA /a/b", " SESSION SET SCHEMA /a/b/c/d/e/f/g/h", "")},
	{"", "line comments", run("", "// a comment\n", "INSERT (a)")},
	{"", "bracketed comment", run("/*", " x", " */ INSERT (a)")},
	{"", "delimited identifiers", run("INSERT (a)", ", (:`a long delimited label`)", "")},
}

// linearSizes are the sizes the linearity test parses each shape at, and the
// benchmark too, which adds fuzzkit.MaxInput, the cap a fuzz target examines.
var linearSizes = []int{8 << 10, 32 << 10, 128 << 10}

// timingEnv opts in to TestParseTimeIsLinear's wall-clock assertion.
const timingEnv = "GQLC_PARSER_TIMING"

// TestParseAllocationIsLinear holds ParseProgram to memory linear in its input
// (ADR 0052, Testing 6): over the 16-fold range of linearSizes, the bytes one
// parse allocates may grow at most allocGrowthSlop times 16-fold. Allocation
// does not depend on the machine, so this runs in every `go test`, where
// TestParseTimeIsLinear's clock does not. Measured 2026-12-06 at e6609995, the
// shapes grew 13.5- to 18.0-fold.
func TestParseAllocationIsLinear(t *testing.T) {
	const allocGrowthSlop = 1.5
	growth := float64(linearSizes[len(linearSizes)-1]) / float64(linearSizes[0])
	for _, s := range linearShapes {
		t.Run(s.name, func(t *testing.T) {
			var allocs []uint64
			for _, n := range linearSizes {
				src := []byte(s.src(n))
				o := parse(string(src))
				if o.err != nil {
					t.Fatalf("at %d bytes the shape does not parse, so it measures an early stop: %v", len(src), o.err)
				}
				allocs = append(allocs, o.alloc)
			}
			if r := float64(allocs[len(allocs)-1]) / float64(allocs[0]); r > growth*allocGrowthSlop {
				t.Errorf("allocation grew %.1f-fold over a %.0f-fold growth in size (%v), past %.0f-fold",
					r, growth, allocs, growth*allocGrowthSlop)
			}
		})
	}
}

// TestParseTimeIsLinear holds ParseProgram to time linear in its input (ADR
// 0052, Testing 6). Each size is four times the last, and over each step the
// fastest of several parses may grow at most stepGrowth-fold, linear growth
// being 4-fold plus noise and quadratic 16-fold; over the whole 16-fold range
// at most totalGrowth-fold, linear being 16 and quadratic 256. Each round
// parses every size once, so a burst of load lands on all sizes rather than on
// one size's block of repeats.
//
// It is a wall-clock assertion, so it runs only when GQLC_PARSER_TIMING=1 is
// set: in the required test job, run beside every other package, the earlier
// version of this test that timed each size's repeats back to back failed 3 of
// 8 runs at GOMAXPROCS=2 (review of PR #3257). Measured 2026-12-06 on a shared
// 16-CPU host under load (~40), the shapes grew 3.8- to 5.4-fold a step and
// 14- to 23-fold over the range. A planted quadratic that rescans 1/64 of the
// input read so far at every token grew 51- to 87-fold over the range, red on
// four shapes of eight; one with a smaller constant passes at these sizes, and
// the fuzz target's 2 s limit at 256 KiB is the backstop for it.
func TestParseTimeIsLinear(t *testing.T) {
	if os.Getenv(timingEnv) != "1" {
		t.Skipf("a wall-clock assertion: set %s=1 to run it", timingEnv)
	}
	const (
		rounds      = 7
		stepGrowth  = 10
		totalGrowth = 48
	)
	for _, s := range linearShapes {
		t.Run(s.name, func(t *testing.T) {
			srcs := make([][]byte, len(linearSizes))
			times := make([]time.Duration, len(linearSizes))
			for i, n := range linearSizes {
				srcs[i] = []byte(s.src(n))
				if _, err := parser.ParseProgram(srcs[i]); err != nil {
					t.Fatalf("at %d bytes the shape does not parse, so it times an early stop: %v", len(srcs[i]), err)
				}
				times[i] = time.Duration(1<<63 - 1)
			}
			for range rounds {
				for i, src := range srcs {
					start := time.Now()
					_, parseSink = parser.ParseProgram(src)
					times[i] = min(times[i], time.Since(start))
				}
			}
			t.Logf("sizes %v: fastest %v", linearSizes, times)
			for i := 1; i < len(times); i++ {
				r := float64(times[i]) / float64(max(times[i-1], time.Microsecond))
				if r > stepGrowth {
					t.Errorf("parse time grew %.1f-fold from %d to %d bytes (%v), past the %d-fold linear bound",
						r, linearSizes[i-1], linearSizes[i], times, stepGrowth)
				}
			}
			growth := float64(linearSizes[len(linearSizes)-1]) / float64(linearSizes[0])
			if r := float64(times[len(times)-1]) / float64(max(times[0], time.Microsecond)); r > totalGrowth {
				t.Errorf("parse time grew %.0f-fold over a %.0f-fold growth in size (%v), past the %d-fold linear bound",
					r, growth, times, totalGrowth)
			}
		})
	}
}

// parseSink keeps a timed parse's error, which the caller has checked already
// or, in the benchmark, does not care about, from being called unused.
var parseSink error

// BenchmarkParseProgram parses each linear shape and each blow-up row at
// every size. With b.SetBytes, a linear parser shows one MB/s across sizes.
func BenchmarkParseProgram(b *testing.B) {
	for _, s := range slices.Concat(linearShapes, blowUps) {
		for _, n := range append(slices.Clone(linearSizes), fuzzkit.MaxInput) {
			src := []byte(s.src(n))
			name := s.name
			if s.bead != "" {
				name = s.bead + "/" + name
			}
			b.Run(fmt.Sprintf("%s/%dKiB", name, n>>10), func(b *testing.B) {
				b.SetBytes(int64(len(src)))
				b.ReportAllocs()
				for b.Loop() {
					_, parseSink = parser.ParseProgram(src)
				}
			})
		}
	}
}
