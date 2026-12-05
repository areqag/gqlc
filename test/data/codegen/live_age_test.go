//go:build codegen_live

// The Apache AGE arm: the container helper, the least-privilege role every
// pool in this package logs in as, and the adapter that binds the generated
// handles to a graph of their own. The battery it serves is in live_test.go.

package fixtures_test

import (
	"context"
	"fmt"
	"iter"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	certelemage "github.com/chibidi-io/gqlc/test/data/codegen/valid/certified_list_element/golden/apache-age-pgx-v5"
	entityedgeage "github.com/chibidi-io/gqlc/test/data/codegen/valid/entity_edge_projected_one/golden/apache-age-pgx-v5"
	entitynodeage "github.com/chibidi-io/gqlc/test/data/codegen/valid/entity_node_projected_one/golden/apache-age-pgx-v5"
	iterage "github.com/chibidi-io/gqlc/test/data/codegen/valid/iter_read_multicolumn/golden/apache-age-pgx-v5"
	listlistage "github.com/chibidi-io/gqlc/test/data/codegen/valid/list_list_int/golden/apache-age-pgx-v5"
	deeplistage "github.com/chibidi-io/gqlc/test/data/codegen/valid/list_list_list_int/golden/apache-age-pgx-v5"
	manycolmanyage "github.com/chibidi-io/gqlc/test/data/codegen/valid/many_col_many/golden/apache-age-pgx-v5"
	mixedage "github.com/chibidi-io/gqlc/test/data/codegen/valid/mixed_read_write_batch/golden/apache-age-pgx-v5"
	nullouterage "github.com/chibidi-io/gqlc/test/data/codegen/valid/nested_list_element_projection/golden/apache-age-pgx-v5"
	onecoloneage "github.com/chibidi-io/gqlc/test/data/codegen/valid/one_col_one_param_one/golden/apache-age-pgx-v5"
	anypropage "github.com/chibidi-io/gqlc/test/data/codegen/valid/schema_any_property/golden/apache-age-pgx-v5"
	temporalage "github.com/chibidi-io/gqlc/test/data/codegen/valid/temporal_property_roundtrip/golden/apache-age-pgx-v5"
	tsage "github.com/chibidi-io/gqlc/test/data/codegen/valid/timestamp_property_roundtrip/golden/apache-age-pgx-v5"
	unionpropage "github.com/chibidi-io/gqlc/test/data/codegen/valid/union_property/golden/apache-age-pgx-v5"
)

const (
	// Pinned by digest, not tag, so an upstream rebuild of apache/age:latest
	// cannot serve a stale cached PASS from Go's test cache (bd gqlc-9u5).
	// Refresh with: docker buildx imagetools inspect apache/age:latest
	ageImage = "apache/age@sha256:4241e2d8bb86a6b2ea44e9ad06c73856e12b209de295124603a599dd7feb70eb"

	// ageSuperuser owns the cluster and creates the roles and databases the
	// tests need. Nothing under test connects as it.
	ageSuperuser     = "postgres"
	ageSuperPassword = "gqlctest1"
	ageDatabase      = "postgres"

	// ageAppRole is what a generated client is expected to be deployed as: a
	// plain LOGIN role with no SUPERUSER, holding only the privileges listed
	// in ageAppGrants. Every pool the battery drives logs in as it, so a
	// statement the emitted code gains that needs more than those privileges
	// fails the arm instead of passing on the superuser's blanket rights (bd
	// gqlc-35yu.6: a superuser-only LOAD reached review because the harness
	// connected as postgres).
	ageAppRole     = "gqlc_app"
	ageAppPassword = "gqlctest2"
)

// ageAppGrants is the privilege set a generated AGE client needs, one grant
// per emitted requirement: every statement names ag_catalog, so the schema
// must be usable; EnsureGraph and DropGraph read ag_graph to decide whether
// their work is already done; create_graph builds a schema, which is a
// privilege on the database. AGE grants none of these to PUBLIC.
var ageAppGrants = []string{
	"GRANT USAGE ON SCHEMA ag_catalog TO " + ageAppRole,
	"GRANT SELECT ON ag_catalog.ag_graph TO " + ageAppRole,
	"GRANT CREATE ON DATABASE " + ageDatabase + " TO " + ageAppRole,
}

// ageSessionInit is the emitted pgxpool.AfterConnect hook the pools in this
// package run. Every AGE target emits its own copy into its own package;
// TestAGESessionInit holds those copies to issuing the same statements, which
// is what lets one pool serve handles from several of them.
var ageSessionInit = onecoloneage.SessionInit

