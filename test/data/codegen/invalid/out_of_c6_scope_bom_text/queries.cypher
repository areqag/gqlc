// The emission carries a query's text through a Go raw string literal, and Go
// source may hold a byte order mark (U+FEFF) only as its first character, so
// the generated file does not parse (bd gqlc-jjot2.41). Loud rather than
// silent, on the NUL fixture's argument: the refusal buys the diagnostic.
//
// The mark sits inside a Cypher string literal, where it is a value the
// server accepts, so the query parses and resolves and only the Go emission
// cannot carry it.

// name: PeopleNotTagged :many
MATCH (p:Person) WHERE toString(p.id) <> 'ta﻿g' RETURN p.id AS id
