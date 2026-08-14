# Taskmaster

<img src="assets/taskmaster.webp" alt="Taskmaster" width="200"/>

A REST API for tracking tasks inside teams: roles and permissions, a full change
history, cached task listings and an analytics report per team.

**Built with:** Go 1.26, [gin](https://github.com/gin-gonic/gin), MySQL 8.4,
[Valkey](https://valkey.io) 8 ([valkey-go](https://github.com/valkey-io/valkey-go)),
[golang-migrate](https://github.com/golang-migrate/migrate),
[failsafe-go](https://github.com/failsafe-go/failsafe-go),
[CBOR](https://github.com/fxamacker/cbor),
[caarlos0/env](https://github.com/caarlos0/env),
[swaggo](https://github.com/swaggo/swag),
Docker Compose, [Task](https://taskfile.dev) and golangci-lint.

---

## Quick start

```bash
cp .env.example .env
# JWT_SECRET is the only variable you must set
sed -i '' "s/^JWT_SECRET=.*/JWT_SECRET=$(openssl rand -hex 32)/" .env   # macOS
# sed -i "s/^JWT_SECRET=.*/JWT_SECRET=$(openssl rand -hex 32)/" .env    # Linux

task up            # starts mysql, valkey, the migration step and the API
curl localhost:8080/health
```

`task up` starts MySQL and Valkey, runs the migrations in a one-shot container,
and only then starts the API.

- API: <http://localhost:8080>
- Swagger UI: <http://localhost:8080/swagger/index.html> (`/docs` redirects there)
- Generated spec: <http://localhost:8080/swagger/doc.json>

To walk through the whole API against the running stack:

```bash
task smoke     # 59 checks, including every rejection case
```

### Task commands

Install Task with `brew install go-task` or
`go install github.com/go-task/task/v3/cmd/task@latest`. Run `task --list` to see
everything; the ones you need most:

| Command | What it does |
| --- | --- |
| `task up` / `task down` | start / stop the whole stack |
| `task clean` | stop everything and delete the MySQL volume |
| `task logs` | follow the API logs |
| `task run` | run the service on your machine against the containers |
| `task lint` / `task lint:fix` | run golangci-lint |
| `task docs` | regenerate the OpenAPI spec from the code |
| `task migrate:create -- <name>` | create a new migration pair |
| `task migrate:up` / `task migrate:down` / `task migrate:version` | apply / roll back / show the schema version |
| `task test` | unit tests, no external services needed |
| `task test:integration` | integration test for the report, against a real MySQL |
| `task test:all` | both test suites |
| `task check` | format, vet, lint, regenerate docs and run all tests |

---

## Configuration

Everything is read from environment variables into tagged structs
([internal/config/config.go](internal/config/config.go)); see
[.env.example](.env.example) for a full file. `JWT_SECRET` is required, so the
service stops at startup instead of running with an insecure default.

| Variable | Default | Meaning |
| --- | --- | --- |
| `JWT_SECRET` | — (**required**) | HS256 signing key |
| `JWT_TTL` | `24h` | how long a token stays valid |
| `HTTP_ADDR` | `:8080` | listen address |
| `HTTP_READ_TIMEOUT` / `HTTP_WRITE_TIMEOUT` / `HTTP_SHUTDOWN_TIMEOUT` | `15s` / `30s` / `10s` | server timeouts |
| `GIN_MODE` | `release` | gin mode, use `debug` while developing |
| `MYSQL_HOST` / `MYSQL_PORT` | `localhost` / `3306` | database address |
| `MYSQL_USER` / `MYSQL_PASSWORD` / `MYSQL_DATABASE` | `tasks` | database credentials |
| `MYSQL_MAX_OPEN_CONNS` / `MYSQL_MAX_IDLE_CONNS` / `MYSQL_CONN_MAX_LIFETIME` | `25` / `25` / `5m` | connection pool |
| `VALKEY_HOST` / `VALKEY_PORT` / `VALKEY_DB` | `localhost` / `6379` / `0` | cache address |
| `VALKEY_USERNAME` / `VALKEY_PASSWORD` | empty | cache credentials |
| `CACHE_TASKS_TTL` | `5m` | how long a cached task page lives |
| `RATE_LIMIT_ENABLED` / `RATE_LIMIT_REQUESTS` / `RATE_LIMIT_WINDOW` | `true` / `120` / `1m` | request throttling |
| `LOG_LEVEL` | `info` | log level |

---

## Project layout

```
cmd/api            startup: config, wiring, graceful shutdown, API-wide swagger annotations
internal/domain    entities, roles, statuses and errors, with no dependencies
internal/service   business rules: permissions, task lifecycle, history
internal/storage   MySQL repositories, transactions, the report query
internal/cache     Valkey client, task cache, rate limiter, circuit breaker
internal/httpapi   gin router, middleware, handlers, error format
internal/auth      JWT and password hashing
migrations         SQL migration files
docs               generated OpenAPI spec
test/integration   integration test for the report
```

Permissions live in the service layer
([internal/service/access.go](internal/service/access.go)) — handlers do not
repeat them and repositories know nothing about them. A handler reads the
request, calls a service and writes the result; domain errors are translated to
HTTP codes in a single place
([internal/httpapi/response.go](internal/httpapi/response.go)).

---

## Who can do what

| Role | Can |
| --- | --- |
| `owner` (creator) | anything inside their team: invite people, change roles, edit any task, read analytics |
| `admin` | invite people, edit any task, read analytics; cannot change the owner's role |
| `member` | see the team, its tasks, history and comments; create tasks; edit only their own ones |

Task editing in detail:

- the task author, an `admin` and the `owner` can change title, description,
  status and assignee;
- the assignee can only change the status — they cannot hand the task to someone
  else;
- any other member gets `403`;
- a task can only be assigned to a member of the same team.

**Teams are isolated.** Teams, tasks, history, comments and analytics that belong
to someone else answer `404 not_found` rather than `403`, so you cannot use the
status code to find out whether a resource exists. `403` only shows up inside
your own team, when your role is not enough. Listing tasks requires `team_id`
and membership in that team.

---

## How it works

**Transactions.** Creating a team together with its owner membership, and
creating or updating a task together with its history entry, happen atomically.
The transaction travels in the `context`, so a service can combine several
repositories into one unit of work while the repositories stay simple
([internal/storage/mysql/db.go](internal/storage/mysql/db.go)).

**Concurrent updates.** Every task has a `version`. An update reads the row with
`SELECT ... FOR UPDATE`, so the history is always built from the committed state,
and writes it with `UPDATE ... WHERE id = ? AND version = ?`. If somebody else
committed in between, the request fails instead of silently overwriting their
change. Clients can also send the `version` they last read and get the conflict
earlier:

```json
{"error": {"code": "version_conflict", "message": "task was modified by someone else, reload it and retry"}}
```

**Cache.** Task pages are cached in Valkey for 5 minutes. The key covers the team
and every filter (`status`, `assignee_id`, `limit`, `offset`, `cursor`). To drop
them, the service bumps a per-team counter, `tasks:gen:{team_id}`, which is part
of every key — one `INCR` after any task change retires all of that team's pages
at once, with no key scanning.

Pages are stored as CBOR instead of JSON
([internal/cache/codec.go](internal/cache/codec.go)): field names become small
integers and timestamps become unix microseconds. A page of 20 tasks takes
**1760 bytes instead of 5161**, so about 66% less memory and traffic. The storage
format is a separate struct rather than tags on the domain model, so renaming a
field cannot change how already cached entries are decoded.

**When Valkey is down.** Cache calls go through a failsafe-go circuit breaker:
after 5 failures in a row it opens for 15 seconds, then lets a single probe
through. A cache miss is a normal answer and does not count as a failure. The
cache is an optimization, never a dependency — requests simply fall through to
MySQL, and an open circuit saves them from waiting on timeouts.

**Throttling.** Also failsafe-go, one bursty limiter per key: per user for
authenticated endpoints, per IP for the public ones, with idle keys swept out
periodically. The limiter lives in the process, so running several replicas
multiplies the budget by their number. That is the trade-off for not paying a
Valkey round trip on every request; a cluster-wide budget would need a shared
counter.

**Paging.** Both modes work. `limit` / `offset` is the simple one and the
response includes `total`. Every response also carries `next_cursor`: send it
back as `?cursor=` and the next page comes from
`WHERE id < ? ORDER BY id DESC LIMIT ?`, which uses the `(team_id, id)` index and
skips `OFFSET` entirely. Two things get better — a deep page costs the same as
the first one, and rows inserted meanwhile cannot shift the window, so nothing is
duplicated or missed between pages.

A cursor is the base64url of the last row's id plus a fingerprint of the filter
([internal/service/cursor.go](internal/service/cursor.go)). A cursor issued for
one team or filter cannot be replayed against another one — you get `400` instead
of a quietly wrong page. Page size is not part of the fingerprint, so you may
change `limit` while paging. A partial page carries no `next_cursor`, so its
absence means you have reached the end.

```bash
curl -s "$BASE/api/v1/tasks?team_id=$TEAM&limit=20" -H "Authorization: Bearer $TOKEN"
# {"items": [...], "total": 137, "limit": 20, "offset": 0, "next_cursor": "MTE4LjNmYTkxYzdk"}
curl -s "$BASE/api/v1/tasks?team_id=$TEAM&limit=20&cursor=MTE4LjNmYTkxYzdk" -H "Authorization: Bearer $TOKEN"
```

---

## The report

`GET /api/v1/teams/{id}/stats` answers with one SQL statement and one round trip,
with no N+1 ([internal/storage/mysql/stats.go](internal/storage/mysql/stats.go)).
Only the team `owner` and `admin` may read it.

It returns tasks per status, the top 3 assignees by tasks closed in the last 30
days, the average time to close, and comment counts per task.

The query is built from CTEs: `team_tasks` narrows everything down to a single
team once, and every metric is derived from it, so no branch can forget the
`team_id` filter. Inside there are joins with `users`, `GROUP BY`, aggregates
(`COUNT`, `AVG`), date arithmetic (`TIMESTAMPDIFF`, `NOW() - INTERVAL 30 DAY`) and
`JSON_ARRAYAGG` to fold several result sets into one row.

```json
{
  "team_id": 1,
  "tasks_total": 7,
  "tasks_by_status": [{"status": "done", "count": 4}, {"status": "todo", "count": 2}],
  "top_assignees_last_30d": [{"user_id": 3, "name": "Dana Dev", "closed_tasks": 2}],
  "closed_tasks_total": 4,
  "avg_close_seconds": 108000,
  "avg_close_hours": 30,
  "comments_total": 3,
  "comments_by_task": [{"task_id": 1, "title": "Write the migration", "comments": 2}]
}
```

---

## Endpoints

| Method | Path | Description |
| --- | --- | --- |
| `POST` | `/api/v1/register` | create an account |
| `POST` | `/api/v1/login` | log in, get a JWT |
| `GET` | `/api/v1/me` | current user |
| `POST` | `/api/v1/teams` | create a team, you become its owner |
| `GET` | `/api/v1/teams` | teams you belong to |
| `GET` | `/api/v1/teams/{id}` | one team |
| `GET` | `/api/v1/teams/{id}/members` | team members |
| `POST` | `/api/v1/teams/{id}/invite` | add a user (owner / admin) |
| `PUT` | `/api/v1/teams/{id}/members/{user_id}` | change a member's role (owner) |
| `GET` | `/api/v1/teams/{id}/stats` | analytics report (owner / admin) |
| `POST` | `/api/v1/tasks` | create a task |
| `GET` | `/api/v1/tasks?team_id=&status=&assignee_id=&limit=&offset=&cursor=` | list tasks |
| `GET` | `/api/v1/tasks/{id}` | one task |
| `PUT` | `/api/v1/tasks/{id}` | update a task |
| `GET` | `/api/v1/tasks/{id}/history` | change history |
| `POST` | `/api/v1/tasks/{id}/comments` | add a comment |
| `GET` | `/api/v1/tasks/{id}/comments` | list comments |
| `GET` | `/health` | service and dependency check |

Errors always look the same, with `field` present on validation errors:

```json
{"error": {"code": "invalid_request", "message": "is required", "field": "title"}}
```

Codes: `invalid_request` (400), `unauthorized` (401), `forbidden` (403),
`not_found` (404), `already_exists` and `version_conflict` (409),
`rate_limited` (429), `internal_error` (500).

---

## Examples

```bash
BASE=http://localhost:8080

# Sign up and log in
curl -sX POST $BASE/api/v1/register -H 'Content-Type: application/json' \
  -d '{"email":"owner@example.com","name":"Olivia","password":"super-secret"}'

TOKEN=$(curl -sX POST $BASE/api/v1/login -H 'Content-Type: application/json' \
  -d '{"email":"owner@example.com","password":"super-secret"}' | jq -r .token)

# Create a team and invite somebody
TEAM=$(curl -sX POST $BASE/api/v1/teams -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"name":"Platform"}' | jq -r .id)

curl -sX POST $BASE/api/v1/teams/$TEAM/invite -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"email":"dev@example.com","role":"member"}'

# Create a task
TASK=$(curl -sX POST $BASE/api/v1/tasks -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"team_id\":$TEAM,\"title\":\"Ship the report\",\"description\":\"SQL analytics\"}" | jq -r .id)

# List with filters and paging, cached for 5 minutes
curl -s "$BASE/api/v1/tasks?team_id=$TEAM&status=todo&limit=20&offset=0" \
  -H "Authorization: Bearer $TOKEN"

# Update, guarded against a concurrent write
curl -sX PUT $BASE/api/v1/tasks/$TASK -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"status":"done","version":1}'

# History, comments, analytics
curl -s $BASE/api/v1/tasks/$TASK/history  -H "Authorization: Bearer $TOKEN"
curl -sX POST $BASE/api/v1/tasks/$TASK/comments -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"content":"Deployed to staging"}'
curl -s $BASE/api/v1/teams/$TEAM/stats -H "Authorization: Bearer $TOKEN"
```

An update only touches the fields you send; a missing or `null` field is left
alone. The assignee is the one field with three possible meanings, so removing it
is spelled out as `"assignee_id": 0`.

---

## Migrations

Migrations are plain SQL files in [migrations/](migrations/), named
`{timestamp}_{name}.{up|down}.sql` and applied by golang-migrate. The version is
a timestamp, so two branches adding a migration on the same day cannot claim the
same number.

```bash
task migrate:create -- add_task_labels   # writes an up/down pair
task migrate:up                          # apply
task migrate:down                        # roll the last one back
task migrate:version                     # show the current version
```

**The service never migrates by itself.** In Docker Compose that is a separate
one-shot `migrate` container, and the API waits for it through
`depends_on: condition: service_completed_successfully`. At startup the service
only reads `schema_migrations` and refuses to run against a database that has not
been migrated, or one left in a dirty state — a clear message instead of
`table doesn't exist` on the first request. The test database is prepared from
the same files by `task test:db`.

The CLI is pulled in with `go run ...@v4.19.1`, pinned in
[Taskfile.yml](Taskfile.yml) next to the image version used in Compose. As a tool
directive in `go.mod` it would drag drivers for every database it supports
(postgres, mongo, aws, azure) into `go.sum`: 2300 lines instead of 217.

Tables: `users`, `teams`, `team_members` (primary key `team_id + user_id`),
`tasks`, `task_history`, `task_comments`, with foreign keys and indexes for the
listing filters and the report.

---

## API documentation

The spec is generated by swaggo from annotations above the handlers
([internal/httpapi](internal/httpapi)) and one block in
[cmd/api/main.go](cmd/api/main.go) — nothing is written by hand. The result lives
in [docs/](docs/), is compiled into the binary, and `gin-swagger` serves the UI at
`/swagger/index.html`.

```bash
task docs
```

`swag` is wired in as a Go tool, so there is no separate CLI to install. The
generated files are committed, which keeps `go build` and the Docker build from
needing the generator.

---

## Tests and CI

```bash
task test               # unit tests
task test:integration   # report test against MySQL in Docker
task smoke              # end-to-end run against a live stack
```

- **Unit tests** — [internal/service](internal/service): the permission matrix per
  role, the assignee being unable to rename or reassign a task, other teams'
  tasks looking like `404`, `closed_at` being set and cleared, version conflicts
  under a race, and cursor encoding.
- **Integration test** — [test/integration/stats_test.go](test/integration/stats_test.go):
  seeds a fixed dataset in a real MySQL (two teams, tasks with explicit
  `created_at` / `closed_at`, one of them closed 40 days ago) and checks every
  metric of the report, that the neighbouring team's data never leaks in, who may
  read it (`owner` and `admin` yes, `member` 403, outsider 404), and what an empty
  team returns. Without `TEST_MYSQL_DSN` it skips itself, so `go test ./...` stays
  green without a database.
- **Smoke script** — [scripts/smoke.sh](scripts/smoke.sh): 59 checks against a
  running stack, including every 400/401/403/404/409 and a walk through pages with
  a cursor.

Linting is golangci-lint v2, configured in [.golangci.yml](.golangci.yml): the
standard set plus `errorlint`, `gocritic`, `gosec`, `revive`, `bodyclose`,
`noctx`, `nilerr` and a few more, with `gofmt` and `goimports` as formatters. Only
`shadow` and `hugeParam` are turned off, both with a comment saying why.

[GitHub Actions](.github/workflows/ci.yml) runs the build, the unit tests and the
linter on every push and pull request.

---

## License

[GNU General Public License v3.0](LICENSE)