// startAGEContainer boots one apache/age container and returns its host:port.
// Cleanup is registered on t; the caller does not terminate.
//
// The image's own command is left alone: it preloads the extension library,
// which nothing here relies on — SessionInit's canary is an AGE C function
// and loads the library itself (bd gqlc-35yu.6).
func startAGEContainer(ctx context.Context, t *testing.T) string {
	t.Helper()
	return startAGEContainerCmd(ctx, t, nil)
}

// startAGEContainerCmd is startAGEContainer with the image's command
// replaced by cmd, or left alone when cmd is nil.
func startAGEContainerCmd(ctx context.Context, t *testing.T, cmd []string) string {
	t.Helper()
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        ageImage,
			Cmd:          cmd,
			ExposedPorts: []string{"5432/tcp"},
			Env: map[string]string{
				"POSTGRES_USER":     ageSuperuser,
				"POSTGRES_PASSWORD": ageSuperPassword,
				"POSTGRES_DB":       ageDatabase,
			},
			WaitingFor: wait.ForAll(
				// The entrypoint starts the server once to run the image's
				// init scripts and again to serve; the first announcement
				// belongs to a server that only listens on a unix socket.
				wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
				wait.ForListeningPort("5432/tcp"),
			),
		},
		Started: true,
	})
	require.NoError(t, err, "start apache/age testcontainer")
	t.Cleanup(func() {
		if err := testcontainers.TerminateContainer(container); err != nil {
			t.Logf("terminate apache/age: %v", err)
		}
	})
	endpoint, err := container.Endpoint(ctx, "")
	require.NoError(t, err, "read postgres endpoint")
	return endpoint
}

// ageDSN addresses one database on the container as one role.
func ageDSN(endpoint, role, password, database string) string {
	return fmt.Sprintf("postgres://%s:%s@%s/%s?sslmode=disable", role, password, endpoint, database)
}

// ageExecAsSuperuser runs bootstrap DDL the app role is deliberately not
// entitled to. The connection closes before anything under test opens.
func ageExecAsSuperuser(ctx context.Context, t *testing.T, endpoint, database string, stmts ...string) {
	t.Helper()
	conn, err := pgx.Connect(ctx, ageDSN(endpoint, ageSuperuser, ageSuperPassword, database))
	require.NoError(t, err, "connect as %s to %s", ageSuperuser, database)
	defer func() {
		if err := conn.Close(ctx); err != nil {
			t.Logf("close bootstrap connection: %v", err)
		}
	}()
	for _, stmt := range stmts {
		_, err := conn.Exec(ctx, stmt)
		require.NoError(t, err, "bootstrap: %s", stmt)
	}
}

// createAGEAppRole provisions ageAppRole with ageAppGrants and nothing else.
func createAGEAppRole(ctx context.Context, t *testing.T, endpoint string) {
	t.Helper()
	ageExecAsSuperuser(ctx, t, endpoint, ageDatabase,
		append([]string{fmt.Sprintf("CREATE ROLE %s LOGIN PASSWORD '%s'", ageAppRole, ageAppPassword)},
			ageAppGrants...)...)
}

// openAGEPool builds a pool that runs init on every session it opens, which is
// the precondition New documents for the DBTX it takes. Construction is the
// only step asserted here: a session init that refuses a connection surfaces at
// acquisition, and several callers are there to assert exactly that.
func openAGEPool(ctx context.Context, t *testing.T, dsn string, init func(context.Context, *pgx.Conn) error) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err, "parse pool config")
	cfg.AfterConnect = init
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err, "construct pgx pool")
	t.Cleanup(pool.Close)
	return pool
}

// ageArm is the apache-age-pgx-v5 arm: one container, one pool logged in as
// ageAppRole, and a graph per scenario. AGE addresses graphs by name, so
// isolation is a name no other scenario holds rather than a wipe, and
// scenario bodies run concurrently. Their graph lifecycle does not, for the
// reason ageGraphDDL gives.
type ageArm struct {
	pool   *pgxpool.Pool
	graphs atomic.Uint64
}

