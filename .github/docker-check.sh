#!/usr/bin/env bash
# Creates a project, runs "aemeath generate docker" in it and starts what that
# wrote, as a user would: the image must build, the app must become healthy,
# answer, and keep its data when the containers are replaced.
#
#	bash .github/docker-check.sh <aemeath binary> <template> [database]
set -euo pipefail

aemeath=$(realpath "$1") template=$2 database=${3:-}
dir=$(mktemp -d)
cd "$dir"
"$aemeath" new shop --template "$template" ${database:+--database "$database"}
cd shop
"$aemeath" generate docker

cleanup() {
	status=$?
	if [ "$status" -ne 0 ]; then docker compose logs --no-color --tail 100 || true; fi
	docker compose down --volumes --timeout 5 || true
	exit "$status"
}
trap cleanup EXIT

base=http://127.0.0.1:3000
docker compose up --build --detach --wait --wait-timeout 180
curl --fail --silent --show-error "$base/readyz"
echo

if [ "$template" = api ]; then
	exit 0
fi

tasks=$base/tasks
if [ "$template" = fullstack ]; then
	tasks=$base/api/tasks
	curl --fail --silent --show-error "$base/" | grep '<div id="root">' >/dev/null
fi
curl --fail --silent --show-error --json '{"name":"kept"}' "$tasks"
echo
docker compose up --detach --wait --wait-timeout 180 --force-recreate
curl --fail --silent --show-error "$tasks" | grep '"kept"'
