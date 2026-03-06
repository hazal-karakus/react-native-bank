// seed generates 100 synthetic registration-flow traces and sends them to the
// Sentry frontend project so you can explore realistic performance data without
// having to manually go through the app 100 times.
//
// Trace model (mirrors reactNavigationIntegration behaviour exactly):
//
//   reactNavigationIntegration writes the current traceID into the Sentry scope
//   on every navigate() call.  The navigation transaction closes on screen mount
//   (TTID), but the traceID stays in scope until the NEXT navigate() fires.
//   Any Sentry.startSpan call made between two navigations therefore inherits
//   that traceID and becomes a sibling transaction in the same trace.
//
//   Exception: BalanceScreen has enableTimeToInitialDisplay=true and never calls
//   reportFullyDisplayed(), so its navigation transaction stays open while the
//   useEffect hooks fire — making load-balance and load-transactions child SPANS
//   of the navigation transaction rather than sibling transactions.
//
//   Resulting per-screen trace shapes:
//
//     Trace B  navigation — PhoneNumberScreen
//              ui.action.click — send-otp           ← sibling, same traceID B
//
//     Trace C  navigation — VerificationScreen
//              ui.action.click — verify-otp         ← sibling, same traceID C
//              ui.action.click — resend-otp         ← sibling (flowResend only)
//
//     Trace D  navigation — PersonalDetailsScreen
//              ui.action.click — register           ← sibling, same traceID D
//
//     Trace E  navigation — Balance                 ← root stays open
//                └── ui.load — load-balance         ← child span
//                └── ui.load — load-transactions    ← child span
//
// Usage:
//
//	go run ./cmd/seed
package main

import (
	"context"
	"fmt"
	mrand "math/rand"
	"os"
	"time"

	"github.com/getsentry/sentry-go"
)

var firstNames = []string{
	"Alice", "Bob", "Carol", "David", "Emma", "Frank", "Grace", "Henry",
	"Isabella", "James", "Kate", "Liam", "Mia", "Noah", "Olivia", "Peter",
	"Quinn", "Rachel", "Samuel", "Tara", "Uma", "Victor", "Wendy", "Xavier",
	"Yasmine", "Zoe", "Aaron", "Bella", "Chris", "Diana", "Ethan", "Fiona",
	"George", "Hannah", "Ivan", "Julia", "Kevin", "Laura", "Marcus", "Nina",
}

var lastNames = []string{
	"Smith", "Johnson", "Williams", "Brown", "Jones", "Garcia", "Miller",
	"Davis", "Martinez", "Wilson", "Anderson", "Taylor", "Thomas", "Jackson",
	"White", "Harris", "Martin", "Thompson", "Young", "Lee", "Walker", "Hall",
	"Allen", "King", "Scott", "Green", "Baker", "Adams", "Nelson", "Carter",
}

type flowType string

const (
	flowSmooth      flowType = "smooth"
	flowResend      flowType = "resend_otp"
	flowOTPError    flowType = "otp_error"
	flowSlowBalance flowType = "slow_balance"
)

// ── Entry point ───────────────────────────────────────────────────────────────

func main() {
	client, err := sentry.NewClient(sentry.ClientOptions{
		Dsn:              os.Getenv("SENTRY_FRONTEND_DSN"),
		EnableTracing:    true,
		TracesSampleRate: 1.0,
		ServerName:       "trace-seeder",
	})
	if err != nil {
		panic(fmt.Sprintf("sentry init: %v", err))
	}

	hub := sentry.NewHub(client, sentry.NewScope())
	r := mrand.New(mrand.NewSource(time.Now().UnixNano()))
	flows := buildFlowList(100, r)

	for i, flow := range flows {
		firstName := firstNames[r.Intn(len(firstNames))]
		lastName := lastNames[r.Intn(len(lastNames))]
		fmt.Printf("[%3d/100] %-15s — %s %s\n", i+1, flow, firstName, lastName)
		runFlow(hub, r, firstName, lastName, flow)
		time.Sleep(10 * time.Millisecond)
	}

	hub.Flush(30 * time.Second)
	fmt.Println("\nDone — 100 traces sent to Sentry frontend project.")
}

func buildFlowList(n int, r *mrand.Rand) []flowType {
	list := make([]flowType, n)
	for i := range list {
		switch p := r.Intn(100); {
		case p < 20:
			list[i] = flowSmooth
		case p < 40:
			list[i] = flowResend
		case p < 70:
			list[i] = flowOTPError
		default:
			list[i] = flowSlowBalance
		}
	}
	return list
}

