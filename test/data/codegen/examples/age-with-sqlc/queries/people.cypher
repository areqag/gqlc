// name: CreatePerson :exec
CREATE (p:Person {id: $id, name: $name})

// name: GetPersonName :one
MATCH (p:Person) WHERE p.id = $id RETURN p.name AS name
