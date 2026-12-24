# Helpers for looking into a running exchange. docs/guide/debug.md explains them.
# Load them into bash or zsh from the folder of the repository:
#
#   . scripts/debug.sh
#
# They only read. On the public server, choose its settings first:
#
#   DEBUG_COMPOSE=deploy/compose.prod.yml; . scripts/debug.sh

# dc ARGUMENTS: Docker Compose with the right file, such as "dc ps".
dc() { docker compose -f "${DEBUG_COMPOSE:-deploy/compose.yml}" "$@"; }

# logs SERVICE...: follows our JSON logs in a short form. Without a service, all four.
logs() {
	[ $# -gt 0 ] || set -- api engine worker simulator
	dc logs -f --no-log-prefix --tail 50 "$@" | jq --unbuffered -Rr '. as $line | try (fromjson |
		"\(.time[11:23]) \(.level) \(.service) \(.msg) " +
		(del(.time, .level, .service, .msg) | to_entries | map("\(.key)=\(.value)") | join(" "))) catch $line'
}

# metrics SERVICE: the current numbers of api, engine, worker, or simulator.
metrics() { dc exec -T "$1" wget -qO- http://127.0.0.1:9100/metrics | grep -vE '^(#|go_|process_)'; }

# sql QUERY: asks the database. The session can't change anything.
sql() { dc exec -T -e PGOPTIONS='-c default_transaction_read_only=on' postgres psql -U exchange -c "$1"; }

# kafka_cli TOOL ARGUMENTS: runs one of Kafka's own tools. It stops after 20
# seconds, because the bots never let a topic become quiet.
kafka_cli() {
	local tool=$1
	shift
	dc exec -T -e KAFKA_HEAP_OPTS=-Xmx128m kafka timeout 20 "/opt/kafka/bin/$tool.sh" --bootstrap-server localhost:9092 "$@" \
		2> >(grep -vE '^(WARNING|Processed a total|$)' >&2)
}

# offset_at commands|events TIME: the first message at or after a time, which can
# be copied from a log line.
offset_at() {
	kafka_cli kafka-get-offsets --topic-partitions "exchange.$1:0" --time "$(date -d "$2" +%s%3N)" | cut -d: -f3
}

# headers commands|events OFFSET COUNT: the times and trace ids of some messages.
headers() {
	kafka_cli kafka-console-consumer --topic "exchange.$1" --partition 0 --offset "$2" --max-messages "$3" \
		--formatter-property print.timestamp=true --formatter-property print.offset=true \
		--formatter-property print.headers=true --formatter-property print.value=false
}

# message commands|events OFFSET: one message as JSON. Needs Go.
message() {
	local type=Events
	[ "$1" = commands ] && type=Command
	kafka_cli kafka-console-consumer --topic "exchange.$1" --partition 0 --offset "$2" --max-messages 1 \
		--formatter-property line.separator= |
		go run github.com/bufbuild/buf/cmd/buf@v1.76.0 convert proto --type "exchange.v1.$type" \
			--from '-#format=binpb' --to '-#format=json'
}

# ask_engine METHOD JSON: a question to the engine's memory, such as
# ask_engine GetBook '{"symbol":"BTCUSDT-PERP","depth":5}'. Needs Go and Linux.
ask_engine() {
	local ip
	ip=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' crypto-exchange-engine-1)
	go run github.com/bufbuild/buf/cmd/buf@v1.76.0 curl --protocol grpc --http2-prior-knowledge --schema proto \
		-H "authorization: ${SERVICE_TOKEN:-local-only}" -d "$2" "http://$ip:9000/exchange.v1.EngineQueryService/$1"
}
