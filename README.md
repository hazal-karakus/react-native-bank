# React Native Bank

A full-stack mobile banking demo built with **Expo / React Native** and a **Go / Gin** backend. The primary purpose of this project is to demonstrate end-to-end Sentry instrumentation — session replays, distributed traces, error capture, and performance monitoring — across a real mobile + API stack.

---

## Stack

| Layer | Technology |
|-------|-----------|
| Frontend | Expo SDK 52, React Native 0.76, TypeScript |
| Navigation | React Navigation v6 (native stack) |
| Backend | Go 1.22, Gin v1.9.1 |
| Storage | In-memory store (no database) |
| Observability | Sentry (`@sentry/react-native` + `sentry-go`) |

---

## Project Structure

```
bank/
├── backend/
│   ├── cmd/
│   │   ├── server/main.go          ← API server (port 8080)
│   │   └── seed/main.go            ← Trace seeder (generates 100 synthetic traces)
│   ├── internal/
│   │   ├── handlers/
│   │   │   ├── auth.go             ← SendOTP, VerifyOTP, Register
│   │   │   ├── account.go          ← GetBalance
│   │   │   ├── transaction.go      ← ListTransactionIDs, GetTransactionByID
│   │   │   └── tunnel.go           ← Sentry envelope proxy
│   │   ├── middleware/
│   │   │   ├── auth.go             ← Bearer token middleware
│   │   │   └── sentry.go           ← Hub-to-context bridge
│   │   ├── models/models.go
│   │   └── store/memory.go
│   ├── .env.example
│   └── go.mod
└── frontend/
    ├── App.tsx                     ← Sentry.init + Sentry.wrap
    ├── src/
    │   ├── navigation/AppNavigator.tsx   ← reactNavigationIntegration
    │   ├── screens/
    │   │   ├── WelcomeScreen.tsx
    │   │   ├── PhoneNumberScreen.tsx     ← custom span: send-otp
    │   │   ├── VerificationScreen.tsx    ← custom spans: verify-otp, resend-otp
    │   │   ├── PersonalDetailsScreen.tsx ← custom span: register
    │   │   └── BalanceScreen.tsx         ← custom spans: load-balance, load-transactions
    │   ├── services/api.ts               ← trace header propagation
    │   └── types/index.ts
    ├── .env.example
    └── package.json
```

---

## Setup

### 1. Environment variables

**Backend** — copy and fill in your values:

```bash
cp backend/.env.example backend/.env
```

```
SENTRY_DSN=https://<key>@<org>.ingest.us.sentry.io/<project-id>
SENTRY_FRONTEND_DSN=https://<key>@<org>.ingest.us.sentry.io/<project-id>
SENTRY_INGEST_HOST=<org>.ingest.us.sentry.io
```

**Frontend** — copy and fill in your values:

```bash
cp frontend/.env.example frontend/.env
```

```
EXPO_PUBLIC_SENTRY_DSN=https://<key>@<org>.ingest.us.sentry.io/<project-id>
```

**Android Sentry plugin** — copy and fill in your values:

```bash
cp frontend/android/sentry.properties.example frontend/android/sentry.properties
```

### 2. Install dependencies

```bash
# Backend
cd backend && go mod tidy

# Frontend
cd frontend && npm install
```

### 3. Run

```bash
# Backend (source env first)
cd backend && source .env && go run ./cmd/server

# Frontend (Android emulator)
cd frontend && npx expo start --android
```

---

## Auth Flow

```
WelcomeScreen
    → PhoneNumberScreen   (enter phone → POST /auth/send-otp)
    → VerificationScreen  (enter OTP → POST /auth/verify-otp)
        note: first attempt always fails (demo error story)
    → PersonalDetailsScreen (fill profile → POST /auth/register)
    → BalanceScreen        (GET /account/balance + GET /account/transactions N+1)
```

OTP is always `123456` in development. The `dev_otp` field is included in the `send-otp` response.

---

## API Reference

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| POST | `/api/v1/auth/send-otp` | — | Issues dummy OTP, returns `dev_otp` |
| POST | `/api/v1/auth/verify-otp` | — | Verifies OTP, returns Bearer token |
| POST | `/api/v1/auth/register` | Bearer | Saves profile, creates account with $1,000 |
| GET | `/api/v1/account/balance` | Bearer | Returns user + account info |
| GET | `/api/v1/account/transactions` | Bearer | Returns transaction IDs only (intentional N+1) |
| GET | `/api/v1/account/transactions/:id` | Bearer | Returns full transaction details (slow query) |

---

## Sentry Configuration

### Envelope proxy architecture

The Android emulator cannot reach the Sentry ingest host directly. Instead, the frontend DSN points at the Go backend (`http://<key>@10.0.2.2:8080/<projectId>`). The backend has two forwarding mechanisms:

- **`SentryIngestProxy`** — serves `POST /api/:projectId/envelope/`. Used by both the native OkHttp transport and the JS fetch transport. Rewrites the DSN host in the envelope header before forwarding to the real Sentry ingest.
- **`TunnelSentry`** — legacy `POST /tunnel` endpoint. Extracts the destination host from the envelope's DSN field and forwards accordingly. Kept for backward compatibility.

---

### Frontend instrumentation (`@sentry/react-native`)

#### Automatic

