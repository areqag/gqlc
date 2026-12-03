package liverecipes

// Arm is the live half a live test runs in. Which containers a test needs is
// a property of its body — it calls into the neo4j driver, or into the AGE
// dialect — and the union guard in split.go cannot see it: moving a test from
// the half that has its container to the other half keeps the union of the
// two -run lists unchanged, and dropping it from its own half while the other
// half still claims it does too. Both stay green there, so the arm is
// declared per test here and the recipes are checked against it
// (bd gqlc-vh74).
type Arm string

const (
	// ArmNeo4j is the PR-blocking half, against one neo4j:5-community image.
	ArmNeo4j Arm = "neo4j"
	// ArmAGE is the other PR-blocking half, each test on its own AGE
	// container. PR-blocking since bd gqlc-ezwae; it was nightly-and-manual
	// before that, and the halves still differ on merge_group. Which events
	// each half runs on is declared in ArmTriggers rather than here.
	ArmAGE Arm = "age"
	// ArmAll is a test that runs in both halves, with a -skip carving out the
	// other half's subtests. TestLiveSmoke is one by design: the smoke battery
	// has a subtest per backend, and each half runs its own.
	ArmAll Arm = "all"
)

// The justfile recipes each arm is read from. The names are the join key
// between the workflows that reach them and the bodies liverecipes.Read
// attributes to CI, so a rename here has to follow the justfile and the
// workflow together.
const (
	// Neo4jRecipe is the neo4j half CI runs.
	Neo4jRecipe = "test-codegen-live-neo4j"
	// AgeRecipe is the AGE half CI runs.
	AgeRecipe = "test-codegen-live-age"
)

