# ADR-0025: The product is named NoLateral; the rename is a clean break, and the agent removes the earlier release's table

**Status:** Accepted
**Date:** 2026-12-09
**Supersedes in part:** ADR-0024 (decision 17)

## Context

A product's name is carried by far more than its prose. It is the module path every import names, the binaries an operator types, the package every wire method is addressed in, the scheme in every workload credential, the prefix a secret scanner keys on, the variables a deployment is configured by, the table an operator lists to see what a host enforces, and the directories that hold a host's state. Each of those is an interface something depends on, and each costs least to change before the project promises stability, which it has not yet done (ADR-0024 decision 15: the wire may break between releases before 1.0).

A name should state what the system does. This one confines every workload to the connections policy admits, so that a foothold on one workload does not become a path to the next: it stops lateral movement between workloads. NoLateral says that.

Three facts shape how the change is made.

- **v0.7.0 already breaks.** ADR-0024 rebuilds the wire contract, removes operator-surface fields and changes the agent's persisted format, and both ends of the wire are installed together. A release that already breaks every interface an operator holds is the cheapest place to break them once more, for a second reason, rather than in a later release that breaks nothing else.
- **Compatibility for names is not free.** Reading the earlier names beside the new ones means two identity schemes in the one package that parses identity (ADR-0016), two token prefixes in admission, two cookie names, two table names in every kernel read, two families of environment variables and two state directories, kept for as long as any earlier install might exist. Each pair is a place where the two names can disagree, each is code to test, and each must one day be removed by a change that breaks the same installs the rename would have broken now.
- **One thing on a moved host outlives its earlier agent.** Rules outlive the daemon (ADR-0024 decision 8), so a host whose earlier agent is stopped and removed still holds that agent's table in the kernel, enforcing what it last held. Nothing will change that table again. An agent that converges only its own table leaves such a host with two: one it manages and one that keeps dropping traffic no desired state asks to drop, which no surface reports.

## Decision

1. **The product is named NoLateral, and every identifier derived from the name changes with it.** Prose spells the name `NoLateral`; code, paths, packages, identifiers and every other machine-read form spell it `nolateral`. The token prefixes shorten it to `nl`; no command takes a short name, because `nl` is already a command on the hosts the agent runs on.

   | What | Earlier | Now |
   | --- | --- | --- |
   | Name in prose | Innerwall | NoLateral |
   | Go module | `github.com/innerwall-dev/innerwall` | `github.com/nolateral/nolateral` |
   | Control-plane binary and source directory | `innerwall`, `cmd/innerwall` | `nolateral`, `cmd/nolateral` |
   | Agent binary and source directory | `innerwall-agent`, `cmd/innerwall-agent` | `nolateral-agent`, `cmd/nolateral-agent` |
   | Wire package and its directory | `innerwall.v1`, `proto/innerwall/v1` | `nolateral.v1`, `proto/nolateral/v1` |
   | Environment variables | `INNERWALL_*` | `NOLATERAL_*` |
   | Owned nftables table, its rule comments, log prefix and layout marker | `innerwall` | `nolateral` |
   | Provisioning token prefix | `iw_` | `nl_` |
   | Operator token prefix | `iwo_` | `nlo_` |
   | Session cookie | `innerwall_session` | `nolateral_session` |
   | Problem types | `urn:innerwall:problem:*` | `urn:nolateral:problem:*` |
   | Workload identity, the one URI SAN | `innerwall://workload/<uuid>` | `nolateral://workload/<uuid>` |
   | Control-plane state directory | `/var/lib/innerwall` | `/var/lib/nolateral` |
   | Agent state directory | `/var/lib/innerwall-agent` | `/var/lib/nolateral-agent` |
   | Magic lines of the agent's files | `innerwall-*` | `nolateral-*` |
   | Default subject of a new signing authority | `Innerwall Root` | `NoLateral Root` |
   | Control-plane image | `ghcr.io/innerwall-dev/innerwall` | `ghcr.io/nolateral/nolateral` |
   | Release archives | `innerwall_<version>_*`, `innerwall-agent_<version>_*` | `nolateral_<version>_*`, `nolateral-agent_<version>_*` |
   | Compose service, database, role and TLS host name | `innerwall` | `nolateral` |
   | Compose state volume | `innerwall-state` | `nolateral-state` |
   | CI test database, role and variable | `innerwall_test`, `innerwall`, `INNERWALL_TEST_DATABASE_URL` | `nolateral_test`, `nolateral`, `NOLATERAL_TEST_DATABASE_URL` |
   | Console's stored theme key | `innerwall.console.theme` | `nolateral.console.theme` |

   The earlier name stays only where a statement about the earlier release must stay true: the release notes of earlier versions, the earlier release's table that the agent removes (decision 3), the guide for moving from the earlier release, the text of superseded decisions, and amendment notes dated before this record. *(Amended 2026-12-09; see Amendments.)*