// ── Flow runner ───────────────────────────────────────────────────────────────

func runFlow(hub *sentry.Hub, r *mrand.Rand, firstName, lastName string, flow flowType) {
	cursor := time.Now().Add(-time.Duration(r.Intn(7*24*60)) * time.Minute)

	// WelcomeScreen — standalone trace (no action span follows on this screen)
	cursor, _ = emitScreen(hub, "WelcomeScreen", cursor, ms(r, 80, 200))
	cursor = cursor.Add(ms(r, 2_000, 8_000)) // user reads welcome screen

	// PhoneNumberScreen — send-otp shares this trace (sibling transaction)
	var phoneTrace sentry.TraceID
	cursor, phoneTrace = emitScreen(hub, "PhoneNumberScreen", cursor, ms(r, 80, 150))
	cursor = cursor.Add(ms(r, 5_000, 15_000)) // user types phone number
	cursor = emitAction(hub, phoneTrace, "send-otp",
		"POST http://10.0.2.2:8080/api/v1/auth/send-otp",
		cursor, ms(r, 350, 530), nil)

	// VerificationScreen — verify-otp (and resend-otp) share this trace
	var verifyTrace sentry.TraceID
	cursor, verifyTrace = emitScreen(hub, "VerificationScreen", cursor, ms(r, 80, 150))

	switch flow {

	case flowSmooth:
		cursor = cursor.Add(ms(r, 8_000, 25_000)) // user reads SMS, types OTP
		cursor = emitVerifyOTP(hub, verifyTrace, cursor, ms(r, 280, 430), false)

		var detailsTrace sentry.TraceID
		cursor, detailsTrace = emitScreen(hub, "PersonalDetailsScreen", cursor, ms(r, 80, 150))
		cursor = cursor.Add(ms(r, 20_000, 60_000)) // user fills form
		cursor = emitRegister(hub, detailsTrace, firstName, lastName, cursor, ms(r, 700, 1_100))

		cursor = emitBalanceScreen(hub, r, cursor, false)

	case flowResend:
		cursor = cursor.Add(ms(r, 5_000, 15_000)) // impatient, taps resend
		cursor = emitAction(hub, verifyTrace, "resend-otp",
			"POST http://10.0.2.2:8080/api/v1/auth/send-otp",
			cursor, ms(r, 350, 530),
			func(tx *sentry.Span) { tx.SetTag("resend", "true") })

		cursor = cursor.Add(ms(r, 8_000, 20_000)) // reads new SMS, types OTP
		cursor = emitVerifyOTP(hub, verifyTrace, cursor, ms(r, 280, 430), false)

		var detailsTrace sentry.TraceID
		cursor, detailsTrace = emitScreen(hub, "PersonalDetailsScreen", cursor, ms(r, 80, 150))
		cursor = cursor.Add(ms(r, 20_000, 60_000))
		cursor = emitRegister(hub, detailsTrace, firstName, lastName, cursor, ms(r, 700, 1_100))

		cursor = emitBalanceScreen(hub, r, cursor, false)

	case flowOTPError:
		cursor = cursor.Add(ms(r, 8_000, 25_000))
		cursor = emitVerifyOTP(hub, verifyTrace, cursor, ms(r, 200, 350), true) // 503 error
		cursor = cursor.Add(ms(r, 3_000, 8_000))                                // user reads alert, retries
		cursor = emitVerifyOTP(hub, verifyTrace, cursor, ms(r, 280, 430), false) // retry succeeds

		var detailsTrace sentry.TraceID
		cursor, detailsTrace = emitScreen(hub, "PersonalDetailsScreen", cursor, ms(r, 80, 150))
		cursor = cursor.Add(ms(r, 20_000, 60_000))
		cursor = emitRegister(hub, detailsTrace, firstName, lastName, cursor, ms(r, 700, 1_100))

		cursor = emitBalanceScreen(hub, r, cursor, false)

	case flowSlowBalance:
		cursor = cursor.Add(ms(r, 8_000, 25_000))
		cursor = emitVerifyOTP(hub, verifyTrace, cursor, ms(r, 280, 430), false)

		var detailsTrace sentry.TraceID
		cursor, detailsTrace = emitScreen(hub, "PersonalDetailsScreen", cursor, ms(r, 80, 150))
		cursor = cursor.Add(ms(r, 20_000, 60_000))
		cursor = emitRegister(hub, detailsTrace, firstName, lastName, cursor, ms(r, 700, 1_100))

		cursor = emitBalanceScreen(hub, r, cursor, true)
	}

	_ = cursor
}

