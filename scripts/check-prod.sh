#!/bin/sh
# Checks the production settings after Docker Compose has put them together.
# It uses made-up passwords, so it can run anywhere.
set -eu
cd "$(dirname "$0")/.."

settings=$(mktemp)
trap 'rm -f "$settings"' EXIT
sed -E 's/^([A-Z_]+)=$/\1=made-up/' deploy/.env.example >"$settings"
config=$(docker compose --env-file "$settings" -f deploy/compose.prod.yml --profile '*' config --format json)

failed=0
expect() { # what it is, the jq program, the wanted result
	got=$(printf '%s' "$config" | jq -cr "$2")
	[ "$got" = "$3" ] && return
	printf '%s\n  want %s\n  got  %s\n' "$1" "$3" "$got"
	failed=1
}

expect 'published ports' \
	'[.services | to_entries[] | .key as $name | .value.ports[]? | "\($name) \(.host_ip):\(.published)"] | sort | join(", ")' \
	'web 127.0.0.1:3000'
expect 'memory limits in MB (spec section 9)' \
	'[.services | to_entries[] | select(.key != "migrate" and .key != "admin") | "\(.key) \((.value.mem_limit // 0 | tonumber) / 1048576)"] | sort | join(", ")' \
	'alloy 256, api 256, engine 256, grafana 256, kafka 1024, loki 384, postgres 768, prometheus 384, redis 128, simulator 128, tempo 384, web 32, worker 128'
expect 'services that are compiled on the server' '[.services | to_entries[] | select(.value.build) | .key] | join(", ")' ''
expect 'services without a log limit' \
	'[.services | to_entries[] | select(.value.logging.options["max-size"] == null) | .key] | join(", ")' ''
expect 'services that stay down after a crash' \
	'[.services | to_entries[] | select(.value.restart != "unless-stopped") | .key] | sort | join(", ")' 'admin, migrate'
expect 'settings of local development' \
	'[.. | strings | select(test("local-only|//localhost|mailpit"))] | unique | join(", ")' ''
expect 'share of traced requests, and rate limit scale' \
	'.services.api.environment | "\(.TRACE_PERCENT) \(.RATE_LIMIT_SCALE)"' '10 1'
exit $failed
