package tracelab

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.vicoworks.com/agent-reliability-lab/internal/testutil"
)

func code(err error) string {
	var p *ProtocolError
	if errors.As(err, &p) {
		return p.Code
	}
	if err != nil {
		return "internal: " + err.Error()
	}
	return ""
}

// The ingestion pipeline must answer every protocol error exactly as the
// one-query-at-a-time version did, and leave nothing behind for a rejected event.
func TestIngestProtocolErrors(t *testing.T) {
	db := testutil.DB(t)
	ctx := context.Background()
	hub := NewHub()
	hub.SetAlwaysOn(true)
	ack, err := Hello(ctx, db, hub, M{"type": "hello", "protocol": "arl/1", "service": "svc", "stage": "dev"})
	if err != nil {
		t.Fatal(err)
	}
	sid := ack["session_id"].(string)
	n := 0
	ev := func(run, kind, phase string, data M) M {
		n++
		return M{"type": "event", "event_id": "e" + strings.Repeat("x", n%3) + string(rune('a'+n)), "run_id": run, "event": kind, "phase": phase, "data": data}
	}
	send := func(m M, opts ...IngestOptions) (M, string) {
		o := IngestOptions{Source: "sdk"}
		if len(opts) > 0 {
			o = opts[0]
		}
		r, err := IngestWith(ctx, db, sid, m, o)
		return r, code(err)
	}

	if _, c := send(ev("r1", "input", "input", M{})); c != "run_not_started" {
		t.Fatal("event before run.start:", c)
	}
	start := ev("r1", "run.start", "input", M{"name": "run"})
	first, c := send(start)
	if c != "" || first["duplicate"] != false {
		t.Fatal("run.start:", c, first)
	}
	again, c := send(start)
	if c != "" || again["duplicate"] != true || again["ordinal"] != first["ordinal"] || again["trace_id"] != first["trace_id"] {
		t.Fatal("identical resend must be acknowledged as a duplicate:", c, again)
	}
	changed := ev("r1", "input", "input", M{})
	changed["event_id"] = start["event_id"]
	if _, c := send(changed); c != "event_conflict" {
		t.Fatal("reused event_id:", c)
	}
	if _, c := send(ev("r1", "run.start", "input", M{})); c != "run_exists" {
		t.Fatal("second run.start:", c)
	}
	if _, c := send(ev("r1", "input", "made-up", M{})); c != "unknown_phase" {
		t.Fatal("undeclared phase:", c)
	}
	if _, c := send(ev("r1", "cost.record", "agent", M{"billing_id": "b1", "amount_usd": 0.01})); c != "" {
		t.Fatal("cost.record:", c)
	}
	if _, c := send(ev("r1", "cost.record", "agent", M{"billing_id": "b1", "amount_usd": 0.01})); c != "billing_conflict" {
		t.Fatal("repeated billing_id:", c)
	}
	image := M{"content": []any{M{"type": "image", "artifact": strings.Repeat("a", 64)}}}
	if _, c := send(ev("r1", "input", "input", image)); c != "missing_artifact" {
		t.Fatal("image without artifact:", c)
	}
	if _, c := send(ev("r1", "run.end", "output", M{"status": "completed"})); c != "" {
		t.Fatal("run.end:", c)
	}
	if _, c := send(ev("r1", "output", "output", M{})); c != "run_closed" {
		t.Fatal("event after run.end:", c)
	}
	if _, c := send(ev("r1", "output", "output", M{}), IngestOptions{Source: "otlp", Late: true, Passive: true}); c != "" {
		t.Fatal("late event:", c)
	}

	var count int
	var cost float64
	var status string
	if err := db.Pool.QueryRow(ctx, "SELECT event_count,cost_usd,status FROM arl.traces WHERE id=$1", first["trace_id"]).Scan(&count, &cost, &status); err != nil {
		t.Fatal(err)
	}
	// run.start, cost.record, run.end and the late output; rejected events left no trace.
	if count != 4 || cost != 0.01 || status != "completed" {
		t.Fatal("rollups after rejected events:", count, cost, status)
	}
	var stored int
	_ = db.Pool.QueryRow(ctx, "SELECT count(*) FROM arl.trace_events WHERE trace_id=$1", first["trace_id"]).Scan(&stored)
	if stored != 4 {
		t.Fatal("stored events:", stored)
	}
	var idle int
	_ = db.Pool.QueryRow(ctx, "SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND state LIKE 'idle in transaction%'").Scan(&idle)
	if idle != 0 {
		t.Fatal("a rejected event left a transaction open")
	}
}
