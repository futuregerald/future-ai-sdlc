# Pragmatic Event-Driven Architecture (EDA) & Transactional Outbox

Not every Go service should be event-driven. Events earn their keep only when asynchronous
decoupling solves a real operational problem — load management, durable audit trails, crash-safe
retries, or multi-consumer side effects. Used blindly on ordinary CRUD, events turn a 10ms
request into eventual-consistency debugging.

- [Decision matrix: synchronous vs event-driven](#decision-matrix-synchronous-vs-event-driven)
- [The architecture spectrum](#the-architecture-spectrum)
- [Why the transactional outbox eliminates the dual-write bug](#why-the-transactional-outbox-eliminates-the-dual-write-bug)
- [Schema: domain_events and processed_events](#schema-domain_events-and-processed_events)
- [Consumer-declared EventPublisher and atomic write](#consumer-declared-eventpublisher-and-atomic-write)
- [Idempotent outbox worker with LISTEN/NOTIFY](#idempotent-outbox-worker-with-listennotify)
- [Idempotent consumers and audit trail](#idempotent-consumers-and-audit-trail)
- [Production shortcut: riverqueue/river and swapping to NATS/Pub/Sub](#production-shortcut-riverqueueriver-and-swapping-to-natspubsub)

## Decision matrix: synchronous vs event-driven

### Keep synchronous (do NOT use EDA)

- **Simple CRUD APIs with synchronous request/response.** Creating a note, updating profile
  fields, listing records — direct handler → domain → Postgres is simpler, faster, and easier
  to reason about.
- **Auth, session checks, and RBAC authorization.** Access decisions must be immediate and
  strongly consistent.
- **Interactive writes needing immediate conflict feedback.** Optimistic locking
  (`409 version_conflict`), uniqueness checks (`409 email already registered`), and inventory
  holds belong on the synchronous write path.
- **Live SSE token streaming.** Stream directly from the domain capability (`ChatCoach`) to
  the HTTP response; only emit an async event (`agent.turn_completed`) *after* the turn ends
  for billing, memory indexing, or follow-up scheduling.
- **CRUD state storage (never Event Sourcing for ordinary entities).** Rebuilding mutable
  relational records (users, goals, settings) by replaying an event log adds heavy schema
  evolution and projection bugs with zero payoff. Keep normalized Postgres tables as the source
  of truth, and emit domain events alongside state changes.

### Use event-driven (and why)

- **Load management & backpressure.** Bursts of expensive work (AI plan generation, PDF
  exports, bulk webhooks) enqueue atomically and drain at a bounded concurrency rate without
  saturating HTTP workers, Postgres connections, or upstream LLM rate limits.
- **Durable event tracking & audit trails.** Every state transition (`goal.milestone_toggled`,
  `plan.requested`, `user.signed_up`, `role.changed`) lands in an immutable, queryable
  `domain_events` log with `event_id`, `aggregate_id`, `event_type`, `payload`, and timestamps.
- **Crash-safe retries & dead-letter visibility.** Replaces `go sendEmail(...)` goroutines that
  silently drop queued emails or webhooks whenever a container restarts or deploys. Failed
  deliveries retry with backoff and surface in a queryable dead-letter status instead of
  vanishing in logs.
- **Multi-consumer async side effects.** One domain mutation (`goal.milestone_toggled`) can
  cleanly fan out to independent consumers: recompute aggregates, push an SSE update, re-embed
  context into `pgvector`, invalidate cached briefs, or trigger an email.
- **Strangler-fig seam to external services.** Typed domain events let you extract a heavy
  slice (for example, an external Python/LangGraph worker consuming `plan.requested` and
  publishing `plan.ready`) without rewriting the core API.

## The architecture spectrum

Start as far left as your problem allows, and move right only when you hit a real limit:

| Stage | Mechanism | Durability | Extra infra | When to pick it |
|---|---|---|---|---|
| **1. Sync CRUD** | Direct HTTP → Domain → Postgres | Transactional | None | Default for ordinary CRUD, auth, interactive writes |
| **2. Bounded in-process pool** | `internal/jobs.Pool` (`references/concurrency.md`) | Volatile (lost on crash) | None | Best-effort, disposable background work (metrics flush, cache warm) |
| **3. Modular Monolith + Postgres Outbox** *(default EDA)* | `domain_events` + `LISTEN/NOTIFY` or `riverqueue/river` on `pgx/v5` | Crash-safe, atomic with DB tx | None (existing Postgres) | Emails, webhooks, AI jobs, RAG indexing, audit trails, load smoothing |
| **4. External broker** | Outbox relay → NATS JetStream, Google Pub/Sub, or Kafka | Crash-safe, multi-service fan-out | Broker cluster | Multi-team event mesh or sustained throughput Postgres cannot serve |

Skip Kafka, RabbitMQ, and Redis Streams on a single-VPS or small-team deployment. They add RAM
overhead, operational failure modes, and dual-write bugs that a Postgres transactional outbox
avoids completely.

## Why the transactional outbox eliminates the dual-write bug

```go
// fragment — BROKEN dual-write anti-pattern. Never write DB and broker separately.
if err := s.goals.ToggleMilestone(ctx, goalID, milestoneID); err != nil {
	return err
}
// If the process crashes, restarts, or the broker blips right here, the database
// updated the milestone and NO consumer ever learns it happened.
return s.broker.Publish(ctx, event)
```

Reversing the order is equally broken: publishing first and rolling back the DB write emits a
ghost event for a state change that never happened.

**The fix:** insert the domain event into `domain_events` **inside the same Postgres
transaction** as the domain state change. Either both commit or neither does. A background
worker reads committed pending rows (`FOR UPDATE SKIP LOCKED`), dispatches them to idempotent
consumers (or relays them to NATS/Pub/Sub), and marks them delivered.

## Schema: `domain_events` and `processed_events`

Keeping published rows in `domain_events` gives you an operational **audit trail** for free.
A partial index on `WHERE status = 'pending'` keeps worker polling fast even when the table
accumulates millions of historical events.

```sql
CREATE TABLE domain_events (
    id              UUID        PRIMARY KEY,
    event_type      TEXT        NOT NULL,
    aggregate_type  TEXT        NOT NULL,
    aggregate_id    TEXT        NOT NULL,
    payload         JSONB       NOT NULL,
    status          TEXT        NOT NULL DEFAULT 'pending', -- pending | delivered | dead_letter
    attempts        INT         NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at    TIMESTAMPTZ,
    last_error      TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Hot index covers only pending work; historical delivered rows never slow the worker.
CREATE INDEX idx_domain_events_pending
    ON domain_events (next_attempt_at, created_at)
    WHERE status = 'pending';

-- Audit queries by aggregate (e.g., "show every event for goal X").
CREATE INDEX idx_domain_events_aggregate
    ON domain_events (aggregate_type, aggregate_id, created_at DESC);

-- Guarantees at-least-once delivery never executes a side effect twice.
CREATE TABLE processed_events (
    consumer     TEXT        NOT NULL,
    event_id     UUID        NOT NULL REFERENCES domain_events(id),
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (consumer, event_id)
);
```

## Consumer-declared `EventPublisher` and atomic write

Two valid interface shapes exist in Go; pick the one that matches how your codebase handles
transactions:

- **Pure-domain shape (preferred when using `Atomic.InTx` from `references/interfaces.md`):**
  The domain declares `Publish(ctx context.Context, ev DomainEvent) error`. The `outbox`
  adapter extracts the active `pgx.Tx` from `ctx` (failing loudly if called outside a
  transaction), so the domain package never imports `pgx`.
- **Explicit-tx shape (pragmatic when an adapter package owns `pgx.Tx` directly):**
  `PublishTx(ctx context.Context, tx pgx.Tx, ev Event) error` makes the transaction requirement
  visible in the compiler signature.

Both share the exact same outbox insert + `pg_notify` SQL. Note that PostgreSQL holds
`pg_notify` until the surrounding transaction commits — a rolled-back transaction never wakes
the worker.

### `internal/outbox/outbox.go` (adapter implementing `EventPublisher`)

```go
// fragment — internal/outbox/outbox.go
package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

const NotifyChannel = "domain_events"

type Event struct {
	ID            string
	Type          string
	AggregateType string
	AggregateID   string
	Payload       any
}

// EventPublisher is declared (or mirrored) by the consuming package.
type EventPublisher interface {
	PublishTx(ctx context.Context, tx pgx.Tx, ev Event) error
}

var _ EventPublisher = (*PostgresPublisher)(nil)

type PostgresPublisher struct{}

func NewPostgresPublisher() *PostgresPublisher { return &PostgresPublisher{} }

// PublishTx writes the event row and queues a Postgres NOTIFY inside the caller's tx.
// PostgreSQL delivers NOTIFY only if tx commits; a rollback suppresses it automatically.
func (p *PostgresPublisher) PublishTx(ctx context.Context, tx pgx.Tx, ev Event) error {
	if tx == nil {
		return errors.New("outbox: PublishTx requires an active transaction")
	}
	raw, err := json.Marshal(ev.Payload)
	if err != nil {
		return fmt.Errorf("marshal event %s: %w", ev.Type, err)
	}
	const q = `
		INSERT INTO domain_events (id, event_type, aggregate_type, aggregate_id, payload)
		VALUES ($1, $2, $3, $4, $5)`
	if _, err := tx.Exec(ctx, q, ev.ID, ev.Type, ev.AggregateType, ev.AggregateID, raw); err != nil {
		return fmt.Errorf("insert domain_event %s: %w", ev.Type, err)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_notify($1, $2)`, NotifyChannel, ev.ID); err != nil {
		return fmt.Errorf("notify domain_events: %w", err)
	}
	return nil
}
```

### Atomic domain mutation + event publish in one `pgx.Tx`

```go
// fragment — internal/store/postgres/goals_tx.go
func (r *GoalRepo) ToggleMilestone(
	ctx context.Context,
	pub outbox.EventPublisher,
	goalID, milestoneID, eventID string,
	completed bool,
) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx,
		`UPDATE goal_milestones SET completed = $1 WHERE id = $2 AND goal_id = $3`,
		completed, milestoneID, goalID,
	)
	if err != nil {
		return fmt.Errorf("update milestone: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return goals.ErrNotFound
	}

	err = pub.PublishTx(ctx, tx, outbox.Event{
		ID:            eventID,
		Type:          "goal.milestone_toggled",
		AggregateType: "goal",
		AggregateID:   goalID,
		Payload: map[string]any{
			"goal_id":      goalID,
			"milestone_id": milestoneID,
			"completed":    completed,
		},
	})
	if err != nil {
		return fmt.Errorf("publish milestone event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}
```

When you want zero `pgx` imports in the domain service, wrap `r.pool.Begin` in `Atomic.InTx`
(see [`references/interfaces.md`](interfaces.md#transactions-across-stores)) and have both
`GoalRepo` and `PostgresPublisher` pull the active `pgx.Tx` from `ctx`.

## Idempotent outbox worker with `LISTEN/NOTIFY`

The worker sleeps on `LISTEN domain_events` for sub-10ms pickup and falls back to a periodic
poll (e.g., 5s) so nothing is ever missed across reconnects or delayed retries. Each batch
uses `FOR UPDATE SKIP LOCKED`, so multiple replicas safely share the outbox without double
claiming the same row simultaneously.

```go
// fragment — internal/outbox/worker.go
package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type StoredEvent struct {
	ID            string
	Type          string
	AggregateType string
	AggregateID   string
	Payload       json.RawMessage
	Attempts      int
}

type HandlerFunc func(ctx context.Context, ev StoredEvent) error

type Worker struct {
	pool        *pgxpool.Pool
	log         *slog.Logger
	handlers    map[string]HandlerFunc
	maxAttempts int
	batchSize   int
	pollEvery   time.Duration
}

func NewWorker(pool *pgxpool.Pool, log *slog.Logger, handlers map[string]HandlerFunc) *Worker {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Worker{
		pool:        pool,
		log:         log,
		handlers:    handlers,
		maxAttempts: 5,
		batchSize:   20,
		pollEvery:   5 * time.Second,
	}
}

// Run listens for Postgres notifications and drains pending outbox rows until ctx is cancelled.
func (w *Worker) Run(ctx context.Context) error {
	wake := make(chan struct{}, 1)
	go w.listenLoop(ctx, wake)

	ticker := time.NewTicker(w.pollEvery)
	defer ticker.Stop()

	for {
		if err := w.drainOnce(ctx); err != nil && !errors.Is(err, context.Canceled) {
			w.log.Error("outbox drain failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-wake:
		case <-ticker.C:
		}
	}
}

func (w *Worker) listenLoop(ctx context.Context, wake chan<- struct{}) {
	for ctx.Err() == nil {
		conn, err := w.pool.Acquire(ctx)
		if err != nil {
			select {
			case <-time.After(time.Second):
				continue
			case <-ctx.Done():
				return
			}
		}
		if _, err := conn.Exec(ctx, "LISTEN "+NotifyChannel); err != nil {
			conn.Release()
			continue
		}
		for {
			if _, err := conn.Conn().WaitForNotification(ctx); err != nil {
				conn.Release()
				break
			}
			select {
			case wake <- struct{}{}:
			default:
			}
		}
	}
}

func (w *Worker) drainOnce(ctx context.Context) error {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin drain tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const claimSQL = `
		SELECT id, event_type, aggregate_type, aggregate_id, payload, attempts
		  FROM domain_events
		 WHERE status = 'pending' AND next_attempt_at <= now()
		 ORDER BY created_at ASC
		 LIMIT $1
		 FOR UPDATE SKIP LOCKED`

	rows, err := tx.Query(ctx, claimSQL, w.batchSize)
	if err != nil {
		return fmt.Errorf("claim outbox batch: %w", err)
	}
	var batch []StoredEvent
	for rows.Next() {
		var ev StoredEvent
		if err := rows.Scan(&ev.ID, &ev.Type, &ev.AggregateType, &ev.AggregateID, &ev.Payload, &ev.Attempts); err != nil {
			rows.Close()
			return fmt.Errorf("scan outbox row: %w", err)
		}
		batch = append(batch, ev)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate outbox rows: %w", err)
	}

	for _, ev := range batch {
		h, ok := w.handlers[ev.Type]
		if !ok {
			if err := w.markDeadLetter(ctx, tx, ev.ID, "no handler registered for "+ev.Type); err != nil {
				return err
			}
			continue
		}
		// Bound each event handler so one slow downstream call cannot stall the batch.
		hCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		err := h(hCtx, ev)
		cancel()

		if err == nil {
			_, err = tx.Exec(ctx,
				`UPDATE domain_events SET status = 'delivered', published_at = now(), last_error = NULL WHERE id = $1`,
				ev.ID,
			)
		} else if ev.Attempts+1 >= w.maxAttempts {
			err = w.markDeadLetter(ctx, tx, ev.ID, err.Error())
		} else {
			shift := min(max(ev.Attempts, 0), 6)
			backoff := time.Duration(1<<shift) * 5 * time.Second
			_, err = tx.Exec(ctx,
				`UPDATE domain_events
				    SET attempts = attempts + 1,
				        next_attempt_at = now() + $2::interval,
				        last_error = $3
				  WHERE id = $1`,
				ev.ID, backoff.String(), err.Error(),
			)
		}
		if err != nil {
			return fmt.Errorf("update event %s state: %w", ev.ID, err)
		}
	}
	return tx.Commit(ctx)
}

func (w *Worker) markDeadLetter(ctx context.Context, tx pgx.Tx, id, reason string) error {
	_, err := tx.Exec(ctx,
		`UPDATE domain_events
		    SET status = 'dead_letter', attempts = attempts + 1, last_error = $2
		  WHERE id = $1`,
		id, reason,
	)
	return err
}
```

*(For slow external handlers such as 20-second AI plan generation calls, claim rows with a
short `processing` lease/visibility timeout — or use `riverqueue/river` below — rather than
holding a Postgres transaction open across slow network I/O.)*

## Idempotent consumers and audit trail

Outbox delivery is **at-least-once**: if a worker crashes after calling Mailgun and before
committing `status = 'delivered'`, the event replays. Every side-effecting consumer must be
idempotent — either by passing `event.ID` as an upstream idempotency key (Stripe, Mailgun,
webhooks) or by recording `(consumer, event_id)` in `processed_events`:

```go
// fragment — idempotent consumer guard inside a Postgres-backed handler
func runOnce(ctx context.Context, pool *pgxpool.Pool, consumer, eventID string, fn func(context.Context) error) error {
	tag, err := pool.Exec(ctx,
		`INSERT INTO processed_events (consumer, event_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		consumer, eventID,
	)
	if err != nil {
		return fmt.Errorf("record processed_event: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil // already handled by an earlier delivery
	}
	if err := fn(ctx); err != nil {
		// Remove claim so the outbox retry can re-attempt cleanly.
		_, _ = pool.Exec(context.WithoutCancel(ctx),
			`DELETE FROM processed_events WHERE consumer = $1 AND event_id = $2`,
			consumer, eventID,
		)
		return err
	}
	return nil
}
```

Because `domain_events` retains delivered and dead-lettered rows (pruned or archived on a
retention schedule), operational debugging becomes a single SQL query:

```sql
SELECT event_type, status, attempts, last_error, created_at, published_at
  FROM domain_events
 WHERE aggregate_type = 'goal' AND aggregate_id = $1
 ORDER BY created_at ASC;
```

## Production shortcut: `riverqueue/river` and swapping to NATS/Pub/Sub

- **When you want batteries included on Postgres + `pgx/v5`:** Reach for
  [`riverqueue/river`](https://github.com/riverqueue/river) instead of maintaining a custom
  outbox worker. River gives you transactional `InsertTx(ctx, tx, args, nil)` on the exact same
  `pgx.Tx`, built-in leases (no long-held DB transactions during slow AI/HTTP jobs), queues,
  rate limits, exponential backoff, periodic jobs, and rescue of crashed workers. Keep River
  behind your own narrow `EventPublisher` / `JobEnqueuer` interface so domain packages never
  import `river`.
- **When you outgrow Postgres:** Because every domain service depends only on the narrow
  `EventPublisher` interface (and emits pure domain event structs), migrating to **NATS
  JetStream** or **Google Pub/Sub** means changing only the outbox relay (forwarding committed
  `domain_events` rows to the broker) or swapping the `EventPublisher` adapter wired in
  `cmd/<binary>/main.go`. Zero domain logic changes.
