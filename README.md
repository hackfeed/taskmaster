# Taskmaster

<img src="assets/taskmaster.webp" alt="Taskmaster" width="200"/>

REST API для управления задачами внутри команд: ролевая модель, история изменений,
кеширование списка задач и SQL-отчёт по команде.

Тестовое задание на позицию Go-разработчика в «МКК Базис».

**Стек:** Go 1.26, [gin](https://github.com/gin-gonic/gin), MySQL 8.4,
[Valkey](https://valkey.io) 8 ([valkey-go](https://github.com/valkey-io/valkey-go)),
[golang-migrate](https://github.com/golang-migrate/migrate) для миграций,
[failsafe-go](https://github.com/failsafe-go/failsafe-go) для circuit breaker и rate limiter,
[CBOR](https://github.com/fxamacker/cbor) как формат хранения кеша,
[caarlos0/env](https://github.com/caarlos0/env) для конфигурации,
[swaggo](https://github.com/swaggo/swag) для генерации OpenAPI,
Docker Compose, [Task](https://taskfile.dev) и golangci-lint.

---

## Быстрый старт

```bash
cp .env.example .env
# JWT_SECRET — единственная обязательная переменная
sed -i '' "s/^JWT_SECRET=.*/JWT_SECRET=$(openssl rand -hex 32)/" .env   # macOS
# sed -i "s/^JWT_SECRET=.*/JWT_SECRET=$(openssl rand -hex 32)/" .env    # Linux

task up            # docker compose up -d --build: mysql + valkey + migrate + api
curl localhost:8080/health
```

`task up` поднимает MySQL и Valkey, прогоняет миграции одноразовым сервисом
`migrate` и только после его успешного завершения стартует API — сервис сам
миграции не применяет (см. [Миграции](#миграции)).

- API: <http://localhost:8080>
- Swagger UI: <http://localhost:8080/swagger/index.html> (или `/docs` — редирект туда же)
- Сгенерированная спека: <http://localhost:8080/swagger/doc.json>

Полный сценарий использования (59 проверок, включая все запреты доступа):

```bash
task smoke     # ./scripts/smoke.sh
```

### Команды Task

`task` ставится как `brew install go-task` или `go install github.com/go-task/task/v3/cmd/task@latest`.
`task --list` покажет всё; основное:

| Команда | Что делает |
| --- | --- |
| `task up` / `task down` | поднять / остановить весь стек |
| `task clean` | остановить и удалить том MySQL |
| `task logs` | логи API |
| `task run` | запустить сервис на хосте против контейнерных зависимостей |
| `task lint` / `task lint:fix` | golangci-lint |
| `task docs` | пересобрать OpenAPI из аннотаций swaggo |
| `task migrate:create -- <name>` | создать пару файлов миграции |
| `task migrate:up` / `task migrate:down` / `task migrate:version` | накатить / откатить / посмотреть версию схемы |
| `task test` | юнит-тесты (`-race`), без внешних зависимостей |
| `task test:integration` | интеграционный тест SQL-отчёта на реальной MySQL |
| `task test:all` | всё вместе |
| `task check` | формат, `go vet`, линтер, генерация доков и все тесты |

---

## Конфигурация

Хардкода нет: конфигурация разбирается из окружения через `caarlos0/env` —
структуры с тегами `env` / `envDefault` и префиксами по секциям
([internal/config/config.go](internal/config/config.go)), пример — в [.env.example](.env.example).
`JWT_SECRET` помечен как `required,notEmpty`, поэтому сервис не стартует с пустым
секретом вместо того, чтобы молча взять небезопасное значение по умолчанию.

| Переменная | По умолчанию | Назначение |
| --- | --- | --- |
| `JWT_SECRET` | — (**обязательна**) | ключ подписи HS256 |
| `JWT_TTL` | `24h` | срок жизни токена |
| `HTTP_ADDR` | `:8080` | адрес HTTP-сервера |
| `HTTP_READ_TIMEOUT` / `HTTP_WRITE_TIMEOUT` / `HTTP_SHUTDOWN_TIMEOUT` | `15s` / `30s` / `10s` | таймауты |
| `GIN_MODE` | `release` | режим gin (`debug` для локальной отладки) |
| `MYSQL_HOST` / `MYSQL_PORT` | `localhost` / `3306` | адрес MySQL |
| `MYSQL_USER` / `MYSQL_PASSWORD` / `MYSQL_DATABASE` | `tasks` | доступ к БД |
| `MYSQL_MAX_OPEN_CONNS` / `MYSQL_MAX_IDLE_CONNS` / `MYSQL_CONN_MAX_LIFETIME` | `25` / `25` / `5m` | пул соединений |
| `VALKEY_HOST` / `VALKEY_PORT` / `VALKEY_DB` | `localhost` / `6379` / `0` | адрес Valkey |
| `VALKEY_USERNAME` / `VALKEY_PASSWORD` | пусто | аутентификация Valkey |
| `CACHE_TASKS_TTL` | `5m` | TTL кеша списка задач |
| `RATE_LIMIT_ENABLED` / `RATE_LIMIT_REQUESTS` / `RATE_LIMIT_WINDOW` | `true` / `120` / `1m` | ограничение частоты запросов |
| `LOG_LEVEL` | `info` | уровень структурированных логов |

---

## Структура проекта

```
cmd/api            точка входа: конфиг, зависимости, graceful shutdown, общие аннотации swaggo
internal/domain    сущности, роли, статусы, ошибки — без зависимостей
internal/service   бизнес-логика: права доступа, жизненный цикл задачи, история
internal/storage   репозитории MySQL, транзакции, единый SQL-запрос отчёта
internal/cache     Valkey: кеш списка задач, rate limiter, circuit breaker
internal/httpapi   gin: роутер, middleware, хендлеры с аннотациями swaggo, формат ошибок
internal/auth      JWT и bcrypt
migrations         SQL-миграции golang-migrate (up/down), применяются отдельным шагом
docs               сгенерированная swaggo спека (docs.go, swagger.json, swagger.yaml)
test/integration   интеграционный тест SQL-отчёта
```

Права доступа живут в сервисном слое ([internal/service/access.go](internal/service/access.go)),
хендлеры их не дублируют, репозитории о них не знают. Хендлер только разбирает запрос,
зовёт сервис и отдаёт результат: маппинг доменных ошибок в HTTP-коды — одно место
([internal/httpapi/response.go](internal/httpapi/response.go)).

---

## Модель доступа

| Роль | Возможности |
| --- | --- |
| `owner` (создатель) | всё внутри своей команды: приглашать, менять роли, редактировать любые задачи, смотреть аналитику |
| `admin` | приглашать участников, редактировать любые задачи, смотреть аналитику; не может изменить роль создателя |
| `member` | видит команду, её задачи, историю и комментарии; создаёт задачи; редактирует только свои (как автор — полностью, как исполнитель — только статус) |

Правила редактирования задачи ([internal/service/task.go](internal/service/task.go)):

- автор задачи, `owner`, `admin` — меняют название, описание, статус, исполнителя;
- исполнитель — только статус (переназначить задачу на другого он не может);
- остальные участники команды — `403`;
- исполнителем можно назначить только участника той же команды.

**Изоляция команд.** Чужие команды, задачи, история, комментарии и аналитика отдают
`404 not_found`, а не `403`: так по коду ответа нельзя проверить существование
чужого ресурса. `403` возвращается только внутри своей команды — когда прав не хватает.
`GET /api/v1/tasks` требует `team_id` и проверку членства.

---

## Надёжность

**Транзакции.** Создание команды вместе с membership создателя, создание задачи вместе
с первой записью истории, обновление задачи вместе с диффом истории — атомарны.
Транзакция передаётся через `context`, поэтому сервис комбинирует несколько
репозиториев в одну единицу работы, а репозитории остаются простыми
([internal/storage/mysql/db.go](internal/storage/mysql/db.go)).

**Конкурентные обновления.** У задачи есть `version`. При обновлении строка читается
через `SELECT ... FOR UPDATE` (история всегда строится от актуального состояния), а
`UPDATE ... WHERE id = ? AND version = ?` увеличивает версию. Если между чтением и
записью прошёл чужой коммит — `409 version_conflict` вместо потерянного изменения.
Клиент может передать `version` в теле запроса и получить конфликт ещё раньше:

```json
{"error": {"code": "version_conflict", "message": "task was modified by someone else, reload it and retry"}}
```

**Кеш.** Список задач кешируется в Valkey на 5 минут; ключ включает команду и все
фильтры (`status`, `assignee_id`, `limit`, `offset`, `cursor`). Инвалидация — через счётчик
поколения команды `tasks:gen:{team_id}`, который входит в ключ: одна операция `INCR`
после любого изменения задач разом обесценивает все страницы команды, без `SCAN` по
ключам.

Хранится не JSON, а CBOR ([internal/cache/codec.go](internal/cache/codec.go)):
имена полей заменены целочисленными ключами (`keyasint`), время — unix-микросекундами.
На странице из 20 задач это **1760 байт против 5161** в JSON, то есть −66% памяти
Valkey и трафика к нему. Формат хранения описан отдельной структурой, а не тегами на
доменной модели: переименование поля или JSON-ключа не должно менять раскодирование
уже лежащих в кеше записей. Номера ключей — append-only.

**Отказоустойчивость.** Вызовы Valkey обёрнуты в circuit breaker из
[failsafe-go](https://github.com/failsafe-go/failsafe-go): 5 подряд ошибок открывают
цепь на 15 секунд, дальше пропускается пробный запрос. Промах кеша ошибкой не
считается и цепь не открывает. Кеш — оптимизация, а не зависимость: при недоступности
Valkey запрос просто идёт в MySQL, а открытая цепь избавляет от ожидания таймаутов.

**Rate limiting.** Тоже failsafe-go (`ratelimiter`, bursty): по лимитеру на ключ —
на пользователя для авторизованных ручек и на IP для публичных, с ленивой чисткой
неактивных ключей. Лимитер внутрипроцессный: при нескольких репликах бюджет
умножается на их число — это плата за то, что на каждый запрос больше не ходим в
Valkey. Для общего на кластер бюджета нужен разделяемый счётчик.

**Пагинация.** Поддерживаются оба режима. `limit`/`offset` — как в примере из ТЗ,
плюс `total` в ответе. Рядом с ними ответ содержит `next_cursor`: передав его
обратно в `?cursor=`, клиент получает следующую страницу через
`WHERE id < ? ORDER BY id DESC LIMIT ?` — по индексу `(team_id, id)`, без `OFFSET`.
Разница видна на двух вещах: глубокая страница стоит столько же, сколько первая
(MySQL не перелистывает пропускаемые строки), и параллельные вставки не сдвигают
окно, поэтому строки не задваиваются и не теряются между страницами.

Курсор — base64url от `id` последней строки и отпечатка фильтра
([internal/service/cursor.go](internal/service/cursor.go)): курсор, выданный для
одной команды или одного набора фильтров, нельзя применить к другому — придёт
`400 invalid_request` вместо тихо неправильной выборки. Размер страницы менять
можно, он в отпечаток не входит. `next_cursor` не отдаётся на неполной странице,
то есть его отсутствие означает конец списка.

```bash
curl -s "$BASE/api/v1/tasks?team_id=$TEAM&limit=20" -H "Authorization: Bearer $TOKEN"
# {"items": [...], "total": 137, "limit": 20, "offset": 0, "next_cursor": "MTE4LjNmYTkxYzdk"}
curl -s "$BASE/api/v1/tasks?team_id=$TEAM&limit=20&cursor=MTE4LjNmYTkxYzdk" -H "Authorization: Bearer $TOKEN"
```

---

## SQL-отчёт

`GET /api/v1/teams/{id}/stats` — один запрос, один round-trip, без N+1
([internal/storage/mysql/stats.go](internal/storage/mysql/stats.go)).

Метрики: задачи по статусам, топ-3 исполнителя по закрытым задачам за 30 дней,
среднее время закрытия, количество комментариев по задачам команды.

Запрос построен на CTE: `team_tasks` один раз ограничивает выборку одной командой,
все остальные метрики считаются от неё, поэтому фильтр по `team_id` невозможно
потерять в одной из веток. Внутри — `JOIN` с `users`, `GROUP BY`, агрегаты
(`COUNT`, `AVG`), работа с датами (`TIMESTAMPDIFF`, `NOW() - INTERVAL 30 DAY`) и
`JSON_ARRAYAGG` для сборки нескольких наборов строк в одну строку ответа.
Доступ — только `owner` и `admin` команды.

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

## Эндпоинты

| Метод | Путь | Описание |
| --- | --- | --- |
| `POST` | `/api/v1/register` | регистрация |
| `POST` | `/api/v1/login` | аутентификация, выдача JWT |
| `GET` | `/api/v1/me` | текущий пользователь |
| `POST` | `/api/v1/teams` | создать команду (текущий пользователь — создатель) |
| `GET` | `/api/v1/teams` | команды текущего пользователя |
| `GET` | `/api/v1/teams/{id}` | одна команда |
| `GET` | `/api/v1/teams/{id}/members` | участники команды |
| `POST` | `/api/v1/teams/{id}/invite` | добавить пользователя (owner / admin) |
| `PUT` | `/api/v1/teams/{id}/members/{user_id}` | изменить роль участника (owner) |
| `GET` | `/api/v1/teams/{id}/stats` | SQL-отчёт по команде (owner / admin) |
| `POST` | `/api/v1/tasks` | создать задачу |
| `GET` | `/api/v1/tasks?team_id=&status=&assignee_id=&limit=&offset=&cursor=` | список задач с фильтрами |
| `GET` | `/api/v1/tasks/{id}` | одна задача |
| `PUT` | `/api/v1/tasks/{id}` | обновить задачу (права + история) |
| `GET` | `/api/v1/tasks/{id}/history` | история изменений |
| `POST` | `/api/v1/tasks/{id}/comments` | добавить комментарий |
| `GET` | `/api/v1/tasks/{id}/comments` | комментарии задачи |
| `GET` | `/health` | проверка сервиса и его зависимостей |

Ошибки везде одного формата, `field` присутствует у ошибок валидации:

```json
{"error": {"code": "invalid_request", "message": "is required", "field": "title"}}
```

Коды: `invalid_request` (400), `unauthorized` (401), `forbidden` (403), `not_found` (404),
`already_exists` / `version_conflict` (409), `rate_limited` (429), `internal_error` (500).

---

## Документация

Спека не пишется руками: она генерируется swaggo из аннотаций над хендлерами
([internal/httpapi](internal/httpapi)) и общего блока в
[cmd/api/main.go](cmd/api/main.go). Результат лежит в [docs/](docs/) и вкомпилирован
в бинарь, Swagger UI отдаётся через `gin-swagger` на `/swagger/index.html`.

```bash
task docs   # go tool swag fmt + go tool swag init
```

`swag` подключён как go tool (директива `tool` в `go.mod`), поэтому отдельная
установка CLI не нужна. Сгенерированные файлы закоммичены, чтобы сборка Docker-образа
и `go build` не требовали генерации.

---

## Примеры запросов

```bash
BASE=http://localhost:8080

# Регистрация и вход
curl -sX POST $BASE/api/v1/register -H 'Content-Type: application/json' \
  -d '{"email":"owner@example.com","name":"Olivia","password":"super-secret"}'

TOKEN=$(curl -sX POST $BASE/api/v1/login -H 'Content-Type: application/json' \
  -d '{"email":"owner@example.com","password":"super-secret"}' | jq -r .token)

# Команда и приглашение
TEAM=$(curl -sX POST $BASE/api/v1/teams -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"name":"Platform"}' | jq -r .id)

curl -sX POST $BASE/api/v1/teams/$TEAM/invite -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"email":"dev@example.com","role":"member"}'

# Задача
TASK=$(curl -sX POST $BASE/api/v1/tasks -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"team_id\":$TEAM,\"title\":\"Ship the report\",\"description\":\"SQL analytics\"}" | jq -r .id)

# Список с фильтрами и пагинацией (кешируется на 5 минут)
curl -s "$BASE/api/v1/tasks?team_id=$TEAM&status=todo&limit=20&offset=0" \
  -H "Authorization: Bearer $TOKEN"

# Обновление с защитой от конкурентной записи
curl -sX PUT $BASE/api/v1/tasks/$TASK -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"status":"done","version":1}'

# История, комментарии, аналитика
curl -s $BASE/api/v1/tasks/$TASK/history  -H "Authorization: Bearer $TOKEN"
curl -sX POST $BASE/api/v1/tasks/$TASK/comments -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"content":"Deployed to staging"}'
curl -s $BASE/api/v1/teams/$TEAM/stats -H "Authorization: Bearer $TOKEN"
```

В `PUT /api/v1/tasks/{id}` меняются только переданные поля: `nil` (поле отсутствует
или `null`) означает «не трогать». Исполнитель — единственное поле с тремя
состояниями, поэтому снятие исполнителя выражается явным значением
`"assignee_id": 0`, а не отдельной обёрткой над каждым полем запроса.

---

## Миграции

Миграции — [golang-migrate](https://github.com/golang-migrate/migrate), файлы в
[migrations/](migrations/) в формате `{timestamp}_{name}.{up|down}.sql`. Версия —
таймстемп, поэтому две ветки, добавившие миграцию в один день, не подерутся за
один и тот же порядковый номер.

```bash
task migrate:create -- add_task_labels   # создаст пару up/down файлов
task migrate:up                          # накатить
task migrate:down                        # откатить последнюю
task migrate:version                     # текущая версия схемы
```

CLI берётся через `go run ...@v4.19.1` с версией, зафиксированной в
[Taskfile.yml](Taskfile.yml) рядом с версией образа в compose: как tool-директива
в `go.mod` он притащил бы в `go.sum` драйверы всех поддерживаемых баз
(postgres, mongo, aws, azure) — это 2300 строк против 217.

**Сервис миграции не применяет.** В Docker Compose это отдельный одноразовый
сервис `migrate` (образ `migrate/migrate`), а `api` ждёт его через
`depends_on: condition: service_completed_successfully`. На старте сервис только
читает `schema_migrations` и отказывается работать на непромигрированной или
«грязной» схеме — понятная ошибка вместо `table doesn't exist` на первом запросе.
Тестовая база готовится теми же файлами (`task test:db`).

Схема: `users`, `teams`, `team_members` (PK `team_id + user_id`), `tasks`,
`task_history`, `task_comments` — с внешними ключами и индексами под фильтры
списка задач и под отчёт.

---

## Тесты

```bash
task test               # юнит-тесты: правила доступа, редактирование, конкурентность
task test:integration   # интеграционный тест SQL-отчёта (поднимает MySQL в Docker)
task smoke              # сквозной сценарий по запущенному стеку
```

- **Обязательный интеграционный тест** — [test/integration/stats_test.go](test/integration/stats_test.go):
  на реальной MySQL сеется детерминированный набор данных (две команды, задачи с
  явными `created_at` / `closed_at`, в том числе закрытая 40 дней назад), после чего
  проверяются все метрики отчёта, отсутствие утечки данных соседней команды, права
  доступа (`owner`/`admin` — ок, `member` — 403, чужой — 404) и поведение на пустой
  команде. Без `TEST_MYSQL_DSN` тест пропускается, поэтому `go test ./...` зелёный
  и без базы.
- **Юнит-тесты бизнес-логики** — [internal/service](internal/service): матрица прав по
  ролям, запрет переименования и переназначения для исполнителя, маскировка чужих
  задач под `404`, установка и сброс `closed_at`, конфликт версий при гонке.
- **Сквозной сценарий** — [scripts/smoke.sh](scripts/smoke.sh): 59 проверок на живом
  стеке, включая все 400/401/403/404/409 и проход по страницам курсором.

Линтер — golangci-lint v2, конфигурация в [.golangci.yml](.golangci.yml): стандартный
набор плюс `errorlint`, `gocritic`, `gosec`, `revive`, `bodyclose`, `noctx`, `nilerr`
и другие; форматирование — `gofmt` + `goimports` с локальным префиксом. Отключены
только `shadow` (флагует идиоматичный `if err := f(); err != nil`) и `hugeParam`
(конфиги передаются по значению осознанно) — с комментариями в конфиге.

---

## Дополнительно к обязательной части

- юнит-тесты на бизнес-логику прав доступа;
- ограничение частоты запросов (failsafe-go, по пользователю или IP);
- circuit breaker вокруг Valkey (failsafe-go);
- структурированные логи (`log/slog`, JSON) со сквозным `X-Request-Id`;
- graceful shutdown, healthcheck зависимостей, непривилегированный пользователь в образе;

- курсорная пагинация списка задач (см. ниже).
