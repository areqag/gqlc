MATCH (a:Person) RETURN a.name AS x
UNION
MATCH (a:Person) RETURN a.nickname AS x
UNION
MATCH (a:Person) RETURN a.name AS x