// ── Emitters ──────────────────────────────────────────────────────────────────

// emitScreen emits a "navigation" transaction with a fresh traceID and returns
// both the new cursor position and the traceID. The caller passes that traceID to
// the next action emitter so the action becomes a sibling in the same trace —
// mirroring how reactNavigationIntegration propagates trace context through scope.
func emitScreen(hub *sentry.Hub, name string, start time.Time, dur time.Duration) (time.Time, sentry.TraceID) {
	end := start.Add(dur)
	tx := txAt(hub, name, "navigation", start, end)
	traceID := tx.TraceID // capture before Finish() so we can share it

	// navigation.processing — emitted automatically by reactNavigationIntegration
	navProc := childAt(tx, "navigation.processing",
		fmt.Sprintf("Navigation dispatch to screen %s mounted", name),
		start, start.Add(dur*2/3))
	navProc.Finish()

	// Time to initial display span
	ttid := childAt(tx, "ui.load", "Time to initial display",
		start.Add(2*time.Millisecond), end.Add(-5*time.Millisecond))
	ttid.Finish()

	tx.Finish()
	return end, traceID
}

// emitAction emits a ui.action.click transaction as a sibling in an existing trace.
// traceID is the one returned by the preceding emitScreen call.
func emitAction(hub *sentry.Hub, traceID sentry.TraceID, name, httpDesc string,
	start time.Time, httpDur time.Duration, configure func(*sentry.Span)) time.Time {

	end := start.Add(httpDur + randMs(5, 15))
	tx := txInTrace(hub, traceID, name, "ui.action.click", start, end)
	if configure != nil {
		configure(tx)
	}
	child := childAt(tx, "http.client", httpDesc,
		start.Add(2*time.Millisecond), start.Add(2*time.Millisecond).Add(httpDur))
	child.Finish()
	tx.Finish()
	return end
}

// emitVerifyOTP is like emitAction but handles the error case.
func emitVerifyOTP(hub *sentry.Hub, traceID sentry.TraceID, start time.Time, httpDur time.Duration, fail bool) time.Time {
	end := start.Add(httpDur + randMs(5, 15))
	tx := txInTrace(hub, traceID, "verify-otp", "ui.action.click", start, end)

	child := childAt(tx, "http.client",
		"POST http://10.0.2.2:8080/api/v1/auth/verify-otp",
		start.Add(2*time.Millisecond), start.Add(2*time.Millisecond).Add(httpDur))

	if fail {
		child.Status = sentry.SpanStatusInternalError
		tx.Status = sentry.SpanStatusInternalError
		hub.CaptureException(fmt.Errorf("OTP verification failed: upstream auth service returned 503"))
	}
	child.Finish()
	tx.Finish()
	return end
}

func emitRegister(hub *sentry.Hub, traceID sentry.TraceID, firstName, lastName string, start time.Time, httpDur time.Duration) time.Time {
	end := start.Add(httpDur + randMs(5, 15))
	tx := txInTrace(hub, traceID, "register", "ui.action.click", start, end)
	tx.SetTag("user.first_name", firstName)
	tx.SetTag("user.last_name", lastName)
	child := childAt(tx, "http.client",
		"POST http://10.0.2.2:8080/api/v1/auth/register",
		start.Add(2*time.Millisecond), start.Add(2*time.Millisecond).Add(httpDur))
	child.Finish()
	tx.Finish()
	return end
}