// ageGraphDDL serialises create_graph and drop_graph across scenarios.
//
// A name of one's own is not isolation on AGE. Two scenarios addressing
// different graphs still meet in the ag_graph and ag_label catalogues, and
// concurrent lifecycle DDL there leaves a backend resolving a label to the
// wrong relation: a query fails with `invalid attribute number 3` — attribute
// 3 is an edge table's end_id, read off a two-column vertex table — or with
// `relation "<this scenario's graph>.<another scenario's label>" does not
// exist`. The second names a label the failing scenario's own fixture never
// declares, which is what identifies this as cross-graph rather than a defect
// in the scenario.
//
// Measured 2026-08-29 (bd gqlc-734l): 6 of 21 runs of this arm failed on
// unmodified master, 0 of 20 with this lock. Pre-creating every graph serially
// before the scenarios start, while leaving scenario starts unstaggered, was
// also green, so the trigger is the lifecycle DDL and not concurrency as such.
// That is why the lock is here and not around the scenario bodies: every
// generated query the battery exists to witness still runs concurrently.
//
// The hazard belongs to AGE, not to the emitted code, and gqlc cannot lock on
// a caller's behalf across processes. bd gqlc-souo carries the user-facing
// half.
var ageGraphDDL sync.Mutex

func startAGE(ctx context.Context, t *testing.T) harness {
	t.Helper()
	endpoint := startAGEContainer(ctx, t)
	createAGEAppRole(ctx, t, endpoint)
	dsn := ageDSN(endpoint, ageAppRole, ageAppPassword, ageDatabase)
	return &ageArm{pool: openAGEPool(ctx, t, dsn, ageSessionInit)}
}

func (h *ageArm) parallelScenarios() bool { return true }

func (h *ageArm) scenario(ctx context.Context, t *testing.T) backend {
	t.Helper()
	return h.newScenario(ctx, t)
}

func (h *ageArm) writeScenario(ctx context.Context, t *testing.T) writeBackend {
	t.Helper()
	return h.newScenario(ctx, t)
}

func (h *ageArm) savepointScenario(ctx context.Context, t *testing.T) savepointBackend {
	t.Helper()
	return h.newScenario(ctx, t)
}

func (h *ageArm) iterScenario(ctx context.Context, t *testing.T) iterBackend {
	t.Helper()
	return h.newScenario(ctx, t)
}

func (h *ageArm) temporalScenario(ctx context.Context, t *testing.T) temporalBackend {
	t.Helper()
	return h.newScenario(ctx, t)
}

func (h *ageArm) newScenario(ctx context.Context, t *testing.T) ageScenario {
	t.Helper()
	graph := fmt.Sprintf("gqlc_live_%d", h.graphs.Add(1))
	t.Logf("scenario graph: %s", graph)

	s := ageScenario{
		pool:       h.pool,
		graph:      graph,
		one:        oneColOneParamOneAGE{q: onecoloneage.New(h.pool, graph)},
		many:       manyColManyAGE{q: manycolmanyage.New(h.pool, graph)},
		iters:      iterReadMulticolumnAGE{q: iterage.New(h.pool, graph)},
		nested:     nestedListAGE{q: listlistage.New(h.pool, graph)},
		nullElem:   nullListElemAGE{q: certelemage.New(h.pool, graph)},
		nullOuter:  nullOuterElemAGE{q: nullouterage.New(h.pool, graph)},
		deepNested: deepNestedListAGE{q: deeplistage.New(h.pool, graph)},
		entityNode: entityNodeAGE{q: entitynodeage.New(h.pool, graph)},
		entityEdge: entityEdgeAGE{q: entityedgeage.New(h.pool, graph)},
		anyValue:   anyValueColumnsAGE{q: anypropage.New(h.pool, graph)},
		unions:     unionColumnsAGE{q: unionpropage.New(h.pool, graph)},
		mixed:      mixedReadWriteBatchAGE{q: mixedage.New(h.pool, graph)},
		timestamps: timestampRoundtripAGE{q: tsage.New(h.pool, graph)},
		temporals:  temporalRoundtripAGE{q: temporalage.New(h.pool, graph)},
	}
	// Created through one package's helper and dropped through another's:
	// each target emits its own lifecycle pair, and both handles have to
	// reach the same graph for the scenario to see its own seed.
	ageGraphDDL.Lock()
	err := s.many.q.EnsureGraph(ctx)
	ageGraphDDL.Unlock()
	require.NoError(t, err, "ensure graph %s", graph)
	t.Cleanup(func() {
		ageGraphDDL.Lock()
		defer ageGraphDDL.Unlock()
		require.NoError(t, s.one.q.DropGraph(ctx), "drop graph %s", graph)
	})
	return s
}

// ageScenario is one scenario's view of the ageArm: a graph of its own, and
// the generated handles bound to it.
type ageScenario struct {
	pool       *pgxpool.Pool
	graph      string
	one        oneColOneParamOneAGE
	many       manyColManyAGE
	iters      iterReadMulticolumnAGE
	nested     nestedListAGE
	nullElem   nullListElemAGE
	nullOuter  nullOuterElemAGE
	deepNested deepNestedListAGE
	entityNode entityNodeAGE
	entityEdge entityEdgeAGE
	anyValue   anyValueColumnsAGE
	unions     unionColumnsAGE
	mixed      mixedReadWriteBatchAGE
	timestamps timestampRoundtripAGE
	temporals  temporalRoundtripAGE
}