2. **The rename is a clean break: v0.7.0 does not upgrade in place from any earlier release.** This decision replaces ADR-0024 decision 17, which said that an agent upgraded onto the earlier release's state loads nothing from its policy file, keeps the earlier table enforcing until the first snapshot rebuilds it, and carries the mark allocation over. The current decision is:

   - **Nothing an earlier install left is read, and nothing in this release looks for it.** The agent reads its own state directory, `/var/lib/nolateral-agent` unless it is told otherwise, and never the earlier one. Its key, credential and bundle come from enrolling against a v0.7.0 control plane. The control plane is configured by `NOLATERAL_*`, keeps its authority under `/var/lib/nolateral`, and under compose creates its own database and volume.
   - **What would carry identity across is refused by its form.** An earlier credential names its identity in the earlier scheme, which `internal/identity` does not parse (ADR-0016), and chains to an authority a new control plane did not create. An earlier provisioning or operator token carries a prefix admission refuses, and its stored digest covers the prefix. An earlier session cookie has a name the surface does not read. An earlier mark allocation carries the earlier magic line, does not verify, and a new allocation is started in its place.
   - **An earlier-format policy file still loads nothing.** ADR-0024 decision 8 stands: persisted state of an earlier format loads nothing, leaves the kernel as it is and is reported. The agent's files carry the `nolateral-*` magic lines, and a file under any other first line is not the agent's state and is handled as a corrupt one. The earlier release's policy file is not looked for: an agent pointed at a state directory an earlier release wrote finds no desired state of its own there, loads nothing, and leaves the file where it is. Pointing a v0.7.0 agent at an earlier state directory, or a v0.7.0 control plane at an earlier database or authority directory, is not a supported move and is not tested. *(Amended 2026-12-09; see Amendments.)*
   - **A host moves by enrolling again; a control plane moves by being installed anew.** On each host the earlier agent and its unit are stopped and removed, `nolateral-agent` is installed, and it enrolls against the v0.7.0 control plane with one of its tokens. The host becomes a new workload with the labels the token assigns, in visibility like every newly enrolled workload (ADR-0001), and starts a new mark allocation, so a connection opened under the earlier table, which keeps the value the earlier allocation wrote, attributes to whichever new rule holds that value, or to none, until it ends. A v0.7.0 control plane is a new stack: workloads, policy, tokens, the operator password, sessions, the signing authority and the flow history start empty, and the earlier control plane keeps serving the hosts not yet moved until it is retired. The upgrade guide carries the steps.
   - **The wire contract.** ADR-0024 decision 15 stands: there is no mixed-version operation, and both ends are installed together. The wire package is renamed in the same release whose wire ADR-0024 already breaks, and the contract version stays 1. An earlier agent cannot open a stream to a v0.7.0 control plane: its credential is refused at the handshake and its methods are addressed in the earlier package. It keeps enforcing what it holds, as fail static requires (ADR-0011).

