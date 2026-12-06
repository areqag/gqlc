package gql_test

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	isoparser "github.com/chibidi-io/gqlc/internal/gql/parser"
	"github.com/chibidi-io/gqlc/internal/schema"
	"github.com/chibidi-io/gqlc/internal/schema/gql"
)

// Helpers for running the suite on either pipeline (pipeline.go): `go test`
// runs it on the ANTLR one, and GQLC_GQL_PARSER=iso on the hand-written ISO
// parser. They go at cutover (bd gqlc-ie2fj.4) with the ANTLR pipeline:
// antlrOnly tests are deleted with what they pin, and skipPending and the
// isoWant overrides are dropped once nothing reaches them.

// antlrOnly skips a test that pins the ANTLR pipeline itself, its pre-scans,
// its prediction cache or its error wording, when the suite runs on the ISO
// parser. why names what it pins.
func antlrOnly(t *testing.T, why string) {
	t.Helper()
	if gql.UseISO {
		t.Skipf("pins the ANTLR pipeline (%s), which the cutover deletes", why)
	}
}

// skipPending skips a test whose input reaches an ISO production the parser
// has not written yet: that is the parser growing, not a result to check
// (TestPipelinesAgree logs the same inputs as pending).
func skipPending(t *testing.T, err error) {
	t.Helper()
	var unimpl isoparser.ErrUnimplemented
	if errors.As(err, &unimpl) {
		t.Skipf("pending: the ISO parser does not parse this input yet: %v", err)
	}
}

// skipDivergence skips a test whose input is a known divergence of a parser
// question still open (knownDivergences names the bead), on the ISO parser.
func skipDivergence(t *testing.T, bead string) {
	t.Helper()
	if gql.UseISO {
		t.Skipf("known divergence, open parser question %s", bead)
	}
}

// errSyntax stands for "a syntax error" where a test names the error it wants.
var errSyntax = errors.New("a syntax error")

// requireOutcome checks err against want, where errSyntax wants a syntax
// error and any other error is matched with errors.Is.
func requireOutcome(t *testing.T, err, want error) {
	t.Helper()
	if errors.Is(want, errSyntax) {
		if err == nil || !isSyntaxError(err) {
			t.Fatalf("got %v, want a syntax error", err)
		}
		return
	}
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

// isoWant is want on the ANTLR pipeline and iso on the ISO parser: the
// expectation of an input where the two differ by a recorded divergence.
func isoWant(want, iso error) error {
	if gql.UseISO {
		return iso
	}
	return want
}

// requireDivergence checks an input with a knownDivergences row on the ISO
// parser: a parser question still open is skipped, and an ANTLR defect must
// give the ISO outcome the row records, the one the cutover keeps.
func requireDivergence(t *testing.T, row divergence, got schema.Schema, err error) {
	t.Helper()
	if row.bead != cutoverBead && row.bead != utf8Bead {
		skipDivergence(t, row.bead)
	}
	require.Equal(t, row.iso, classify(got, err).class, "%s: %s", row.bead, row.reason)
}

// skipOneLevelClimb skips, on the ISO parser, a catalogue that spells a
// one-level climb as ../s/gt, which the parser refuses pending
// relativePathBead.
func skipOneLevelClimb(t *testing.T, fsys fstest.MapFS) {
	t.Helper()
	for _, f := range fsys {
		if i := strings.Index(string(f.Data), "COPY OF ../"); i >= 0 && !strings.HasPrefix(string(f.Data[i+len("COPY OF ../"):]), "../") {
			skipDivergence(t, relativePathBead)
		}
	}
}