func (s ageScenario) seed(ctx context.Context, t *testing.T, cypher string) {
	t.Helper()
	// cypher() resolves its graph argument at parse analysis and takes a
	// constant there, so the name is composed into the statement. It is the
	// harness's own name, formatted from a counter.
	stmt := "SELECT * FROM ag_catalog.cypher('" + s.graph + "', $seed$" + cypher + "$seed$) AS (v ag_catalog.agtype)"
	_, err := s.pool.Exec(ctx, stmt)
	require.NoError(t, err, "seed: %s", cypher)
}

func (s ageScenario) oneColOneParamOne() oneColOneParamOneQuerier { return s.one }

func (s ageScenario) manyColMany() manyColManyQuerier { return s.many }

func (s ageScenario) iterReadMulticolumn() iterQuerier { return s.iters }

// No: the three-row result this battery seeds is wholly in the pgx
// connection's receive buffer before the first row is handed out, so
// rows.Next() walks memory and the dead context is never consulted. The
// declaration is about the size of the result as much as about the driver —
// see iterBackend, where the measurement is recorded.
func (s ageScenario) cancelReachesAStartedStream() bool { return false }

func (s ageScenario) nestedList() nestedListQuerier { return s.nested }

func (s ageScenario) nullListElem() nullListElemQuerier { return s.nullElem }

func (s ageScenario) nullOuterElem() nullOuterElemQuerier { return s.nullOuter }

func (s ageScenario) deepNestedList() deepNestedListQuerier { return s.deepNested }

func (s ageScenario) entityNodeProjectedOne() entityNodeQuerier { return s.entityNode }

func (s ageScenario) entityEdgeProjectedOne() entityEdgeQuerier { return s.entityEdge }

func (s ageScenario) anyValueColumns() anyValueColumnQuerier { return s.anyValue }

func (s ageScenario) unionColumns() unionColumnQuerier { return s.unions }

func (s ageScenario) mixedReadWriteBatch() mixedReadWriteBatchQuerier { return s.mixed }

func (s ageScenario) timestampRoundtrip() timestampRoundtripQuerier { return s.timestamps }

func (s ageScenario) tx() txQuerier { return s.mixed }

// ageNestedSavepoint is the savepoint pgx opens for the first nested Begin
// on an outer transaction: dbTx.Begin executes `savepoint sp_<n>` off a
// counter it increments from zero per outer transaction (pgx v5.10.0
// tx.go:170-171), and pgxpool.Tx.Begin delegates straight to it
// (pgxpool/tx.go:17-19). serveNestedBegin is what holds this constant to
// the driver rather than to this comment.
const ageNestedSavepoint = "sp_1"

// rollbackAtCleanup gives a probe transaction back when the scenario ends, so
// one that fails mid-probe does not also strand the connection it holds.
func rollbackAtCleanup(ctx context.Context, t *testing.T, tx pgx.Tx) {
	t.Helper()
	t.Cleanup(func() {
		if err := tx.Rollback(ctx); err != nil {
			t.Logf("rollback probe transaction: %v", err)
		}
	})
}

// holdsNestedSavepoint asks the server to release ageNestedSavepoint and
// reads the answer: released means it was there, and 3B001 means it was
// not. Any other failure is a probe that measured something else — an
// aborted transaction answers 25P02 to every statement, and taken as a
// bare error it would read exactly like the absence this looks for.
//
// The release is destructive, so a caller gets one question per
// transaction. That is why savepointBackend's two methods do not share one.
func holdsNestedSavepoint(ctx context.Context, t *testing.T, tx pgx.Tx) bool {
	t.Helper()
	if _, err := tx.Exec(ctx, "RELEASE SAVEPOINT "+ageNestedSavepoint); err != nil {
		var pgErr *pgconn.PgError
		require.ErrorAs(t, err, &pgErr, "the server's answer to the release must survive the driver")
		require.Equal(t, "3B001", pgErr.Code,
			"invalid_savepoint_specification: the only failure that means the savepoint is absent")
		return false
	}
	return true
}

