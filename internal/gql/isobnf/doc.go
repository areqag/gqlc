// Package isobnf vendors the names of all 814 productions of ISO/IEC 39075's
// BNF artefact: the denominator of internal/gql/parser's production gate (ADR
// 0052 decision 2). It vendors names only, never the production bodies, the
// licence line internal/schema/gql/isobnf draws.
//
// internal/schema/gql/isobnf vendors the 200 of these reachable from
// graph-type DDL, which stay the schema consumer's parity subset. Both are
// derived from the same artefact, and productions_test.go holds that.
package isobnf
