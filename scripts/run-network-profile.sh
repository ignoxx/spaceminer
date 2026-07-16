#!/usr/bin/env bash
set -euo pipefail

profile="${1:-clean_local}"
output_dir="${2:-network-results/${profile}}"
clients="${NETWORK_CLIENTS:-20}"
duration="${NETWORK_DURATION:-35s}"
scenario="${NETWORK_SCENARIO:-actor_network_stress}"
target_server="${NETWORK_TARGET_SERVER:-}"
target_metrics="${NETWORK_TARGET_METRICS:-}"

if [[ "$(id -u)" -ne 0 ]]; then
  echo "run-network-profile.sh requires root for an isolated network namespace and tc netem" >&2
  exit 2
fi
for command in go ip tc; do
  if ! command -v "$command" >/dev/null; then
    echo "missing required command: $command" >&2
    exit 2
  fi
done
if [[ -n "$target_server" && -z "$target_metrics" ]] || [[ -z "$target_server" && -n "$target_metrics" ]]; then
  echo "NETWORK_TARGET_SERVER and NETWORK_TARGET_METRICS must be set together as host:port targets" >&2
  exit 2
fi

mkdir -p "$output_dir"
work_dir="$(mktemp -d)"
namespace="smnet-$$"
server_namespace="smserver-$$"
host_link="smh$$"
client_link="smc$$"
octet="$(( ($$ % 240) + 10 ))"
host_ip="10.203.${octet}.1"
client_ip="10.203.${octet}.2"
server_pid=""
metrics_proxy_pid=""
outage_pid=""
firewall_rule=false

cleanup() {
  set +e
  [[ -n "$outage_pid" ]] && kill "$outage_pid" 2>/dev/null
  [[ -n "$metrics_proxy_pid" ]] && kill "$metrics_proxy_pid" 2>/dev/null
  [[ -n "$server_pid" ]] && kill "$server_pid" 2>/dev/null
  if $firewall_rule; then
    iptables -D INPUT -i "$host_link" -s "${client_ip}/32" -d "${host_ip}/32" -p tcp -m multiport --dports 18080,18081 -j ACCEPT 2>/dev/null
  fi
  ip netns del "$namespace" 2>/dev/null
  ip netns del "$server_namespace" 2>/dev/null
  ip link del "$host_link" 2>/dev/null
  rm -rf "$work_dir"
}
trap cleanup INT TERM EXIT

go build -o "$work_dir/server" ./cmd/server
go build -o "$work_dir/bot" ./cmd/bot
go build -o "$work_dir/netprofile" ./cmd/netprofile
go build -o "$work_dir/tcpproxy" ./cmd/tcpproxy

mapfile -t netem_args < <("$work_dir/netprofile" -name "$profile" -format tc-args)
outage_after="$("$work_dir/netprofile" -name "$profile" -format outage-after-seconds)"
outage_duration="$("$work_dir/netprofile" -name "$profile" -format outage-duration-seconds)"
"$work_dir/netprofile" -name "$profile" -format json >"$output_dir/profile.json"

ip netns add "$namespace"
ip link add "$host_link" type veth peer name "$client_link"
ip link set "$client_link" netns "$namespace"
ip netns exec "$namespace" ip address add "${client_ip}/30" dev "$client_link"
ip netns exec "$namespace" ip link set lo up
ip netns exec "$namespace" ip link set "$client_link" up

if [[ -z "$target_server" ]]; then
  ip netns add "$server_namespace"
  ip link set "$host_link" netns "$server_namespace"
  ip netns exec "$server_namespace" ip address add "${host_ip}/30" dev "$host_link"
  ip netns exec "$server_namespace" ip link set lo up
  ip netns exec "$server_namespace" ip link set "$host_link" up
else
  ip address add "${host_ip}/30" dev "$host_link"
  ip link set "$host_link" up
  if command -v iptables >/dev/null; then
    iptables -I INPUT 1 -i "$host_link" -s "${client_ip}/32" -d "${host_ip}/32" -p tcp -m multiport --dports 18080,18081 -j ACCEPT
    firewall_rule=true
  fi
fi

apply_profile() {
  if [[ "${#netem_args[@]}" -eq 0 ]]; then
    if [[ -z "$target_server" ]]; then
      ip netns exec "$server_namespace" tc qdisc del dev "$host_link" root 2>/dev/null || true
    else
      tc qdisc del dev "$host_link" root 2>/dev/null || true
    fi
    ip netns exec "$namespace" tc qdisc del dev "$client_link" root 2>/dev/null || true
    return
  fi
  if [[ -z "$target_server" ]]; then
    ip netns exec "$server_namespace" tc qdisc replace dev "$host_link" root netem "${netem_args[@]}"
  else
    tc qdisc replace dev "$host_link" root netem "${netem_args[@]}"
  fi
  ip netns exec "$namespace" tc qdisc replace dev "$client_link" root netem "${netem_args[@]}"
}
apply_profile

if [[ -z "$target_server" ]]; then
  ip netns exec "$server_namespace" "$work_dir/server" -listen "${host_ip}:18080" -metrics-listen "${host_ip}:18081" >"$output_dir/server.log" 2>&1 &
  server_pid="$!"
else
  "$work_dir/tcpproxy" -listen "${host_ip}:18080" -target "$target_server" >"$output_dir/server-proxy.log" 2>&1 &
  server_pid="$!"
  "$work_dir/tcpproxy" -listen "${host_ip}:18081" -target "$target_metrics" >"$output_dir/metrics-proxy.log" 2>&1 &
  metrics_proxy_pid="$!"
fi

if [[ "$outage_duration" != "0.000" ]]; then
  (
    sleep "$outage_after"
    if [[ -z "$target_server" ]]; then
      ip netns exec "$server_namespace" tc qdisc replace dev "$host_link" root netem loss 100%
    else
      tc qdisc replace dev "$host_link" root netem loss 100%
    fi
    ip netns exec "$namespace" tc qdisc replace dev "$client_link" root netem loss 100%
    sleep "$outage_duration"
    apply_profile
  ) &
  outage_pid="$!"
fi

sleep 1
ip netns exec "$namespace" "$work_dir/bot" \
  -server "ws://${host_ip}:18080" \
  -metrics "http://${host_ip}:18081/debug/load-metrics" \
  -scenario "$scenario" \
  -clients "$clients" \
  -duration "$duration" \
  -ping-timeout 15s \
  -network-profile "$profile" \
  -network-conditioning-applied \
  -require-behaviors=false \
  -require-latency-correctness \
  >"$output_dir/result.json"
