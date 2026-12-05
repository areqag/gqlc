// gqlc-dvd1 / ruling-4w5 §6 row L1. A RENAMED entity carry. Master refused this
// at parse with `unbound variable: b`; post-swap it is admitted. $p was
// `unknown` until gqlc-jjot2.46 (2026-12-05), because a renamed carry exported
// no binding lanes; it now carries a's lanes as b, and $p types as b.title does.
MATCH (a:Post) WITH a AS b WHERE b.title = $p RETURN b
