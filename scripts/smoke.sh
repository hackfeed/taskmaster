#!/usr/bin/env bash
# End-to-end smoke test of the running API.
#
#   task up && task smoke
#
# It walks the whole feature set (auth, teams, roles, tasks, history, comments,
# cache, optimistic locking, analytics) and asserts the HTTP status of every
# step, including the ones that must be rejected.
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"
SUFFIX="$(date +%s)"
PASSWORD="super-secret"

pass=0
fail=0

# call METHOD PATH [BODY] [TOKEN] -> "<status>\n<body>"
call() {
    local method="$1" path="$2" body="${3:-}" token="${4:-}"
    local args=(-sS -o /tmp/smoke_body -w '%{http_code}' -X "$method" "$BASE_URL$path")
    [[ -n "$token" ]] && args+=(-H "Authorization: Bearer $token")
    [[ -n "$body" ]] && args+=(-H 'Content-Type: application/json' -d "$body")

    local status
    status="$(curl "${args[@]}")"
    printf '%s\n' "$status"
    cat /tmp/smoke_body
}

# check DESCRIPTION EXPECTED_STATUS METHOD PATH [BODY] [TOKEN]
check() {
    local description="$1" expected="$2"
    shift 2

    local response status body
    response="$(call "$@")"
    status="$(head -n1 <<<"$response")"
    body="$(tail -n +2 <<<"$response")"

    if [[ "$status" == "$expected" ]]; then
        printf '  \033[32mok\033[0m   %-58s %s\n' "$description" "$status"
        pass=$((pass + 1))
    else
        printf '  \033[31mFAIL\033[0m %-58s %s (want %s)\n' "$description" "$status" "$expected"
        printf '       %s\n' "$body"
        fail=$((fail + 1))
    fi
    LAST_BODY="$body"
}

json() { jq -r "$1" <<<"$LAST_BODY"; }

echo "==> Health and documentation"
check "service is healthy" 200 GET /health
check "swagger ui is served" 200 GET /swagger/index.html
check "the generated spec is served" 200 GET /swagger/doc.json
check "an unknown endpoint answers in the error format" 404 GET /api/v1/nope

echo "==> Registration and login"
check "register the owner" 201 POST /api/v1/register \
    "{\"email\":\"owner-$SUFFIX@example.com\",\"name\":\"Olivia Owner\",\"password\":\"$PASSWORD\"}"
OWNER_ID="$(json .id)"
check "register a developer" 201 POST /api/v1/register \
    "{\"email\":\"dev-$SUFFIX@example.com\",\"name\":\"Dana Dev\",\"password\":\"$PASSWORD\"}"
DEV_ID="$(json .id)"
check "register an outsider" 201 POST /api/v1/register \
    "{\"email\":\"outsider-$SUFFIX@example.com\",\"name\":\"Oscar Outsider\",\"password\":\"$PASSWORD\"}"
check "duplicate email is rejected" 409 POST /api/v1/register \
    "{\"email\":\"owner-$SUFFIX@example.com\",\"name\":\"Twin\",\"password\":\"$PASSWORD\"}"
check "short password is rejected" 400 POST /api/v1/register \
    "{\"email\":\"weak-$SUFFIX@example.com\",\"name\":\"Weak\",\"password\":\"123\"}"

check "login as the owner" 200 POST /api/v1/login \
    "{\"email\":\"owner-$SUFFIX@example.com\",\"password\":\"$PASSWORD\"}"
OWNER_TOKEN="$(json .token)"
check "login as the developer" 200 POST /api/v1/login \
    "{\"email\":\"dev-$SUFFIX@example.com\",\"password\":\"$PASSWORD\"}"
DEV_TOKEN="$(json .token)"
check "login as the outsider" 200 POST /api/v1/login \
    "{\"email\":\"outsider-$SUFFIX@example.com\",\"password\":\"$PASSWORD\"}"
OUTSIDER_TOKEN="$(json .token)"
check "wrong password is rejected" 401 POST /api/v1/login \
    "{\"email\":\"owner-$SUFFIX@example.com\",\"password\":\"nope\"}"
check "no token means no access" 401 GET /api/v1/teams

echo "==> Teams and roles"
check "create a team" 201 POST /api/v1/teams '{"name":"Platform"}' "$OWNER_TOKEN"
TEAM_ID="$(json .id)"
check "the creator is the owner" 200 GET "/api/v1/teams/$TEAM_ID" '' "$OWNER_TOKEN"
[[ "$(json .role)" == "owner" ]] || { echo "  role is not owner"; fail=$((fail + 1)); }
check "invite the developer" 201 POST "/api/v1/teams/$TEAM_ID/invite" \
    "{\"email\":\"dev-$SUFFIX@example.com\",\"role\":\"member\"}" "$OWNER_TOKEN"