// refuseNestedBegin binds a generated handle to a driver transaction the
// way New's contract allows — a pgx.Tx handed straight to it — and calls
// the generated Begin on it.
func (s ageScenario) refuseNestedBegin(ctx context.Context, t *testing.T) (bool, error) {
	t.Helper()
	tx, err := s.pool.Begin(ctx)
	require.NoError(t, err, "open a driver transaction on the pool")
	rollbackAtCleanup(ctx, t, tx)

	nested, err := mixedage.New(tx, s.graph).Begin(ctx)
	if err == nil {
		// Begin was served where it should have been refused. The row is
		// about to fail on that; give the transaction back first so the
		// failing run does not also strand a connection.
		if rbErr := nested.Rollback(ctx); rbErr != nil {
			t.Logf("rollback the transaction Begin should have refused: %v", rbErr)
		}
	}
	return holdsNestedSavepoint(ctx, t, tx), err
}

// refuseBeginOnBoundHandle is where the AGE arm earns its row. pgx.Tx
// carries a Begin of its own, for savepoints, so the capability
// assertion alone would be satisfied and hand one back; only the pgx.Tx
// check standing ahead of it produces the refusal. Begin's error is
// returned verbatim, nil included.
//
// The binding here is WithTx, which is the path New's row above does not
// cover: that one hands the pgx.Tx to New, this one derives the bound
// handle from a root handle the way a caller with an existing
// transaction would.
func (s ageScenario) refuseBeginOnBoundHandle(ctx context.Context, t *testing.T) error {
	t.Helper()
	tx, err := s.pool.Begin(ctx)
	require.NoError(t, err, "open a driver transaction on the pool")
	rollbackAtCleanup(ctx, t, tx)

	nested, err := s.mixed.q.WithTx(tx).Begin(ctx)
	if err != nil {
		return err
	}
	// Begin was served where it should have been refused. The row is
	// about to fail on the nil below; give the transaction back first so
	// that the failing run does not also strand a connection.
	if rbErr := nested.Rollback(ctx); rbErr != nil {
		t.Logf("rollback the transaction Begin should have refused: %v", rbErr)
	}
	return nil
}

func (s ageScenario) serveNestedBegin(ctx context.Context, t *testing.T) bool {
	t.Helper()
	tx, err := s.pool.Begin(ctx)
	require.NoError(t, err, "open a driver transaction on the pool")
	rollbackAtCleanup(ctx, t, tx)

	_, err = tx.Begin(ctx)
	require.NoError(t, err, "the driver's own nested Begin must open a savepoint")
	return holdsNestedSavepoint(ctx, t, tx)
}

func (s ageScenario) temporalRoundtrip() temporalRoundtripQuerier { return s.temporals }

// seedSeenOn writes the nullable date as the bare ISO string the encoding
// stores, because AGE has no date() to call: the seed is the one place
// the battery spells this backend's carrier out, and it does so to keep
// the writer independent of the emitted encoder under test.
func (s ageScenario) seedSeenOn(ctx context.Context, t *testing.T, id int64, on dateValue) {
	t.Helper()
	s.seed(ctx, t, fmt.Sprintf("MATCH (r:Reading {id: %d}) SET r.seenOn = '%04d-%02d-%02d'", id, on.Year, on.Month, on.Day))
}

// storedLocalTime and storedDuration are this arm's declaration of what
// AGE keeps of a written zoneless temporal, restated from ADR 0033's
// encodings rather than read back out of the generated package: a count
// of microseconds keeps no finer precision than a microsecond, and a
// single count of them has nowhere to hold the days a Duration was
// written with.
func (s ageScenario) storedLocalTime(v localTimeValue) localTimeValue {
	v.Nanosecond = v.Nanosecond / 1000 * 1000
	return v
}

func (s ageScenario) storedDuration(v durationValue) durationValue {
	micros := (v.Days*86400+v.Seconds)*1000000 + int64(v.Nanos)/1000
	// Floor division, so a duration backwards borrows from Seconds and
	// Nanos stays in [0, 1000000000) — the shape neo4j's own carrier takes,
	// which is what makes one set of components readable on both arms.
	seconds := micros / 1000000
	if micros%1000000 < 0 {
		seconds--
	}
	return durationValue{Seconds: seconds, Nanos: int((micros - seconds*1000000) * 1000)}
}

// timestampRoundtripAGE binds the TIMESTAMP fixture. Nothing here names
// the encoding: the emitted methods take and return time.Time, and the
// microsecond count agtype carries is behind them.
type timestampRoundtripAGE struct{ q *tsage.Queries }

func (a timestampRoundtripAGE) addEvent(ctx context.Context, id int64, occurredAt time.Time) error {
	return a.q.AddEvent(ctx, tsage.AddEventParams{ID: id, OccurredAt: occurredAt})
}

