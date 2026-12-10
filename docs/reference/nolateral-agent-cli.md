# nolateral-agent command line

The agent binary, `nolateral-agent`, runs on each Linux workload: it enrolls, holds the sync stream, applies policy to the nftables table it owns, observes and reports inbound flows, reports inventory, and renews its credential. It only dials out and never listens, and it never updates itself (ADR-0011).

## Conventions

- **Root.** The agent runs as root: it programs nftables and subscribes to the kernel's connection-tracking events.
- **The state directory** holds the agent's key (`workload.key`), credential (`workload.crt`), the trust bundle (`ca-bundle.crt`), the persisted desired state (`desired-host.bin`, with the rule marks in `marks.bin`), and, while a reconciliation pass over tracked connections is pending, its record (`reconcile-host.bin`), which a restart resumes ([connections already open](../guides/promotion-and-enforcement.md#connections-already-open)). Nothing else in it is read: a file left by v0.6 or earlier, such as its `policy.bin`, is neither loaded nor removed. `--state-dir` names it; without the flag, `NOLATERAL_AGENT_STATE_DIR` does; otherwise it is `/var/lib/nolateral-agent`.
- **Flags** take one dash or two; no command takes a positional argument. `nolateral-agent <command> -h` prints a command's flags.

| Environment variable | Read by | Stands for |
|---|---|---|
| `NOLATERAL_AGENT_STATE_DIR` | every command | `--state-dir` |
| `NOLATERAL_TOKEN` | `enroll` | `--token`, which keeps the token out of the process list |

## enroll

```sh
nolateral-agent enroll --server HOST:PORT --bootstrap-ca CA.CRT [--token TOKEN] [--state-dir DIR]
```

Exchanges a provisioning token for a workload credential. The bootstrap anchor (the signing authority's certificate, delivered out of band with the token) is how the agent verifies the control plane before it sends the token: the token proves the agent to the server, the anchor proves the server to the agent. The new workload is assigned the token's labels and starts in visibility.

Enrollment refuses a state directory that already holds a valid credential, and overwrites an expired one, saying whose it was. A new enrollment is always a new identity ([credential lifecycle](../guides/credential-lifecycle.md#beyond-the-grace-re-enrollment)).

<!-- properties -->
| Name | Default | Description |
|---|---|---|
| `--server` | | control-plane address, host:port (required) |
| `--token` | `$NOLATERAL_TOKEN` | provisioning token |
| `--bootstrap-ca` | | PEM trust anchor for the control plane, delivered out of band with the token; empty uses the system trust store |
| `--state-dir` | `/var/lib/nolateral-agent` | directory for the key, credential, and bundle |

## daemon

```sh
nolateral-agent daemon --server HOST:PORT [flags]
```

Runs the agent. On start it restores the persisted desired state from the state directory before it dials anything, then holds the sync stream (desired state as a snapshot, then changes of sets and of desired state), persists each piece durably and converges the owned table to it, answering with the effective state read back from the kernel, observes inbound connections, ships aggregated flow windows on their own calls, reports inventory and heartbeats, and renews its credential. Once its owned table is installed it removes a table named `innerwall`, which v0.6 and earlier installed, if the kernel holds one and its rules are recognized as that release's, never before; one it does not recognize is left in place and logged once at warn level ([from v0.6 to v0.7](../guides/upgrading.md#from-v06-to-v07)). It leaves the kernel rules in place when it exits. An expired credential never stops it ([credential lifecycle](../guides/credential-lifecycle.md)).

<!-- properties -->
| Name | Default | Description |
|---|---|---|
| `--server` | | control-plane address, host:port (required) |
| `--state-dir` | `/var/lib/nolateral-agent` | directory holding the key, credential, bundle, mark allocation, and persisted desired state |
| `--nft-table` | `nolateral` | name of the owned nftables table |
| `--nflog-group` | `200` | netlink log group the terminal rule logs to |
| `--flow-window-keys` | `50000` | distinct flow keys one open aggregation window holds; observations for new keys past it are dropped until the window closes, and the loss is recorded as an evidence gap |
| `--flow-buffer-records` | `50000` | flow records held in memory while the control plane is unreachable; the oldest are dropped beyond this |
| `--flow-dump-max` | `50000` | connection-table entries processed from the dump at each conntrack subscribe, and connections tracked to count each once; entries past it are skipped and recorded as an evidence gap. Bounds processing, not the dump's peak memory |
| `--flow-netlink-buffer` | `4194304` | receive buffer, in bytes, of each flow source's netlink socket; a larger buffer rides out longer bursts before the kernel drops events, and every drop is recorded as an evidence gap. 0 keeps the kernel default |

The flow aggregation window (60 seconds), the heartbeat interval (30 seconds), and the inventory interval (5 minutes) are set by the control plane on the sync stream; the agent has no flags for them. Byte counts need the kernel's per-connection accounting (`sysctl net.netfilter.nf_conntrack_acct=1`); without it connections are counted, bytes are zero, and the daemon says so at start.

## renew

```sh
nolateral-agent renew --server HOST:PORT [--state-dir DIR]
```

Renews the credential in the state directory once, by hand. The daemon renews by itself; this command is for a host whose daemon is not running.

> [!WARNING]
> Never run `renew` against the state directory of a running daemon. The daemon never re-reads its credential from disk and keeps presenting the one it holds in memory, so the control plane's record and the agent's actual credential stop agreeing. Restart the daemon to adopt the credential on disk.

<!-- properties -->
| Name | Default | Description |
|---|---|---|
| `--server` | | control-plane address, host:port (required) |
| `--state-dir` | `/var/lib/nolateral-agent` | directory holding the key, credential, and bundle |

## down

```sh
nolateral-agent down [--state-dir DIR] [--nft-table NAME]
```

The local kill switch: deletes the owned nftables table, and then a table named `innerwall` that v0.6 and earlier installed when the host still holds one and its rules are recognized as that release's, and nothing else, without the control plane, and prints which tables it removed and what happens next. A table named `innerwall` that it cannot read or does not recognize is left in place, with one line saying so and why; the owned table is deleted all the same and the command exits zero ([an innerwall table left in place](../troubleshooting.md#an-innerwall-table-left-in-place)). The persisted desired state stays on disk: a running daemon reinstalls the table at its next convergence, on the next piece of desired state or new stream, and a restarted one on start, so keeping enforcement off means stopping the daemon too ([the kill switch](../guides/promotion-and-enforcement.md#the-kill-switch)).

<!-- properties -->
| Name | Default | Description |
|---|---|---|
| `--state-dir` | `/var/lib/nolateral-agent` | directory holding the persisted desired state |
| `--nft-table` | `nolateral` | name of the owned nftables table |

## version

```sh
nolateral-agent version
```

Prints the build's version ([versioning](versioning-and-install.md)).
