package gql

import (
	"io"
	"io/fs"
	"os"

	"github.com/chibidi-io/gqlc/internal/grammar/nesting"
	"github.com/chibidi-io/gqlc/internal/schema"
)

// The pipeline switch of ADR 0052's parity phase (bd gqlc-ie2fj.3). Two
// pipelines read a schema file into a rawSchema: the ANTLR one (parseANTLR,
// listener.go), which is the default, and the hand-written ISO parser with its
// lowering (parseISO, lower.go). Setting the environment variable
// GQLC_GQL_PARSER to "iso" selects the second for every Parse and Load in the
// process, which is how the package's suite is run on it. The cutover, bd
// gqlc-ie2fj.4, deletes the switch and the ANTLR pipeline with it.
const pipelineEnv = "GQLC_GQL_PARSER"

// useISO is read once, at start-up: a process reads every file through one
// pipeline.
var useISO = os.Getenv(pipelineEnv) == "iso"

// maxNestingDepth is the bracket depth both pipelines refuse past
// (ErrNestingTooDeep): the ANTLR pre-scan's bound, given to the ISO parser as
// its MaxDepth.
const maxNestingDepth = nesting.MaxDepth

// parse reads one schema file into its unresolved schema through the selected
// pipeline, so that Parse and the Loader share one reading of a file and
// differ only in what they do with a reference.
func parse(r io.Reader) (rawSchema, error) {
	if useISO {
		return parseISO(r)
	}
	return parseANTLR(r)
}

// parseWith is Parse through the pipeline iso names rather than the selected
// one. Only the differential test calls it, through export_test.go.
func parseWith(iso bool, r io.Reader) (schema.Schema, error) {
	read := parseANTLR
	if iso {
		read = parseISO
	}
	raw, err := read(r)
	if err != nil {
		return schema.Schema{}, err
	}
	if raw.copyRef != nil {
		return schema.Schema{}, ErrCopyOfSource
	}
	return raw.resolve()
}

// newLoaderWith is NewLoader through the pipeline iso names.
func newLoaderWith(fsys fs.FS, iso bool) *Loader {
	l := NewLoader(fsys)
	if iso {
		l.parse = parseISO
	} else {
		l.parse = parseANTLR
	}
	return l
}
