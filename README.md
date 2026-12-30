# snmp-connector

Read-only SNMP bridge to Uptriva, webhooks and Prometheus — network device and interface state with traffic counters from one static binary, outbound-only, nothing installed on any device.

## What it does

The connector polls your switches, routers, firewalls and servers over SNMP v1/v2c from any host that can reach them and turns the walks into three things:

- **Inventory** — every device with reachability state, sysDescr and uptime, every interface with oper state, speed, alias and traffic counters. In Uptriva each item lands in the Connection Hub, one click away from its own monitor.
- **Metrics** — device reachability, interface oper state, interface speed, and the raw in/out octet counters your Prometheus turns into bandwidth graphs with a simple `rate()`.
- **Events** — state transitions detected between polls: an interface that drops, a device that stops answering, new interfaces appearing after a hardware change.

## Quick start

```sh
cat > config.yaml <<'YAML'
devices:
  - host: 192.168.1.1
    name: core-switch
    community: "$SNMP_COMMUNITY"
outputs:
  prometheus:
    enabled: true
    listen: ":9100"
YAML

docker run -d --name snmp-connector \
  -e SNMP_COMMUNITY \
  -v "$PWD/config.yaml:/etc/snmp-connector/config.yaml:ro" \
  -p 9100:9100 \
  ghcr.io/uptriva/snmp-connector:latest
```

Or grab a static binary from the releases page and run `snmp-connector -config config.yaml`. No runtime dependencies, CGO-free.

## Device support

Anything speaking SNMP v1 or v2c: switches, routers, firewalls, UPSes, PDUs, servers with net-snmp. The connector reads the system group (name, description, uptime) and the interface table (descr, alias, speed, oper status, HC octet counters). v3 is not supported yet — the embedded Uptriva agent connector shares this limitation; use a read-only v2c community restricted by ACL on the device side.

One unreachable device never blocks the others: each device is polled independently and reports its own `unreachable` inventory state.

## Outputs

All three outputs can be active at once.

| Output | Purpose |
|---|---|
| `outputs.uptriva` | Pushes inventory and events to Uptriva's Connection Hub (`/api/v1/uptime/ingest/*`). Create an SNMP connection in the hub, paste its ingest token as `token`. |
| `outputs.webhook` | Posts every batch as one JSON document (`metrics`, `events`, `inventory`) to any HTTPS endpoint, with configurable headers. |
| `outputs.prometheus` | Serves `/metrics` and `/healthz` on the configured listen address — scrape it like any exporter. |

Metrics are emitted to the webhook and Prometheus outputs. Uptriva derives monitor state from inventory and events directly.

## Self-update

The connector watches its own GitHub releases and updates itself in place: it downloads the binary for its platform, verifies it against the release `checksums.txt`, swaps it atomically next to the running binary (keeping a `.bak` rollback copy) and restarts. If the new binary fails to start twice in a row the previous one is restored automatically.

Binary installs self-update directly on disk — use the systemd unit in [deploy/](deploy/), which runs the binary from a connector-writable `/opt/snmp-connector/` and restarts on clean exits so the post-update process comes up. Docker deployments restart the same way through `restart: unless-stopped`; the image itself is only refreshed on re-pull, so pin tags deliberately. Set `update.enabled: false` to pin a version.

## Collected metrics

| Metric | Labels | Meaning |
|---|---|---|
| `snmp_device_up` | device, host | 1 when the device answers the system group |
| `snmp_interface_up` | host, if_name | 1 when ifOperStatus is up |
| `snmp_interface_speed_bps` | host, if_name | Interface speed in bits per second |
| `snmp_interface_in_octets_total` | host, if_name | HC inbound octet counter — `rate()` in Prometheus |
| `snmp_interface_out_octets_total` | host, if_name | HC outbound octet counter — `rate()` in Prometheus |

## Security posture

- **Read-only** — SNMP GET/WALK only, never SET.
- **Outbound-only** — no listener except the optional Prometheus endpoint, which you can disable.
- **Credential hygiene** — `community` supports `$ENV_VAR` expansion so secrets stay out of the file; the Uptriva output refuses plaintext-HTTP endpoints outside localhost rather than leak the bearer token.
- Runs as an unprivileged user in the container image; no host mounts required.

## Configuration

See [config.example.yaml](config.example.yaml) for every knob. Intervals are per collector, so inventory can walk every five minutes while traffic metrics poll every minute.

## License

MIT — see [LICENSE](LICENSE).
