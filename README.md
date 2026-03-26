# Leaderboard API

A high-performance leaderboard service built with Go, Redis, and PostgreSQL.

---

## Why Redis ZSET?

Redis Sorted Sets are backed by a **skip list** — a sorted data structure that supports O(log N) insertion, rank lookup, and range queries. Each node tracks how many elements it skips, so `ZRANK` walks directly to the target without scanning from the start.

For a leaderboard this translates to:

| Operation                        | Complexity |
|----------------------------------|------------|
| `ZADD`: set/update score         | O(log N) |
| `ZRANK`: get user's rank         | O(log N) |
| `ZRANGE`: fetch surrounding window | O(log N + M) |

The alternative a PostgreSQL `RANK() OVER` window function is powerful for analytics but runs over the full table on every request.

See: [topfreegames/podium](https://github.com/topfreegames/podium) · [Redis Leaderboard Tutorial](https://redis.io/tutorials/howtos/leaderboard/)

---

## Stack

| Layer | Technology |
|-------|------------|
| Language | Go 1.25 |
| HTTP Router | [go-chi/chi v5](https://github.com/go-chi/chi) |
| PostgreSQL driver | [jackc/pgx v5](https://github.com/jackc/pgx) |
| Redis client | [redis/go-redis v9](https://github.com/redis/go-redis) |
| Migrations | [pressly/goose v3](https://github.com/pressly/goose) |
| Config | [joho/godotenv](https://github.com/joho/godotenv) |
| IDs | [google/uuid](https://github.com/google/uuid) |

---

## Getting Started

### Prerequisites

- Docker & Docker Compose

### Run

```bash
cp .env.example .env
docker compose up --build
```

The API starts on `http://localhost:8080`. PostgreSQL migrations are applied automatically on startup.

## API

### Boards

```
POST   /boards                  — create board
GET    /boards                  — list boards
GET    /boards/{boardId}        — get board
```

### Scores

```
POST   /boards/{boardId}/scores                              — set score
GET    /boards/{boardId}/scores?n=10                        — top-N
GET    /boards/{boardId}/scores/{userId}/surroundings?n=5   — surroundings
POST   /boards/{boardId}/mock?n=1000                        — seed mock data
```

---

## Scheduler

The reset worker (`internal/worker/scheduler.go`) uses a **self-scheduling, single-timer** design instead of a fixed polling interval. On startup it queries the database for the board with the earliest `next_reset_at` and arms a single `time.AfterFunc` to fire at exactly that moment. When the timer fires it resets all due boards, then immediately calls `Update()` to re-arm for the next deadline so the process sleeps for precisely the right duration rather than waking up on a fixed tick and doing nothing most of the time.

A generation counter guards against stale callbacks racing with `Stop()` or a concurrent reschedule. Behind the timer, a pool of worker goroutines drains a buffered job channel so multiple boards due at the same instant are reset in parallel without blocking the timer callback.

---

## Production Considerations

### Distributed Scheduler

The reset worker (`internal/worker/scheduler.go`) runs as an in-memory timer inside the API process. This has two failure modes in production:

- **Single point of failure**: if the instance crashes or restarts mid-cycle, the scheduled reset is lost.
- **Double processing**: running multiple replicas means every instance fires the reset simultaneously, corrupting the leaderboard state.

A production-grade solution would be either:
- Protect the reset job with a **Redis-based distributed lock** (Redlock) so only one instance executes it at a time.
- Extract the job entirely from the API and run it as a **Kubernetes CronJob** (or equivalent), keeping the API stateless.

### Write Atomicity (Redis + PostgreSQL)

`SetScore` writes to Redis first, then upserts to PostgreSQL. If the PostgreSQL write fails, Redis holds a newer score than the database a silent inconsistency with no automatic recovery.

Options to address this at production scale:

- **Postgres-first**: write to PostgreSQL first, then update Redis. A failed Redis write is recoverable (Redis can be rehydrated from Postgres on startup); the reverse is not.
- **Outbox pattern**: write the score inside a PostgreSQL transaction alongside an outbox event; a separate worker publishes it to Redis. Guarantees at-least-once delivery and makes the Postgres record the source of truth.