func (a timestampRoundtripAGE) eventsAfter(ctx context.Context, since time.Time) ([]int64, error) {
	return a.q.EventsAfter(ctx, since)
}

func (a timestampRoundtripAGE) eventsSeenAfter(ctx context.Context, seenAfter *time.Time) ([]int64, error) {
	return a.q.EventsSeenAfter(ctx, seenAfter)
}

func (a timestampRoundtripAGE) eventsAt(ctx context.Context, at time.Time) ([]int64, error) {
	return a.q.EventsAt(ctx, at)
}

func (a timestampRoundtripAGE) eventAt(ctx context.Context, id int64) (time.Time, error) {
	return a.q.EventAt(ctx, id)
}

func (a timestampRoundtripAGE) oneEvent(ctx context.Context, id int64) (eventEntity, error) {
	e, err := a.q.OneEvent(ctx, id)
	if err != nil {
		return eventEntity{}, err
	}
	return eventEntity{ID: e.ID, OccurredAt: e.OccurredAt, SeenAt: e.SeenAt}, nil
}

// temporalRoundtripAGE binds the zoneless temporal fixture. As on the
// neo4j arms every conversion is a field copy, and here that is the whole
// of ADR 0033's claim: the string a DATE rides on and the microsecond
// counts a LOCAL TIME and a DURATION ride on appear nowhere on this
// surface, so the same battery reads both targets.
type temporalRoundtripAGE struct{ q *temporalage.Queries }

func (a temporalRoundtripAGE) addReading(ctx context.Context, id int64, onDate dateValue, atLocal localTimeValue, elapsed durationValue) error {
	return a.q.AddReading(ctx, temporalage.AddReadingParams{
		ID:      id,
		OnDate:  temporalage.Date{Year: onDate.Year, Month: onDate.Month, Day: onDate.Day},
		AtLocal: temporalage.LocalTime{Hour: atLocal.Hour, Minute: atLocal.Minute, Second: atLocal.Second, Nanosecond: atLocal.Nanosecond},
		Elapsed: temporalage.Duration{Months: elapsed.Months, Days: elapsed.Days, Seconds: elapsed.Seconds, Nanos: elapsed.Nanos},
	})
}

func (a temporalRoundtripAGE) readingsFrom(ctx context.Context, from dateValue) ([]int64, error) {
	return a.q.ReadingsFrom(ctx, temporalage.Date{Year: from.Year, Month: from.Month, Day: from.Day})
}

func (a temporalRoundtripAGE) readingsSeenFrom(ctx context.Context, seenFrom *dateValue) ([]int64, error) {
	if seenFrom == nil {
		return a.q.ReadingsSeenFrom(ctx, nil)
	}
	return a.q.ReadingsSeenFrom(ctx, &temporalage.Date{Year: seenFrom.Year, Month: seenFrom.Month, Day: seenFrom.Day})
}

func (a temporalRoundtripAGE) readingDate(ctx context.Context, id int64) (dateValue, error) {
	d, err := a.q.ReadingDate(ctx, id)
	if err != nil {
		return dateValue{}, err
	}
	return dateValue{Year: d.Year, Month: d.Month, Day: d.Day}, nil
}

func (a temporalRoundtripAGE) readingLocalTime(ctx context.Context, id int64) (localTimeValue, error) {
	v, err := a.q.ReadingLocalTime(ctx, id)
	if err != nil {
		return localTimeValue{}, err
	}
	return localTimeValue{Hour: v.Hour, Minute: v.Minute, Second: v.Second, Nanosecond: v.Nanosecond}, nil
}

func (a temporalRoundtripAGE) readingElapsed(ctx context.Context, id int64) (durationValue, error) {
	v, err := a.q.ReadingElapsed(ctx, id)
	if err != nil {
		return durationValue{}, err
	}
	return durationValue{Months: v.Months, Days: v.Days, Seconds: v.Seconds, Nanos: v.Nanos}, nil
}

func (a temporalRoundtripAGE) oneReading(ctx context.Context, id int64) (readingEntity, error) {
	r, err := a.q.OneReading(ctx, id)
	if err != nil {
		return readingEntity{}, err
	}
	out := readingEntity{
		ID:      r.ID,
		OnDate:  dateValue{Year: r.OnDate.Year, Month: r.OnDate.Month, Day: r.OnDate.Day},
		AtLocal: localTimeValue{Hour: r.AtLocal.Hour, Minute: r.AtLocal.Minute, Second: r.AtLocal.Second, Nanosecond: r.AtLocal.Nanosecond},
		Elapsed: durationValue{Months: r.Elapsed.Months, Days: r.Elapsed.Days, Seconds: r.Elapsed.Seconds, Nanos: r.Elapsed.Nanos},
	}
	if r.SeenOn != nil {
		out.SeenOn = &dateValue{Year: r.SeenOn.Year, Month: r.SeenOn.Month, Day: r.SeenOn.Day}
	}
	return out, nil
}

