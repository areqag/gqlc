package neo4j

import (
	"github.com/chibidi-io/gqlc/internal/codegen"
	"github.com/chibidi-io/gqlc/internal/queryfile"
)

// generate is the pure emission kernel. Determinism per §2.3: input
// slices are walked in their author-defined order; the output slice is
// sorted by Path before return. First-error short-circuit: (nil, err)
// on failure.
func generate(in codegen.Input, target driverTarget, packageName string) ([]codegen.File, error) {
	prepared, err := codegen.Prepare(in, target.types(), packageName)
	if err != nil {
		return nil, refuse(err, target)
	}

	pkg := prepared.Package
	hasOne, hasIter := batchCardinalities(prepared.Queries)

	// One walk answers both conversion kinds, so models.go's record
	// helpers and temporal_neo4j.go's carrier bridges are gated off the
	// same reading of the batch (see conversionUses).
	neutralUse, recordUse, unionUse, timestampUse := conversionUses(prepared, target.types())

	files := []codegen.File{
		{Path: "db.go", Contents: renderDB(pkg, hasOne, hasIter, target)},
		{Path: "querier.go", Contents: renderQuerier(pkg, prepared.Queries, target)},
		{Path: "models.go", Contents: renderModels(pkg, prepared.Entities, prepared.Queries, target)},
	}

	// The declared records' carriers and helpers, in their own file for
	// the reason the temporal bridge has one: they are emitted only when
	// the batch reaches a record, and a batch can reach one through a
	// query parameter alone — which models.go, whose whole body is gated
	// on the schema declaring an entity, would emit nothing for.
	// Both encoding sets read the decoded entities alone: an entity's
	// record or union property is converted only inside its decode
	// helper, which is emitted for those alone (bd gqlc-m1dk).
	decoded := codegen.DecodedEntities(prepared)
	if encodings := codegen.RecordEncodings(decoded, prepared.Queries); len(encodings) > 0 {
		files = append(files, codegen.File{
			Path:     "record_neo4j.go",
			Contents: renderRecordHelpers(pkg, encodings, recordUse, target),
		})
	}

	// The closed unions' validation and dispatch helpers, in their own
	// file for the reason the records have one: they are emitted only
	// when the batch reaches a union, and a batch can reach one through a
	// query parameter alone — which models.go, whose whole body is gated
	// on the schema declaring an entity, would emit nothing for.
	if encodings := codegen.UnionEncodings(decoded, prepared.Queries); len(encodings) > 0 {
		files = append(files, codegen.File{
			Path:     "union_neo4j.go",
			Contents: renderUnionHelpers(pkg, encodings, unionUse, target),
		})
	}

	// The neutral temporal carriers and their driver bridge, emitted as
	// a pair and only when the package names a carrier — on the prepared
	// surface, or in a union helper's member arms above, which the
	// surface spells `any` (ADR 0033). temporal.go is byte-identical
	// across every target; temporal_neo4j.go is this backend's, and
	// holds every dbtype mention the carriers displaced off the public
	// surface.
	if codegen.ReferencesTemporalCarrier(prepared, target.types().Property) {
		files = append(files,
			codegen.File{Path: "temporal.go", Contents: codegen.RenderTemporal(pkg)},
			codegen.File{Path: "temporal_neo4j.go", Contents: renderTemporalConversions(pkg, neutralUse, target)},
		)
	}

	// The UUID carrier and its conversions, triggered separately from
	// the temporal pair above: uuid.go is byte-identical across every
	// target, and uuid_neo4j.go is this backend's — the string form a
	// UUID takes on its wire, which names no driver type (ADR 0047).
	if codegen.ReferencesUUIDCarrier(prepared, target.types().Property) {
		files = append(files,
			codegen.File{Path: "uuid.go", Contents: codegen.RenderUUID(pkg)},
			codegen.File{Path: "uuid_neo4j.go", Contents: renderUUIDConversions(pkg, neutralUse)},
		)
	}

	// VECTOR's bridge to dbtype.Vector[T] (ADR 0051). Only neo4j-go-v6
	// reaches here with a vector: v5's type table refuses the width, so
	// Prepare refuses the batch first.
	if use := vectorUses(prepared); use.used() {
		files = append(files, codegen.File{
			Path:     "vector_neo4j.go",
			Contents: renderVectorConversions(pkg, use, target),
		})
	}

	// TIMESTAMP's encode helpers (bd gqlc-m3ax), gated on a parameter
	// binding one. Every other helper calls fromTimestamp, so the two bits
	// that mark it answer for the file. An ANY parameter marks them too,
	// for fromAnyValue, whose arms name only the neutral carriers this
	// package declares (bd gqlc-nvb4).
	if timestampUse.encode || timestampUse.encodePtr {
		files = append(files, codegen.File{
			Path:     "timestamp_neo4j.go",
			Contents: renderTimestampConversions(pkg, timestampUse, declaredNeutralCarriers(prepared, target)),
		})
	}

	// Per-source `<name>.cypher.go` file emission — grouped by
	// SourceFile basename in first-appearance order (§5.5). Basename
	// stripped of extension.
	for _, group := range groupBySource(prepared.Queries) {
		needDbtype, needTime, needFmt, needIter := groupImports(group.queries)
		files = append(files, codegen.File{
			Path:     group.filename,
			Contents: renderCypherFile(pkg, group.queries, needDbtype, needTime, needFmt, needIter, target),
		})
	}

	return codegen.Finalise(files)
}

// batchCardinalities reports whether the batch holds at least one :one
// query and at least one :iter query. hasOne gates renderDB's :one
// sentinels; hasIter gates its streaming seam. Both are "does the batch
// hold at least one", and neither can break early now that two answers
// come out of the walk.
func batchCardinalities(queries []codegen.Query) (hasOne, hasIter bool) {
	for _, p := range queries {
		switch p.Cardinality {
		case queryfile.CardinalityOne:
			hasOne = true
		case queryfile.CardinalityIter:
			hasIter = true
		case queryfile.CardinalityMany, queryfile.CardinalityExec:
		}
	}
	return hasOne, hasIter
}

// declaredNeutralCarriers names the neutral carriers this package
// declares, on the same tests that emit temporal.go and uuid.go.
func declaredNeutralCarriers(prepared codegen.Prepared, target driverTarget) []string {
	var out []string
	if codegen.ReferencesTemporalCarrier(prepared, target.types().Property) {
		out = append(out, codegen.TemporalCarriers...)
	}
	if codegen.ReferencesUUIDCarrier(prepared, target.types().Property) {
		out = append(out, codegen.UUIDCarrier)
	}
	return out
}