| What | Where | How it works |
|------|-------|-------------|
| SDK init + error boundary | `App.tsx` | `Sentry.init()` + `Sentry.wrap(App)` captures unhandled JS errors and sets global SDK options |
| Session replays | `App.tsx` | `mobileReplayIntegration()` — records 100% of sessions and 100% of sessions that contain errors |
| Screen navigation transactions | `AppNavigator.tsx` | `reactNavigationIntegration({ enableTimeToInitialDisplay: true })` creates a `navigation` transaction per screen change, with `navigation.processing` and `ui.load` (TTID) child spans |
| HTTP client tracing | `App.tsx` | `httpClientIntegration` captures failed requests (5xx) to `10.0.2.2` as breadcrumbs and attaches them to the active transaction |

#### Custom

| What | Where | Why it was needed |
|------|-------|------------------|
| `send-otp` span | `PhoneNumberScreen.tsx` | Wraps the `sendOTP` fetch call so the outgoing HTTP span has a named parent in the trace waterfall |
| `verify-otp` span | `VerificationScreen.tsx` | Same reason; also propagates the error status to the frontend span when the backend returns a 503 |
| `resend-otp` span | `VerificationScreen.tsx` | Separate named span so resend latency can be compared against initial send in Sentry Performance |
| `register` span | `PersonalDetailsScreen.tsx` | Names the registration action for p50/p95 tracking |
| `load-balance` span | `BalanceScreen.tsx` | The navigation transaction closes on mount before the `useEffect` fetch fires. Without this wrapper, the `http.client` span has no parent and is dropped from the trace |
| `load-transactions` span | `BalanceScreen.tsx` | Groups all N+1 fetches under one named parent so Sentry can detect the repeated pattern. Without it, the calls appear as flat siblings with no relationship |
| `captureException` | `BalanceScreen.tsx` | Fires when the "Send" quick action is tapped — intentional error to demonstrate error capture in the UI |
| Distributed trace headers | `api.ts` | React Native's XHR bridge drops `setRequestHeader` calls from the SDK's auto-instrumentation. `getTraceData()` is called manually and `sentry-trace` + `baggage` headers are injected into every `fetch` call to keep frontend and backend spans in the same trace |

---

### Backend instrumentation (`sentry-go`)

#### Automatic

| What | Where | How it works |
|------|-------|-------------|
| SDK init + tracing | `cmd/server/main.go` | `sentry.Init()` with `EnableTracing: true` and `TracesSampleRate: 1.0` |
| Per-request transactions | `cmd/server/main.go` | `sentrygin.New()` middleware creates an `http.server` transaction for every request and reads incoming `sentry-trace` / `baggage` headers to continue the distributed trace from the frontend |
| Hub-to-context bridge | `middleware/sentry.go` | `SentryContextBridge()` copies the Sentry hub from the gin context onto `c.Request.Context()`, allowing handlers to call `sentry.StartSpan(c.Request.Context(), …)` without touching gin directly |

#### Custom

| What | Where | Spans created |
|------|-------|--------------|
| `auth.send_otp` | `handlers/auth.go` | Root handler span + `db.query` (user lookup), `db.query` (user save), `http.client` (SMS gateway simulation) |
| `auth.verify_otp` | `handlers/auth.go` | Root handler span + `db.query` (user lookup), `cache.get` (OTP Redis lookup), `token.generate` (HMAC signing), `db.query` (token save). First attempt deliberately captures an exception via the request-scoped hub with `error.source` and `error.type` tags |
| `auth.register` | `handlers/auth.go` | Root handler span + `db.query` (save user), `http.client` (KYC verification), `http.client` (core-banking ledger), `db.query` (save account), `db.query` (bulk transaction seed) |
| `account.get_balance` | `handlers/account.go` | Root handler span + `db.query` (account lookup), `http.client` (risk engine assessment), `http.client` (FX rate fetch) |
| `transaction.list_ids` | `handlers/transaction.go` | Root handler span + `db.query` (resolve account), `db.query` (fetch IDs) |
| `transaction.get_by_id` | `handlers/transaction.go` | Root handler span + `db.query` tagged with `db.plan: Seq Scan`, `db.slow_query: true`, `db.rows_examined: 50000` to simulate a missing-index performance issue |

---

### Distributed tracing

Every user action produces a single trace that spans both the frontend and backend:

```
[Frontend] navigation transaction (reactNavigationIntegration)
    └── [Frontend] ui.action.click — e.g. "send-otp" (Sentry.startSpan)
            └── [Frontend] http.client — POST /auth/send-otp
                    └── [Backend] http.server — POST /auth/send-otp (sentrygin)
                            ├── db.query — SELECT user
                            ├── db.query — INSERT user
                            └── http.client — SMS gateway
```

The `sentry-trace` and `baggage` headers carry the trace context from the frontend fetch call into the backend handler. `sentrygin` reads these headers automatically and continues the same trace, so all spans appear in a single waterfall in Sentry.

---

## Trace Seeder

`backend/cmd/seed` generates 100 synthetic registration-flow traces and sends them directly to the Sentry frontend project. Useful for populating Sentry with realistic performance data without manually running through the app.

```bash
cd backend && source .env && go run ./cmd/seed
```

Four flow variants are seeded: `smooth`, `resend_otp`, `otp_error`, and `slow_balance`.
