package gql

import (
	"io"

	"github.com/chibidi-io/gqlc/internal/schema"
)

type parser struct{}

// New returns the GQL schema parser: internal/gql/parser reads the source into
// an ISO syntax tree, and lower.go walks that tree into a schema (ADR 0052).
func New() schema.Parser {
	return parser{}
}

// maxNestingDepth is the bracket depth past which a schema file is refused
// (ErrNestingTooDeep), given to the ISO parser as its MaxDepth. It is the bound
// the ANTLR pipeline enforced with a pre-scan before the cutover (bd
// gqlc-jjot2.31): measured 2026-11-04 at 5f74aed0, the deepest .gql file in the
// tree nested 5 deep.
const maxNestingDepth = 128

// maxPathRun is the most separators one dotted or slashed path may carry
// (ErrPathTooLong), given to the ISO parser as its MaxPathLength. Measured
// 2026-11-04 at b03688e5 over the 411 .gql files in the tree (fuzz corpora
// excluded), the longest path carries 5
// (corpus/17-references/copy_of_relative_up_twice.gql).
const maxPathRun = 32

// Parse reads one schema file with no catalogue behind it, so a COPY OF source
// is lowered and then refused: ErrCopyOfSource says the reference names a graph
// type this call cannot reach, which is literally true of an io.Reader. Load is
// the entry point that has somewhere to look (ADR 0034 §3.6).
func (parser) Parse(r io.Reader) (schema.Schema, error) {
	raw, err := parse(r)
	if err != nil {
		return schema.Schema{}, err
	}
	if raw.copyRef != nil {
		return schema.Schema{}, ErrCopyOfSource
	}
	return raw.resolve()
}