// LiveArms is every live test the codegen module declares and the half it
// runs in.
//
// Update rule: a new live test gets a new row here, no exceptions. The test
// beside this file fails on a declared test with no row, so adding the test
// without the row is red from the start; picking the arm means reading the
// test's body for which container it needs, because the name cannot serve —
// AGE-prefixed and backend-neutral tests sit in the neo4j half by design, and
// a naming rule would misfile them.
var LiveArms = map[string]Arm{
	"TestLiveSmoke":                                 ArmAll,
	"TestEveryBatteryIsTheDeclaredSize":             ArmNeo4j,
	"TestEveryBatteryIsNamedInScenarioTables":       ArmNeo4j,
	"TestTxMethodSet":                               ArmNeo4j,
	"TestNeo4jRefusesANestedListStoredProperty":     ArmNeo4j,
	"TestNeo4jRefusesAMapValuedStoredProperty":      ArmNeo4j,
	"TestNeo4jRefusesAUint64ParameterAboveMaxInt64": ArmNeo4j,
	// The UUID storage and round-trip measurement (bd gqlc-ybk2, ADR 0047).
	// Its own neo4j container, both driver majors against it. The AGE
	// half is TestAGEStoresAndRoundTripsAUUID below.
	"TestNeo4jStoresAndRoundTripsAUUID": ArmNeo4j,
	// The VECTOR storage and round-trip measurement (bd gqlc-do1, ADR
	// 0051), neo4j-go-v6 alone. It skips on the pinned image, which speaks
	// Bolt 5.8, without booting a container; it runs unedited once the pin
	// moves to a Bolt 6 line. No AGE half: AGE refuses the width.
	"TestNeo4jStoresAndRoundTripsAVector": ArmNeo4j,
	// A union whose member is a temporal list, stored and read back (bd
	// gqlc-oo5p), and a nullable-element TIMESTAMP list bound as a
	// top-level parameter (bd gqlc-gk6q). Its own neo4j container, both
	// driver majors against it. No AGE half: both fixtures are enrolled on
	// neo4j only.
	"TestNeo4jRoundTripsANullableElementTemporalList": ArmNeo4j,
	// The LIST<UNION<…>> storage measurement (bd gqlc-npus), beside the
	// nested-list and map-valued rows it is modelled on. Its own neo4j
	// container, no AGE half.
	"TestNeo4jRefusesAHeterogeneousArrayStoredProperty": ArmNeo4j,
	"TestAGERefusesAUint64ParameterAboveMaxInt64":       ArmNeo4j,
	// Needs no container either — it binds over a nil DBTX and the panic
	// IS the assertion — so it goes in the cheap half beside the uint64
	// row above rather than paying for an AGE image it never talks to.
	"TestAGERefusesAUnionParameterOutsideTheDeclaredMemberSet": ArmNeo4j,
	// The encode half of bd gqlc-3jhv, over a nil DBTX for the same
	// reason as the row above and in the same cheap half. Then the AGE
	// sentinels' match against pgx's (bd gqlc-w5del), read off the example
	// package with no container; its live half is
	// TestAGEServesARelationalAppOnTheSamePool.
	"TestAGEBindsANullElementInAUnionListParameter": ArmNeo4j,
	"TestAGESentinelsMatchPgxs":                     ArmNeo4j,
	"TestAGESessionInit":                            ArmAGE,
	"TestAGERefusesRelationshipTypeAlternation":     ArmAGE,
	"TestAGERefusesTheFunctionsItDoesNotDefine":     ArmAGE,
	"TestAGERefusesTheSpatialConstructor":           ArmAGE,
	"TestAGERefusesTheNamespaceItHasNoSchemaFor":    ArmAGE,
	"TestAGEOffsetSidecar":                          ArmAGE,
	"TestAGEZonedTime":                              ArmAGE,
	// The UUID storage and round-trip measurement on this store (bd
	// gqlc-ytf9, ADR 0047), the twin of TestNeo4jStoresAndRoundTripsAUUID.
	"TestAGEStoresAndRoundTripsAUUID":                           ArmAGE,
	"TestAGEStoresANestedListProperty":                          ArmAGE,
	"TestAGEStoresARecordProperty":                              ArmAGE,
	"TestAGEMatchesATemporalListParameter":                      ArmAGE,
	"TestNeo4jNeverHandsBackANullValuedProperty":                ArmNeo4j,
	"TestAGENeverHandsBackANullValuedProperty":                  ArmAGE,
	"TestAGEKeepsAnExplicitNullAtARecordFieldButNotAtAProperty": ArmAGE,
	"TestEveryAgtypeCaptureIsWitnessedOrDeclaredSynthetic":      ArmNeo4j,
	"TestAGEAgtypeCaptureMatchesTheServer":                      ArmAGE,
	"TestAGEAgtypeNullReachesPgxAsSQLNULL":                      ArmAGE,
	"TestNeo4jMinOverAnEmptyGroupIsNull":                        ArmNeo4j,
	"TestAGEMinOverAnEmptyGroupIsNull":                          ArmAGE,
	"TestAGERoundTripsANullElementInAUnionList":                 ArmAGE,
	// A list expression column of union and record elements (bd gqlc-k1dg).
	"TestAGEDecodesAListExpressionElementByItsWidth": ArmAGE,
	// A bare column the resolver types as unknown (bd gqlc-2omj).
	"TestAGEServesAnUnknownColumnAsAny": ArmAGE,
	// Relational SQL and generated queries on one pool and one pgx.Tx (bd gqlc-22cf5).
	"TestAGEServesARelationalAppOnTheSamePool": ArmAGE,
	// A null through a bare unknown or literal-null column (bd gqlc-14u0l, gqlc-gem1p).
	"TestNeo4jPassesANullAnyColumnAsNil": ArmNeo4j,
	// The emitted sessionHint over captured server errors and a DBTX that
	// fails every call, so no container (bd gqlc-llvmr).
	"TestAGEHintsAtSessionInitOnlyForTheSkippedSessionErrors": ArmNeo4j,
	// The same hint from the server, on connections that skipped SessionInit (bd gqlc-llvmr).
	"TestAGEExplainsAConnectionThatSkippedSessionInit": ArmAGE,
}
