# Upgrading in place

The control plane holds no state of its own: everything durable is in Postgres, and the signing authority is configuration in its directory (ADR-0017). So upgrading it is replacing the binary (or the image) and applying the new migrations, with the database and the authority directory kept. Agents fail static across the gap and reconnect by themselves.

## What an upgrade keeps

An upgrade that keeps the database and the authority directory keeps everything:

- workloads, their labels and modes, and their rendered desired state;
- rulesets, services, and address groups;
- provisioning tokens and operator tokens;
- every agent's credential, which stays valid because the authority that issued it is unchanged;
- the operator's sessions, which are stored in Postgres, so a signed-in console stays signed in;
- the flow history, evidence gaps, and totals.

> [!CAUTION]
> With Docker Compose, the database lives in the `pgdata` volume and the signing authority (with the operator certificate) in the `innerwall-state` volume. `docker compose down -v`, or deleting either volume, destroys it: every workload, policy, token, and flow, and the authority every agent's credential chains to. Agents would then have to be enrolled again, each as a new workload. Never remove the volumes to upgrade.

## Order

Upgrade the control plane first, then the agents. Each release's notes in [CHANGELOG.md](../../CHANGELOG.md) say what an older agent keeps doing against a newer control plane and what works in full only once both ends are upgraded.

A control plane and an agent of different contract versions do not synchronize. Each end announces its contract version when a sync stream opens, the version changes only in a release that breaks the wire, and the control plane refuses an agent of another version before it sends any policy: the workload reads degraded with the refusal and both versions, and the agent logs it. An agent that is refused keeps enforcing the policy it holds and keeps retrying with its backoff, so the host stays enforced through the gap; once its binary is replaced with the control plane's release, its next stream is served.

## The control plane

<!-- tabs -->
### Docker Compose

1. **Check out the new release.** In the checkout the stack runs from: `git fetch --tags`, then `git checkout <release-tag>`, so the compose file is the release's.
2. **Name the new image.** In `.env`, set `INNERWALL_IMAGE=ghcr.io/innerwall-dev/innerwall:<version>`, the tag without its `v`.
3. **Restart on it.** `docker compose up -d` pulls the image and recreates the control-plane container. The compose file runs `serve --migrate`, so pending migrations are applied before it serves. Keep the volumes. A stack that runs an image built from the checkout is rebuilt and restarted with `make dev` instead.
4. **Confirm the version.** The account popover in the console shows the control plane's version, as does `docker compose exec innerwall /innerwall version`.

### Release binaries

