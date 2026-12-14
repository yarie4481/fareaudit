# FareAudit

AI trip dispute and fare audit analyst for ride-hailing.

Built for **Brain3 Level 1** (Yared Wubie). Uses **synthetic Addis Ababa data only** — no real passengers or company data.

## What it does

1. **Checks every trip** in Go (distance, GPS jumps, fare, duration)
2. **Gemini investigates** flagged trips with tools (route, weather, policy, history)
3. **Operator / supervisor approves** before money moves
4. **Double-entry ledger** posts refunds; **Telegram** notifies the passenger

## Stack

| Layer | Tech |
|---|---|
| API | Go (Gin, GORM), PostgreSQL job queue |
| UI | Next.js + Leaflet |
| AI | Gemini (`gemini-3.5-flash-lite`) function calling |
| Routing / weather | OSRM · Open-Meteo |
| Messaging | Telegram bot · optional Gmail SMTP |

## Quick start

### 1. Database

```bash
docker compose up -d
```

Postgres listens on **localhost:5435**.

### 2. Environment

```bash
cp .env.example .env
# Fill: GEMINI_API_KEY, TELEGRAM_BOT_TOKEN (optional), SMTP_* (optional)

cp frontend/.env.example frontend/.env.local
```

Never commit `.env` or `frontend/.env.local`.

### 3. Backend

```bash
cd backend
go run ./cmd/server
```

API: http://127.0.0.1:18080 · health: http://127.0.0.1:18080/health

### 4. Frontend

```bash
cd frontend
npm install
npm run dev
```

UI: http://localhost:3000

## Demo logins

| Email | Password | Role |
|---|---|---|
| `operator@fareaudit.local` | `operator123` | operator |
| `supervisor@fareaudit.local` | `supervisor123` | supervisor |

## Demo path (5 minutes)

1. **Simulator** → fault `wrong_fare` → Generate
2. **Inbox** → open a `pending_approval` case → show map + agent steps → **Approve**
3. **Telegram** → send `My fare was too high` (or include a `SIM-...` trip code)
4. Open that case → **Approve** → passenger gets a bot message: `Case #N update: Approved...`

If the case says **supervisor**, log out and sign in as the supervisor account.

## Architecture (short)

- Deterministic checks never invent money amounts
- Gemini proposes cause / policy / actions; humans approve
- Autonomy: small operator cases vs supervisor (e.g. large refund / review driver)
- After approve: ledger execute + Telegram (and email if SMTP works)

## Useful API extras

| Endpoint | Purpose |
|---|---|
| `POST /api/eval/runs` | Eval accuracy |
| `POST /api/patterns/run` | Repeat-offender patterns |
| `POST /api/digest/run` | Ops digest |
| `GET /api/jobs/failed` | Failed background jobs |

## Privacy

Synthetic trips and demo users only. Do not load real ride-hailing dumps into this repo.

## License

Source submitted for Brain3 Level 1 evaluation.