// emitBalanceScreen mirrors what actually happens in the real app:
// enableTimeToInitialDisplay:true keeps the navigation transaction open because
// reportFullyDisplayed() is never explicitly called. The useEffect hooks fire
// while the transaction is still active, so load-balance and load-transactions
// become child SPANS of the navigation transaction (not sibling transactions).
func emitBalanceScreen(hub *sentry.Hub, r *mrand.Rand, start time.Time, slow bool) time.Time {
	mountDur := ms(r, 30, 80)
	mountEnd := start.Add(mountDur)

	// load-balance: first useEffect, fires shortly after mount
	lbStart := mountEnd.Add(ms(r, 10, 30))
	lbHttpDur := ms(r, 250, 420)
	if slow {
		lbHttpDur = ms(r, 600, 900)
	}
	lbEnd := lbStart.Add(lbHttpDur + ms(r, 5, 20))

	// load-transactions: second useEffect has `if (loadingBalance) return` —
	// it waits for load-balance to finish before firing.
	ltStart := lbEnd.Add(ms(r, 20, 60))
	listDur := ms(r, 100, 180)
	listEnd := ltStart.Add(listDur)

	// N+1: all individual fetches fire in parallel (Promise.all)
	nCalls := 3 + r.Intn(6)
	type callSpan struct {
		start, end time.Time
		id         string
	}
	calls := make([]callSpan, nCalls)
	maxCallEnd := listEnd
	for i := range calls {
		cs := listEnd.Add(time.Duration(r.Intn(20)) * time.Millisecond)
		callDur := ms(r, 300, 580)
		if slow {
			callDur = ms(r, 450, 750)
		}
		calls[i] = callSpan{start: cs, end: cs.Add(callDur), id: fakeUUID(r)}
		if calls[i].end.After(maxCallEnd) {
			maxCallEnd = calls[i].end
		}
	}
	ltEnd := maxCallEnd.Add(ms(r, 5, 20))

	// Navigation transaction spans the full lifecycle (mount → data fully loaded)
	txEnd := ltEnd.Add(ms(r, 20, 50))
	tx := txAt(hub, "Balance", "navigation", start, txEnd)

	// navigation.processing
	navProc := childAt(tx, "navigation.processing",
		"Navigation dispatch to screen Balance mounted",
		start, mountEnd)
	navProc.Finish()

	// ui.load — load-balance (child of nav tx, not its own trace)
	lbSpan := childAt(tx, "ui.load", "load-balance", lbStart, lbEnd)
	if slow {
		lbSpan.SetTag("slow", "true")
	}
	lbHttp := childAt(lbSpan, "http.client",
		"GET http://10.0.2.2:8080/api/v1/account/balance",
		lbStart.Add(2*time.Millisecond), lbStart.Add(2*time.Millisecond).Add(lbHttpDur))
	lbHttp.Finish()
	lbSpan.Finish()

	// ui.load — load-transactions (child of nav tx)
	ltSpan := childAt(tx, "ui.load", "load-transactions", ltStart, ltEnd)
	if slow {
		ltSpan.SetTag("slow", "true")
	}
	lcHttp := childAt(ltSpan, "http.client",
		"GET http://10.0.2.2:8080/api/v1/account/transactions",
		ltStart.Add(2*time.Millisecond), listEnd)
	lcHttp.Finish()
	for _, c := range calls {
		child := childAt(ltSpan, "http.client",
			"GET http://10.0.2.2:8080/api/v1/account/transactions/"+c.id,
			c.start, c.end)
		if slow {
			child.SetTag("db.plan", "Seq Scan on transactions")
		}
		child.Finish()
	}
	ltSpan.Finish()

	tx.Finish()
	return txEnd
}

// ── SDK helpers ───────────────────────────────────────────────────────────────

// txAt creates a root transaction with a fresh traceID and custom timestamps.
func txAt(hub *sentry.Hub, name, op string, start, end time.Time) *sentry.Span {
	ctx := sentry.SetHubOnContext(context.Background(), hub)
	tx := sentry.StartTransaction(ctx, name,
		sentry.WithOpName(op),
		sentry.WithTransactionSource(sentry.SourceCustom),
	)
	tx.StartTime = start
	tx.EndTime = end
	return tx
}

// txInTrace creates a root transaction that shares an existing traceID —
// making it a sibling of the navigation transaction in the same Sentry trace.
func txInTrace(hub *sentry.Hub, traceID sentry.TraceID, name, op string, start, end time.Time) *sentry.Span {
	tx := txAt(hub, name, op, start, end)
	tx.TraceID = traceID // override BEFORE any StartChild calls
	return tx
}

// childAt creates a child span with custom timestamps.
// EndTime is pre-set so Finish() won't override it with time.Now().
func childAt(parent *sentry.Span, op, description string, start, end time.Time) *sentry.Span {
	child := parent.StartChild(op)
	child.Description = description
	child.StartTime = start
	child.EndTime = end
	return child
}

// fakeUUID returns a random UUID-shaped string (matches real transaction IDs).
func fakeUUID(r *mrand.Rand) string {
	b := make([]byte, 16)
	for i := range b {
		b[i] = byte(r.Intn(256))
	}
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ms returns a random duration in [minMs, maxMs] ms using the caller's Rand.
func ms(r *mrand.Rand, minMs, maxMs int) time.Duration {
	return time.Duration(minMs+r.Intn(maxMs-minMs+1)) * time.Millisecond
}

// randMs is a convenience variant for call sites where passing r is awkward.
var _r = mrand.New(mrand.NewSource(time.Now().UnixNano()))

func randMs(minMs, maxMs int) time.Duration {
	return time.Duration(minMs+_r.Intn(maxMs-minMs+1)) * time.Millisecond
}
