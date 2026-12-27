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

# Making the project and the images downloads from the network. One timeout of a server
# (sum.golang.org, a registry) is not a fault of this repository, so both get
# three tries; a real fault fails all three.
retry() {
	local try
	for try in 1 2 3; do
		if "$@"; then return 0; fi
		echo "::warning::try $try of 3 failed: $*"
		sleep $((try * ${RETRY_WAIT:-10}))
	done
	return 1
}
create() {
	rm -rf shop
	"$aemeath" new shop --template "$template" ${database:+--database "$database"}
}
retry create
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
retry docker compose create --build # builds and pulls, starts nothing: a start that fails is not tried again
docker compose up --detach --wait --wait-timeout 180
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
