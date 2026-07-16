# Adverse-network testing

The adverse-network harness runs the ordinary headless clients through the
production binary WebSocket and Protobuf path. Linux `tc netem` conditions both
directions of a dedicated veth pair between disposable network namespaces, so
the local test does not alter the machine's loopback, firewall, or physical
network interface.
The result JSON records the exact profile parameters and refuses to name a
conditioned profile unless the caller confirms that a conditioning layer is
active.

## Named profiles

Delay is one-way and is applied symmetrically. Approximate base RTT is twice the
listed delay, before jitter, loss recovery, queueing, and application work.
These inputs are reproducible test scenarios, not accepted production latency
budgets or gameplay correction rules.

| Profile | One-way delay | Jitter | Loss | Rate per direction | Outage |
| --- | ---: | ---: | ---: | ---: | ---: |
| `clean_local` | 0 ms | 0 ms | 0% | unlimited | none |
| `good_broadband` | 15 ms | 3 ms | 0.1% | 50 Mbit/s | none |
| `distant_broadband` | 75 ms | 15 ms | 0.5% | 15 Mbit/s | none |
| `unstable_mobile` | 110 ms | 45 ms | 2.5% | 4 Mbit/s | none |
| `temporary_outage` | 35 ms | 10 ms | 0.5% | 10 Mbit/s | 100% loss from second 12 through 17 |

The jitter values use netem's normal distribution and the recorded correlation
percentage. Packet loss occurs below TCP, so the canonical connection observes
real retransmission, head-of-line blocking, RTT variation, and timeout behavior
rather than simulated dropped Protobuf messages.

## Local commands

The scripts require Linux, root, `ip`, and `tc`. Root is needed only to create
and destroy the isolated namespace and its qdiscs.

Run one profile:

```sh
make network-test NETWORK_PROFILE=unstable_mobile
```

Run the complete matrix:

```sh
make network-test-all
```

Results are written below `network-results/`, which remains ignored by Git.
Each directory contains `profile.json`, `result.json`, and server or proxy logs.
Use `NETWORK_CLIENTS`, `NETWORK_DURATION`, and `NETWORK_SCENARIO` to select an
explicit workload. The default is 20 clients for 35 seconds using
`actor_network_stress`, keeping routine profile checks safe on modest
development hosts. A 100-client candidate run is explicit:

```sh
NETWORK_CLIENTS=100 make network-test NETWORK_PROFILE=good_broadband
```

Use that release-scale override only on a selected machine with sufficient
headroom; the separate performance release gate remains authoritative for the
100-player target.
The harness allows 15 seconds for an RTT probe so a probe spanning the bounded
five-second outage measures recovery instead of failing before the link returns.

The automated correctness gate verifies:

- a newer locally issued destination becomes authoritative and an older intent
  is never observed after it;
- per-ship authoritative movement time never moves backward;
- observed global-chat IDs remain ordered on each connection;
- important server events are not dropped and per-session outbound work stays
  below its accepted bound;
- reconnect attempts complete and provide an authoritative recovery snapshot;
- traffic, RTT, jitter, queue, coalescing/drop, disconnect, and recovery results
  remain in the report.

The adverse-profile command keeps exercising the broader action mix but does
not use the complete MVP behavior gate as a pass condition: mining and selling
timing are owned by the release scenarios in `docs/performance-release-gate.md`.
This ticket is an enabling latency-correctness capability and does not replace
those complete scenarios or their human playtest.

The server's accepted defaults remain a 10-second ping interval, 30-second pong
timeout, and five-second write timeout. They are now explicit validated session
configuration. `TestDeadSessionIsClosedAfterConfiguredPongTimeout` runs the real
WebSocket liveness path with shortened test-only durations and verifies that an
unresponsive session leaves the active-session count.

The clean-local release RTT limits are deliberately not applied to adverse
profiles. Their RTT and jitter are evidence, not a newly invented pass budget.
Server tick, mailbox, queue, essential-event, and behavior correctness checks
remain active.

## Private remote staging

The conditioning namespace has no general external route. To test staging,
create operator-controlled TCP tunnels on the host, then point the harness at
their `host:port` endpoints. For example, the game endpoint and private metrics
endpoint can be forwarded through SSH without exposing metrics publicly:

```sh
ssh -N \
  -L 127.0.0.1:28080:staging-internal:8080 \
  -L 127.0.0.1:28081:staging-internal:8081 \
  operator@staging-bastion
```

In another shell:

```sh
NETWORK_TARGET_SERVER=127.0.0.1:28080 \
NETWORK_TARGET_METRICS=127.0.0.1:28081 \
scripts/run-network-profile.sh distant_broadband network-results/staging-distant
```

The checked-in TCP forwarder treats the tunneled WebSocket and metrics streams
as opaque bytes. The network namespace remains the only conditioning point. A
remote run temporarily adds one source-, destination-, interface-, and
port-scoped host INPUT rule for the two proxy ports when `iptables` is present;
the cleanup trap removes that exact rule.
Use a development-auth-enabled staging endpoint; production Steam auth is not
weakened for this harness.

## Human limitation

The headless assertions establish protocol and authoritative-state correctness,
not visual smoothness. Movement interpolation, correction feel, input latency,
and visible frame pacing still require the ordinary rendered client and a human
playtest under the selected profile. Record those observations separately; do
not infer them from passing JSON.
