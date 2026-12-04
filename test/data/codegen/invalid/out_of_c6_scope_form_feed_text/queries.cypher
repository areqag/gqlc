// The emission carries a query's text through a Go raw string literal. A form
// feed survives the literal, but go/format is not a fixpoint on a raw literal
// holding two in a row: the formatting pass codegen runs glues the next doc
// comment onto the const line, and a second pass moves it back, so the
// generated file is not gofmt-clean (bd gqlc-jjot2.41, found by the nightly
// FuzzGenerate). Prepare refuses any form feed in the text.
//
// The form feeds stand between two tokens, where the openCypher lexer reads
// them as whitespace, so the query parses and resolves and only the Go
// emission is at fault.

// name: People :many
MATCH(p:Person) RETURN p.id AS id