func (a temporalRoundtripAGE) errNoRows() error { return temporalage.ErrNoRows }

type oneColOneParamOneAGE struct{ q *onecoloneage.Queries }

func (a oneColOneParamOneAGE) personName(ctx context.Context, id int64) (string, error) {
	return a.q.PersonName(ctx, id)
}

func (a oneColOneParamOneAGE) errNoRows() error { return onecoloneage.ErrNoRows }

func (a oneColOneParamOneAGE) errMultipleResults() error { return onecoloneage.ErrMultipleResults }

type entityNodeAGE struct{ q *entitynodeage.Queries }

func (a entityNodeAGE) onePerson(ctx context.Context) (personEntity, error) {
	p, err := a.q.OnePerson(ctx)
	if err != nil {
		return personEntity{}, err
	}
	return personEntity{ID: p.ID, MiddleName: p.MiddleName, Name: p.Name}, nil
}

func (a entityNodeAGE) errNoRows() error { return entitynodeage.ErrNoRows }

// anyValueColumnsAGE binds the ANY VALUE column fixture. The adapter passes
// both columns through untouched: `any` and `*any` are what the target emits
// and what the battery asserts on, so there is no narrowing here to hide a
// difference in.
type anyValueColumnsAGE struct{ q *anypropage.Queries }

func (a anyValueColumnsAGE) eventMarker(ctx context.Context) (any, error) {
	return a.q.EventMarker(ctx)
}

func (a anyValueColumnsAGE) eventPayload(ctx context.Context) (*any, error) {
	return a.q.EventPayload(ctx)
}

func (a anyValueColumnsAGE) errNoRows() error { return anypropage.ErrNoRows }

// unionColumnsAGE binds the closed-union fixture, passing both lanes through
// untouched for the reason its neo4j twin gives.
type unionColumnsAGE struct{ q *unionpropage.Queries }

func (a unionColumnsAGE) rowColumns(ctx context.Context) ([]unionColumns, error) {
	got, err := a.q.RowColumns(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]unionColumns, 0, len(got))
	for _, r := range got {
		out = append(out, unionColumns{Pick: r.Pick, Also: r.Also, Flag: r.Flag})
	}
	return out, nil
}

func (a unionColumnsAGE) rowWhole(ctx context.Context) (unionColumns, error) {
	r, err := a.q.RowWhole(ctx)
	if err != nil {
		return unionColumns{}, err
	}
	return unionColumns{Pick: r.Pick, Also: r.Also, Flag: r.Flag}, nil
}

func (a unionColumnsAGE) errNoRows() error { return unionpropage.ErrNoRows }

type entityEdgeAGE struct{ q *entityedgeage.Queries }

func (a entityEdgeAGE) oneActedIn(ctx context.Context) (actedInEntity, error) {
	r, err := a.q.OneActedIn(ctx)
	if err != nil {
		return actedInEntity{}, err
	}
	return actedInEntity{Since: r.Since}, nil
}

func (a entityEdgeAGE) errNoRows() error { return entityedgeage.ErrNoRows }

// mixedReadWriteBatchAGE binds the mixed read/write batch. The :exec
// method returns error alone on every arm: the command tag a cypher()
// call answers with is the enclosing SELECT's, so its RowsAffected
// counts projected rows and reports zero for every write that projects
// nothing, whatever the write touched.
type mixedReadWriteBatchAGE struct{ q *mixedage.Queries }

func (a mixedReadWriteBatchAGE) getPersonName(ctx context.Context, id int64) (string, error) {
	return a.q.GetPersonName(ctx, id)
}

func (a mixedReadWriteBatchAGE) removePerson(ctx context.Context, id int64) error {
	return a.q.RemovePerson(ctx, id)
}

func (a mixedReadWriteBatchAGE) errNoRows() error { return mixedage.ErrNoRows }

func (a mixedReadWriteBatchAGE) errTxDone() error { return mixedage.ErrTxDone }

func (a mixedReadWriteBatchAGE) begin(ctx context.Context) (liveTx, error) {
	tx, err := a.q.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return mixedTxAGE{tx: tx}, nil
}