check "inviting twice conflicts" 409 POST "/api/v1/teams/$TEAM_ID/invite" \
    "{\"user_id\":$DEV_ID,\"role\":\"member\"}" "$OWNER_TOKEN"
check "the owner role cannot be granted" 400 POST "/api/v1/teams/$TEAM_ID/invite" \
    "{\"email\":\"outsider-$SUFFIX@example.com\",\"role\":\"owner\"}" "$OWNER_TOKEN"
check "a member cannot invite" 403 POST "/api/v1/teams/$TEAM_ID/invite" \
    "{\"email\":\"outsider-$SUFFIX@example.com\"}" "$DEV_TOKEN"
check "the team is hidden from outsiders" 404 GET "/api/v1/teams/$TEAM_ID" '' "$OUTSIDER_TOKEN"
check "list the members" 200 GET "/api/v1/teams/$TEAM_ID/members" '' "$OWNER_TOKEN"
check "promote the developer to admin" 200 PUT "/api/v1/teams/$TEAM_ID/members/$DEV_ID" \
    '{"role":"admin"}' "$OWNER_TOKEN"
check "demote the developer back" 200 PUT "/api/v1/teams/$TEAM_ID/members/$DEV_ID" \
    '{"role":"member"}' "$OWNER_TOKEN"

echo "==> Tasks"
check "create a task assigned to the developer" 201 POST /api/v1/tasks \
    "{\"team_id\":$TEAM_ID,\"title\":\"Ship the report\",\"description\":\"SQL analytics\",\"assignee_id\":$DEV_ID}" \
    "$OWNER_TOKEN"
TASK_ID="$(json .id)"
VERSION="$(json .version)"
check "assigning an outsider is rejected" 400 POST /api/v1/tasks \
    "{\"team_id\":$TEAM_ID,\"title\":\"Nope\",\"assignee_id\":999999}" "$OWNER_TOKEN"
check "creating in a foreign team is not found" 404 POST /api/v1/tasks \
    "{\"team_id\":$TEAM_ID,\"title\":\"Nope\"}" "$OUTSIDER_TOKEN"

check "list the team tasks (cold cache)" 200 GET "/api/v1/tasks?team_id=$TEAM_ID&limit=20&offset=0" '' "$OWNER_TOKEN"
check "list the team tasks (warm cache)" 200 GET "/api/v1/tasks?team_id=$TEAM_ID&limit=20&offset=0" '' "$OWNER_TOKEN"
check "filter by status and assignee" 200 GET "/api/v1/tasks?team_id=$TEAM_ID&status=todo&assignee_id=$DEV_ID" '' "$OWNER_TOKEN"
check "an unknown status is rejected" 400 GET "/api/v1/tasks?team_id=$TEAM_ID&status=nonsense" '' "$OWNER_TOKEN"
check "team_id is mandatory" 400 GET "/api/v1/tasks" '' "$OWNER_TOKEN"
check "outsiders get no team tasks" 404 GET "/api/v1/tasks?team_id=$TEAM_ID" '' "$OUTSIDER_TOKEN"

echo "==> Cursor pagination"
for i in 1 2 3; do
    check "seed task $i for paging" 201 POST /api/v1/tasks \
        "{\"team_id\":$TEAM_ID,\"title\":\"Paged task $i\"}" "$OWNER_TOKEN"
done
check "first page of one" 200 GET "/api/v1/tasks?team_id=$TEAM_ID&limit=1" '' "$OWNER_TOKEN"
FIRST_ID="$(json '.items[0].id')"
CURSOR="$(json .next_cursor)"
[[ -n "$CURSOR" && "$CURSOR" != "null" ]] || { echo "  no next_cursor on a full page"; fail=$((fail + 1)); }
check "second page follows the cursor" 200 GET "/api/v1/tasks?team_id=$TEAM_ID&limit=1&cursor=$CURSOR" '' "$OWNER_TOKEN"
SECOND_ID="$(json '.items[0].id')"
[[ "$SECOND_ID" -lt "$FIRST_ID" ]] || { echo "  the cursor did not advance"; fail=$((fail + 1)); }
check "a cursor from another filter is rejected" 400 GET "/api/v1/tasks?team_id=$TEAM_ID&status=done&limit=1&cursor=$CURSOR" '' "$OWNER_TOKEN"
check "a malformed cursor is rejected" 400 GET "/api/v1/tasks?team_id=$TEAM_ID&cursor=not-a-cursor" '' "$OWNER_TOKEN"
check "the last page carries no cursor" 200 GET "/api/v1/tasks?team_id=$TEAM_ID&limit=100" '' "$OWNER_TOKEN"
[[ "$(json .next_cursor)" == "null" ]] || { echo "  next_cursor on a partial page"; fail=$((fail + 1)); }

