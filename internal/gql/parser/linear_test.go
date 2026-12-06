package parser_test

import (
	"fmt"
	"runtime"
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

// TestParseTimeIsLinear holds ParseProgram to time and memory linear in its
// input (ADR 0052, Testing 6). Each size is four times the last, and over each
// step the fastest of several parses may grow at most stepGrowth-fold: linear
// growth is 4-fold plus noise, quadratic 16-fold; and over the whole 16-fold
// range at most totalGrowth-fold, linear being 16 and quadratic 256. Measured
// 2026-12-06 at d840b71f on a shared host under load, the linear shapes grew
// 3.8- to 5.4-fold a step and 14- to 23-fold over the range, the extra being
// garbage collection at the larger heap. A planted quadratic that rescans 1/64
// of the input read so far at every token grew 9- to 11-fold over the last step
// and 51- to 87-fold over the range, red on four shapes of eight, so the range
// bound is what catches a quadratic with a small constant. One with a smaller
// constant still passes at these sizes; the fuzz target's 2 s limit at 256 KiB
// is the backstop for it.
// Allocation, which does not depend on the machine, is held to 1.5 times
// linear over the range. Under -short it is skipped: it parses several
// megabytes.
func TestParseTimeIsLinear(t *testing.T) {
	if testing.Short() {
		t.Skip("parses several megabytes")
	}
	const (
		repeats         = 5
		stepGrowth      = 10
		totalGrowth     = 48
		allocGrowthSlop = 1.5
	)
	for _, s := range linearShapes {
		t.Run(s.name, func(t *testing.T) {
			var times []time.Duration
			var allocs []uint64
			for _, n := range linearSizes {
				src := []byte(s.src(n))
				if _, err := parser.ParseProgram(src); err != nil {
					t.Fatalf("at %d bytes the shape does not parse, so it times an early stop: %v", len(src), err)
				}
				best, alloc := fastest(src, repeats)
				times = append(times, best)
				allocs = append(allocs, alloc)
				t.Logf("%7d bytes: %v, %d bytes allocated", len(src), best, alloc)
			}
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
			if r := float64(allocs[len(allocs)-1]) / float64(allocs[0]); r > growth*allocGrowthSlop {
				t.Errorf("allocation grew %.1f-fold over a %.0f-fold growth in size (%v), past %.0f-fold",
					r, growth, allocs, growth*allocGrowthSlop)
			}
		})
	}
}

// parseSink keeps a timed parse's error, which the caller has checked already
// or, in the benchmark, does not care about, from being called unused.
var parseSink error

// fastest parses src repeats times and returns the shortest time and the bytes
// allocated by the last parse.
func fastest(src []byte, repeats int) (time.Duration, uint64) {
	best := time.Duration(1<<63 - 1)
	var alloc uint64
	for range repeats {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()
		_, parseSink = parser.ParseProgram(src)
		best = min(best, time.Since(start))
		runtime.ReadMemStats(&after)
		alloc = after.TotalAlloc - before.TotalAlloc
	}
	return best, alloc
}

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
