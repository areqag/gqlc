package gql

// Opens the property-type spellings and the label-set key derivation to the
// external test package. The whole suite moved to package gql_test to get
// inside govulncheck's call graph, which discards the in-package test variant
// and everything only it imports (bd gqlc-m5rc).
//
// This file imports nothing, and that is load-bearing rather than incidental:
// `vuln-root-residual` measures a package's blindness from the imports of its
// in-package test files, so a single third-party import here would return
// internal/schema/gql to the blind set and undo the conversion.

const (
	MaxPathRun      = maxPathRun
	MaxNestingDepth = maxNestingDepth
)

var (
	CanonicalSpelling     = canonicalSpelling
	LabelSets             = labelSets
	OpeningWord           = openingWord
	TruncateParenthetical = truncateParenthetical
	TypeSpellings         = typeSpellings
)