1. **Install the new release.** Download, verify, and install the new `innerwall` as [versioning and install](../reference/versioning-and-install.md#download-verify-install) shows. Built from source instead: check out the tag and run `make console` and `make build`.
2. **Apply the migrations.** `innerwall migrate` (or start with `serve --migrate`).
3. **Restart** each control-plane process on the new binary, with the same flags, database, and `--ca-dir`.
4. **Confirm the version** with `innerwall version` or the console's account popover.
<!-- /tabs -->

## While it is down

- **Enforcement is unchanged on every host.** Agents keep enforcing their persisted desired state (ADR-0011).
- **Agents reconnect unaided** when the control plane returns, with full-jitter backoff (at most about five minutes apart), and each new stream begins with a snapshot.
- **Flow windows are buffered** in each agent's bounded buffer and delivered after it reconnects, stamped with when they happened. A window delivered late covers the time it was held back, so an outage the agents ride out records no evidence gap; only windows that overflowed the buffer are recorded as lost (`buffer_overflow`).
- **Renewals that came due** during the outage succeed on the agent's next attempt. An outage long enough for credentials to expire still heals by itself within the renewal grace ([credential lifecycle](credential-lifecycle.md#the-renewal-grace)).

## The agents

Agents never update themselves (ADR-0011). On each host, download and verify the new release's `innerwall-agent` ([versioning and install](../reference/versioning-and-install.md#download-verify-install)), then replace the binary and restart the daemon:

```sh
sudo systemctl stop innerwall-agent        # or however the daemon is run on the host
sudo install -m 0755 innerwall-agent /usr/local/bin/innerwall-agent
sudo systemctl start innerwall-agent
```

The kernel rules stay in place while the daemon is stopped, and the restarted daemon restores its persisted desired state before it dials, so the host is enforced throughout. The workload's Agent column shows the new version once it has reconnected. Running the daemon as a service is in [multi-host evaluation](../deploy/multi-host-evaluation.md#run-the-agent-as-a-service).

## From v0.6 to v0.7

v0.7.0 changes the agent's wire contract, what the agent persists on the host, and the operator API (ADR-0024). Nothing is enrolled again and no policy is authored again, but the two ends must be upgraded together, in order.

### Order

1. **The control plane first**, as above.
2. **Then every agent, while the control plane is reachable.** An agent synchronizes only with a control plane of its own contract version, and an upgraded agent holds nothing it can restore after a reboot until its first synchronization (below). Upgrade agents soon after the control plane, and do not reboot a host between replacing its agent and seeing it synchronized.

v0.7.0 speaks contract version 1. A v0.6 agent announces no contract version, which reads as version 0, so the two do not synchronize. There is no mixed-version operation and no downgrade.

### What the control plane does at upgrade

`serve --migrate` (or `innerwall migrate`) applies migrations 00020 to 00024 before the control plane serves:

- **00020** adds the structure the render keeps: peer sets with their generations and members, content-addressed segments, each workload's inbound desired state (revision, segments, mode, barrier), the label index, and the record of what the last render saw.
- **00021** adds the refusal that stands between a workload and its policy: a contract version refusal with both versions, or a desired state naming features the agent does not know.
- **00022** adds each workload's effective state per target, renames `workloads.applied_policy_version` to `effective_revision` and sets it to 0 until the agent's first report, and drops `workload_policies`, the per-workload rendered policies of the earlier release.
- **00023** adds the reconciliation pass's report to the effective state.
- **00024** adds the promotion estimate to the effective state.

On start, the control plane renders every workload once, so each has a persisted desired state before any stream is served. Revisions are a new numbering that starts at 1 with that render; they do not continue the policy versions v0.6 showed. Workloads, labels, modes, rulesets, services, address groups, tokens, credentials, sessions, and the flow history are kept.

**A downgrade is not supported.** The migrations' down steps recreate `workload_policies` empty and drop the effective state, and an upgraded agent removes the earlier release's policy file once its first desired state is installed, so a v0.6 agent put back on such a host has no persisted policy to restore. Take a database backup before upgrading if a way back matters.

### What a v0.6 agent does against the upgraded control plane

The control plane ends its sync stream before sending anything, with a refusal that names both versions: `contract version mismatch: the agent speaks contract version 0 and the control plane speaks contract version 1; they synchronize only at the same version, so upgrade both to one release; the agent keeps enforcing the state it holds`. The workload reads **Degraded** with that refusal (`sync.refusal` in the API, the refusal line of `innerwall workload status`), and the control plane logs `sync stream refused: the agent speaks another contract version` at warning level.

The v0.6 agent logs the refusal, keeps enforcing the table it installed from its persisted policy, and redials with its backoff, at most about five minutes apart; across a restart or a reboot it restores that policy as it always did. Its flow reports and credential renewals travel on calls of their own, which the contract version does not gate, so its flows keep arriving and its credential keeps renewing. It receives nothing on the stream, though: a policy edit, a label change, a mode change, or a peer's retirement made meanwhile does not reach that host until its agent is upgraded.

An agent upgraded before its control plane is in the mirror position: it applies nothing from a v0.6 control plane, keeps whatever the kernel holds, and redials until the control plane speaks its version.

### What an upgraded agent does

**Before its first snapshot.** On start, the v0.7 agent finds the earlier release's policy file (`policy.bin`) and no desired state of its own. It loads nothing from the file and leaves the kernel as it is, so the table the v0.6 agent installed keeps enforcing; the daemon logs `PERSISTED DESIRED STATE NOT RESTORED` with the reason, and the effective state it reports is `unknown`, naming the earlier release's policy file. Its heartbeat reports the table present.

**At its first snapshot.** The first snapshot after it connects rebuilds the table in the current layout, once, in one kernel transaction: the earlier table is replaced whole in that transaction, so no packet meets a mixture of the two. Each rule keeps the connection-mark value the earlier mark allocation (`marks.bin`) gave it, so connections admitted before the upgrade keep naming the rule that admitted them. Only once that desired state is installed is the earlier policy file removed; a crash before then finds it again and reports the same way. From then on every change is made in place.

**No reconciliation pass runs at the upgrade.** The rebuild is not reviewed against the connections already open. The first restrictive change on an enforced workload afterwards (a peer leaving a rule's set, a rule removed or narrowed, a move to enforced) runs a full pass, which reviews every connection a peer opened to the host, including ones admitted by rules removed long before the upgrade, and revokes those the installed rules do not admit ([connections already open](promotion-and-enforcement.md#connections-already-open)).

**A host rebooted before its first synchronization.** A reboot removes the earlier table, and the upgraded agent cannot restore anything from the earlier file, so the host comes up with no table and is **unenforced until it synchronizes**; nothing is installed in the table's place. The agent's effective state is `unknown`, naming the earlier file, and its start log (`PERSISTED DESIRED STATE NOT RESTORED`) and that reason say what the kernel holds: `no owned table is in the kernel, so nothing is enforced on this host until the first snapshot builds the table`. A heartbeat the agent sends before its snapshot is applied reports enforcement absent, so the workload reads **Enforcement removed on host**; while the control plane is unreachable the agent sends no heartbeat at all and the workload reads Offline, which does not tell this host apart from one that is enforcing. The first snapshot builds the table and, on an enforced workload, is followed by a full reconciliation pass, since nothing was enforced while the table was absent. To avoid the gap, keep the control plane reachable while agents are upgraded and do not reboot a host until its workload reads synced.

### The operator API and the console

The workload read no longer carries a per-workload policy version. `applied_version`, `latest_version` and `latest_rendered_at` are removed from `GET /api/v1/workloads` and `GET /api/v1/workloads/{id}`; their nearest values are `sync.inbound.effective.revision` (the revision the kernel enforces, as the agent read it back), `sync.inbound.desired.revision` and `sync.inbound.desired.rendered_at`. A set's membership changes advance its generation and no revision, so automation that compared the two version numbers to detect drift reads `sync.state` instead, or compares the revisions and looks at `sync.inbound.effective.sets_behind_floor` ([operator API](../reference/operator-api.md#effective-state-on-the-workload-read)). The rendered-policy read keeps its shape; its `version` is now the desired revision. The console's Workloads table shows an **Effective** revision where it showed an applied version, and `innerwall workload list` an `EFFECTIVE/DESIRED` column.