// mixedTxAGE is the AGE arm's generated *Tx. The pool this handle was
// bound to satisfies Begin's capability assertion, so the refusal
// beginNested reads is the pgx.Tx one and not the DBTX one.
type mixedTxAGE struct{ tx *mixedage.Tx }

func (a mixedTxAGE) commit(ctx context.Context) error { return a.tx.Commit(ctx) }

func (a mixedTxAGE) rollback(ctx context.Context) error { return a.tx.Rollback(ctx) }

func (a mixedTxAGE) removePerson(ctx context.Context, id int64) error {
	return a.tx.RemovePerson(ctx, id)
}

func (a mixedTxAGE) getPersonName(ctx context.Context, id int64) (string, error) {
	return a.tx.GetPersonName(ctx, id)
}

// nestedListAGE binds the list_list_int fixture. AGE reaches [][]int64 by a
// different road than the drivers do — one agtype text payload, parsed by an
// emitted decoder rather than asserted element by element off a Bolt value.
type nestedListAGE struct{ q *listlistage.Queries }

func (a nestedListAGE) nestedList(ctx context.Context) ([][]int64, error) {
	return a.q.NestedList(ctx)
}

// nullListElemAGE binds the certified_list_element fixture. The null this row
// is about crosses as the literal token "null" inside one agtype text payload
// rather than as a nil interface in a Bolt list, so the arm exercises a
// genuinely different decoder for the same claim.
type nullListElemAGE struct{ q *certelemage.Queries }

func (a nullListElemAGE) nullablePair(ctx context.Context) ([][]*int64, error) {
	return a.q.PersonNullablePair(ctx)
}

// nullOuterElemAGE binds the nested_list_element_projection fixture. The nulls
// this row is about arrive inside one agtype text payload — `[null, null]`
// parsed by an emitted decoder — rather than as nil `any` elements in a Bolt
// list, so the outer star is read here by a different mechanism than on the
// neo4j arms and the row is worth its container on both.
type nullOuterElemAGE struct{ q *nullouterage.Queries }

func (a nullOuterElemAGE) tagsPair(ctx context.Context) ([][]*[]*string, error) {
	return a.q.TagsPair(ctx)
}

func (a nullOuterElemAGE) ranksPair(ctx context.Context) ([][]*[]int16, error) {
	return a.q.RanksPair(ctx)
}

func (a nullOuterElemAGE) labelsPair(ctx context.Context) ([][][]*string, error) {
	return a.q.LabelsPair(ctx)
}

// deepNestedListAGE binds the list_list_list_int fixture. On this target the
// extra level is a third recursion inside one agtype text parse, not a third
// element loop, which is why the depth-3 row is worth running on this arm too.
type deepNestedListAGE struct{ q *deeplistage.Queries }

func (a deepNestedListAGE) deepNestedList(ctx context.Context) ([][][]int64, error) {
	return a.q.DeepNestedList(ctx)
}

type manyColManyAGE struct{ q *manycolmanyage.Queries }

func (a manyColManyAGE) peopleByAgeAndLocale(ctx context.Context, minAge int64, locale string) ([]person, error) {
	rows, err := a.q.PeopleByAgeAndLocale(ctx, manycolmanyage.PeopleByAgeAndLocaleParams{
		MinAge: minAge,
		Locale: locale,
	})
	if err != nil {
		return nil, err
	}
	// Nil and empty are different :many answers; a scenario pins which one.
	if rows == nil {
		return nil, nil
	}
	out := make([]person, 0, len(rows))
	for _, row := range rows {
		out = append(out, person{Name: row.Name, Age: row.Age})
	}
	return out, nil
}

// iterReadMulticolumnAGE relays this target's sequence under the same rules
// the neo4j adapters follow, and on this arm the rules have a second reason.
// The emitted body holds a connection out of the shared pgxpool from Query
// until its deferred Close, so a relay that drained into a slice would return
// the connection before the scenario ever broke out of its range — and
// iterAbandonedRange, which walks away from 24 sequences and then asks the
// pool for one more, would pass against a body that never released anything.
type iterReadMulticolumnAGE struct{ q *iterage.Queries }

func (a iterReadMulticolumnAGE) streamPeopleByAge(ctx context.Context, minAge int64, locale string) iter.Seq2[person, error] {
	return func(yield func(person, error) bool) {
		for row, err := range a.q.StreamPeopleByAge(ctx, iterage.StreamPeopleByAgeParams{
			MinAge: minAge,
			Locale: locale,
		}) {
			if err != nil {
				if !yield(person{}, err) {
					return
				}
				continue
			}
			if !yield(person{Name: row.Name, Age: row.Age}, nil) {
				return
			}
		}
	}
}
