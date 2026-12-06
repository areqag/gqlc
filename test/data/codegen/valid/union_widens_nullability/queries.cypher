// Branch 0 projects a NOT NULL name and branch 1 a nullable nickname under
// one column, so the UNION's column is nullable: the emitted field is a
// pointer, not branch 0's value (gqlc-jjot2.53).
// name: Names :many
MATCH (p:Person) RETURN p.name AS x
UNION
MATCH (p:Person) RETURN p.nickname AS x;

// The same for a whole node: branch 1's OPTIONAL MATCH makes it nullable.
// name: People :many
MATCH (p:Person) RETURN p AS x
UNION
OPTIONAL MATCH (p:Person) RETURN p AS x;
