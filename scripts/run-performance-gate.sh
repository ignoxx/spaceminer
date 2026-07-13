#!/bin/sh
set -eu

output_dir=${1:-performance-results/latest}
duration=${PERF_SCENARIO_DURATION:-30s}
endurance_duration=${PERF_ENDURANCE_DURATION:-5m}
listen=${PERF_LISTEN:-127.0.0.1:18080}
metrics_listen=${PERF_METRICS_LISTEN:-127.0.0.1:18081}
clients=${PERF_CLIENTS:-100}

mkdir -p "$output_dir"
build_dir=$(mktemp -d "${TMPDIR:-/tmp}/spaceminer-performance.XXXXXX")
go build -o "$build_dir/server" ./cmd/server
go build -o "$build_dir/bot" ./cmd/bot
go build -o "$build_dir/clientbench" ./cmd/clientbench

server_pid=
trap 'if [ -n "$server_pid" ]; then kill "$server_pid" 2>/dev/null || true; wait "$server_pid" 2>/dev/null || true; fi' EXIT INT TERM

start_server() {
  scenario=$1
  "$build_dir/server" -listen "$listen" -metrics-listen "$metrics_listen" -database "$build_dir/$scenario.db" >"$output_dir/server-$scenario.log" 2>&1 &
  server_pid=$!
  attempt=0
  until curl -fsS "http://$metrics_listen/debug/load-metrics" >/dev/null 2>&1; do
    attempt=$((attempt + 1))
    if [ "$attempt" -ge 50 ]; then
      echo "server for $scenario did not become ready" >&2
      exit 1
    fi
    sleep 0.1
  done
}

stop_server() {
  scenario=$1
  curl -fsS "http://$metrics_listen/debug/load-metrics" >"$output_dir/server-$scenario-final.json"
  kill "$server_pid" 2>/dev/null || true
  wait "$server_pid" 2>/dev/null || true
  server_pid=
}

run_bot() {
  scenario=$1
  scenario_duration=$2
  action_interval=${3:-500ms}
  "$build_dir/bot" -server "ws://$listen" -metrics "http://$metrics_listen/debug/load-metrics" -clients "$clients" -scenario "$scenario" -duration "$scenario_duration" -action-interval "$action_interval" >"$output_dir/$scenario.json"
}

start_server colocated_mvp_loop
run_bot colocated_mvp_loop "$duration" &
colocated_pid=$!
sleep 5
"$build_dir/clientbench" -server "ws://$listen" -assets ./assets >"$output_dir/client-render.json"
wait "$colocated_pid"
stop_server colocated_mvp_loop

start_server spread_interest_transitions
run_bot spread_interest_transitions "$duration"
stop_server spread_interest_transitions

start_server actor_network_stress
run_bot actor_network_stress "$duration" 100ms
stop_server actor_network_stress

start_server endurance_accumulation
run_bot endurance_accumulation "$endurance_duration"
stop_server endurance_accumulation
