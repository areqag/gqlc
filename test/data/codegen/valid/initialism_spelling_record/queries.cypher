// A record's fields go through the §4.2 mangle twice — once where the
// legality check reads them and once where the struct and its codec are
// emitted — so this fixture's golden pins the emitted spelling (cityId →
// CityID, zip_id → ZipID, uuid4 → UUID4) while the record keys keep the
// schema's (bd gqlc-jzv4s). AGE alone, because the two neo4j majors refuse to
// store a RECORD property.

// name: DwellingHomes :many
MATCH (d:Dwelling) RETURN d.home, d

// name: CreateDwelling :exec
CREATE (d:Dwelling {id: $id, home: $home})