3. **The owned table is `nolateral`, and the agent removes one table besides it: the `inet` table named `innerwall`.** That table is the one an earlier release of this same agent owned on this host. It is this agent's own earlier state, not another program's, and after the move nothing manages it.

   - **When.** After a convergence that leaves the owned table installed in the kernel, and never before, the reconciler removes a table of that family and name if the kernel holds one. The host is therefore never left with neither table while it moves, and never left with a table nothing manages. A host that never held it finds nothing and applies nothing for it. A removal that succeeds or finds nothing is not tried again by the same process; a failed removal is tried again at the next convergence, while the owned table enforces.
   - **The kill switch.** `nolateral-agent down` deletes the owned table and the `innerwall` table in one transaction, each whether or not the kernel holds it, and says which it removed, or that which were present could not be read. It works on a moved host without any control plane, as ADR-0011 requires of the local kill switch, and leaves every other table untouched.
   - **Why the one exception.** "Never touch firewall state outside the owned table" (ADR-0003) protects the state of other software on the host, and that protection stands whole. The earlier table is not other software's state; leaving it would keep a ruleset in force that no desired state describes, no surface reports and no command of this release would ever change. It is the one recorded exception, and it is bounded by family and name: no other table is read, written or removed.
   - **What the maintainer accepted.** A host moved from an enforced earlier install is not enforced again until its new workload is simulated and promoted. The new workload enrolls in visibility, whose table drops nothing, and the earlier table goes once that table is installed. The new identity has no evidence of its own, and visibility before enforcement (ADR-0001) applies to it as to every new workload; keeping the earlier table until promotion would instead leave a host enforcing what the control plane does not describe, while it reports the host in visibility.

4. **The license and contribution terms are unchanged.** The repository stays Apache-2.0 and every authored commit carries a DCO sign-off, as ADR-0013 decides. The name and marks that ADR-0013 reserves to the project are now the NoLateral name and marks.

## Consequences

- Every interface named after the product changes in one release, the one that already breaks the wire, and no code reads two names for the same thing. The identity parser, token admission, the session cookie and every kernel read each know one name.
- Upgrading means moving: a new control plane, and every host enrolled again. Policy is authored again and tokens minted again; the earlier control plane's history is not carried over and stays where it is until that control plane is retired.
- A moved host stops being enforced until its new workload is promoted, and the connections it already held are not reviewed until a restrictive change on an enforced direction runs a pass. Promotion needs the same evidence any new workload needs.
- Until they end, connections opened under the earlier table can be attributed to a rule of the new allocation that holds the same value, since the earlier allocation is not read.
- A table named `innerwall` in the `inet` family is removed on every host this agent converges, whoever created it. A host where other software uses that name loses that table; this record names that boundary rather than reading a table's contents to guess who owns it.
- The agent keeps removing the earlier table, which is removable once no earlier install is expected; a later record decides when. The code that recognized the earlier release's state files is removed (see Amendments).
- Records, documents, comments and identifiers state the current name; where the earlier name appears it is stating a fact about the earlier release.

## Amendments

- **2026-12-09 (issue #319): the earlier release's state files are no longer recognized.** The core decision stands, and is narrowed in the direction decision 2 already states: nothing in this release looks for what an earlier install left. The agent's code that recognized the earlier release's state files is removed. The magic line of persisted desired state accepts `nolateral-desired-v<n>` only; the policy kind, which only the earlier release wrote, is gone, and a file under any other first line is corrupt, as a foreign file already was. The earlier release's policy file is neither read, reported nor removed, and the mark allocation's load no longer adjusts an allocation kept under the earlier release's one reserved value, which no agent of this release writes. A file of this release's own format at another version still loads nothing and is reported as of an earlier or newer format (ADR-0024 decision 8). With the recognition goes a reason that judged what an earlier policy file implied by whether the `nolateral` table was present, and so said nothing was enforced on a host where the earlier table still was. Decision 1's list of where the earlier name stays, decision 2's bullet on an earlier-format policy file and the consequence that the agent keeps recognizing that file are corrected in place. Decision 3 is unchanged: the agent still removes the earlier release's table, and `nolateral-agent down` still removes both tables.
