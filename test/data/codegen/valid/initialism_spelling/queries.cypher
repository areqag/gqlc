// Every position the §4.2 mangle names a Go identifier from, each fed an
// initialism (bd gqlc-jzv4s): a node label (ApiKey → APIKey), an edge label
// (HAS_API_KEY → HasAPIKey), entity fields, Params fields, and Row fields
// from both column shapes — property access (k.userId → UserID) and a bare
// alias. ip4Addr and http2 put a digit after the initialism, which ST1003
// still upper-cases (IP4Addr, HTTP2), and id2fa and http2server put it inside
// a lower-case word, where ST1003 ends the word at the digit (ID2fa,
// HTTP2server); identity opens with one and is not one.
// Wire names — property keys, parameter keys, labels — keep the schema's
// spelling.

// name: KeysByUser :many
MATCH (k:ApiKey) WHERE k.userId = $userId RETURN k.id, k.userId, k.ip4Addr, k.identity, k

// name: KeyGrants :many
MATCH (a:ApiKey)-[g:HAS_API_KEY]->(b:ApiKey) RETURN g, g.grantId AS grant_id

// name: CreateKey :exec
CREATE (k:ApiKey {id: $id, userId: $userId, ip4Addr: $ip4Addr, http2: $http2, id2fa: $id2fa, http2server: $http2server, url_path: $url_path})