echo "==> Editing rules and concurrency"
check "the assignee may change the status" 200 PUT "/api/v1/tasks/$TASK_ID" \
    "{\"status\":\"in_progress\",\"version\":$VERSION}" "$DEV_TOKEN"
NEW_VERSION="$(json .version)"
check "the assignee may not rename the task" 403 PUT "/api/v1/tasks/$TASK_ID" \
    '{"title":"Renamed by the assignee"}' "$DEV_TOKEN"
check "the assignee may not reassign the task" 403 PUT "/api/v1/tasks/$TASK_ID" \
    "{\"assignee_id\":$OWNER_ID}" "$DEV_TOKEN"
check "the assignee may not unassign the task" 403 PUT "/api/v1/tasks/$TASK_ID" \
    '{"assignee_id":0}' "$DEV_TOKEN"
check "an omitted field leaves the task alone" 200 PUT "/api/v1/tasks/$TASK_ID" \
    '{}' "$DEV_TOKEN"
check "a stale version is rejected" 409 PUT "/api/v1/tasks/$TASK_ID" \
    "{\"title\":\"Based on stale data\",\"version\":$VERSION}" "$OWNER_TOKEN"
check "the owner may edit anything" 200 PUT "/api/v1/tasks/$TASK_ID" \
    "{\"title\":\"Ship the SQL report\",\"status\":\"done\",\"version\":$NEW_VERSION}" "$OWNER_TOKEN"
[[ "$(json .closed_at)" != "null" ]] || { echo "  closed_at was not set"; fail=$((fail + 1)); }
check "the owner unassigns the task with assignee_id 0" 200 PUT "/api/v1/tasks/$TASK_ID" \
    '{"assignee_id":0}' "$OWNER_TOKEN"
[[ "$(json .assignee_id)" == "null" ]] || { echo "  the task is still assigned"; fail=$((fail + 1)); }
check "the cache reflects the update" 200 GET "/api/v1/tasks?team_id=$TEAM_ID&limit=20&offset=0" '' "$OWNER_TOKEN"
[[ "$(json ".items[] | select(.id == $TASK_ID) | .status")" == "done" ]] || { echo "  stale cache entry"; fail=$((fail + 1)); }

echo "==> History and comments"
check "read the history" 200 GET "/api/v1/tasks/$TASK_ID/history" '' "$DEV_TOKEN"
[[ "$(json '.items | length')" -ge 3 ]] || { echo "  history is incomplete"; fail=$((fail + 1)); }
check "outsiders get no history" 404 GET "/api/v1/tasks/$TASK_ID/history" '' "$OUTSIDER_TOKEN"
check "comment on the task" 201 POST "/api/v1/tasks/$TASK_ID/comments" \
    '{"content":"Deployed to staging"}' "$DEV_TOKEN"
check "an empty comment is rejected" 400 POST "/api/v1/tasks/$TASK_ID/comments" \
    '{"content":"  "}' "$DEV_TOKEN"
check "list the comments" 200 GET "/api/v1/tasks/$TASK_ID/comments" '' "$OWNER_TOKEN"
check "outsiders get no comments" 404 GET "/api/v1/tasks/$TASK_ID/comments" '' "$OUTSIDER_TOKEN"

echo "==> Analytics"
check "the owner reads the report" 200 GET "/api/v1/teams/$TEAM_ID/stats" '' "$OWNER_TOKEN"
[[ "$(json .tasks_total)" == "4" ]] || { echo "  unexpected tasks_total"; fail=$((fail + 1)); }
[[ "$(json .comments_total)" == "1" ]] || { echo "  unexpected comments_total"; fail=$((fail + 1)); }
check "a plain member may not read it" 403 GET "/api/v1/teams/$TEAM_ID/stats" '' "$DEV_TOKEN"
check "outsiders may not read it" 404 GET "/api/v1/teams/$TEAM_ID/stats" '' "$OUTSIDER_TOKEN"

echo
printf 'passed: %d, failed: %d\n' "$pass" "$fail"
[[ "$fail" -eq 0 ]]
