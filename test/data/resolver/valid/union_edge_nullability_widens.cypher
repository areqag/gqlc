MATCH (:Person)-[r:KNOWS]->(:Person) RETURN r AS x
UNION
OPTIONAL MATCH (:Person)-[r:KNOWS]->(:Person) RETURN r AS x
