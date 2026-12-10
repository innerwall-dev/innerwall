# ADR-0003: Enforce via native OS firewalls with an owned table, changed atomically

**Status:** Accepted

## Context

Enforcement could be built as a custom datapath (kernel module, packet-processing proxy, overlay) or by programming the packet filter every mainstream OS already ships. A custom datapath adds performance risk, kernel-compatibility burden, and an opaque failure mode to every host. Meanwhile, mutating firewall state that other software also manages is a classic source of rule-clobbering bugs and partial-application outages.

## Decision

- The agent programs the **native host firewall**: nftables on Linux (v1). The Windows filtering platform is the intended second backend behind the same enforcement interface.
- All NoLateral rules live in a **NoLateral-owned nftables table**, `nolateral`. The agent never edits rules outside its table and other software's tables are never touched. The one table outside it that the agent removes is the earlier release's own: the `inet` table `innerwall`, which an earlier release of this agent owned on the same host, when its rules are recognized as the ones that release wrote, once the owned table is installed and on the local kill switch; a table of that name that is not recognized is left in place (ADR-0025 decision 3). *(Amended 2026-12-09 and 2026-12-10; see Amendments.)*
- Ruleset application is **atomic**: every application is one kernel transaction that touches only what changes, so a host runs the state before it or the state after it, never a partially applied mixture. The owned table is built whole only when it is absent or of another layout (ADR-0024 decision 9). *(Amended 2026-09-13 and 2026-12-03; see Amendments.)*
- Flow collection starts from **conntrack** (universally available, zero kernel dependencies); eBPF-based collection is a later additive backend behind the collector interface, not a prerequisite.

## Consequences

- Near-zero datapath overhead; enforcement failure modes are inspectable with standard OS tooling.
- Coexistence with host-managed firewall rules is clean by construction (table ownership).
- Capability is bounded by what native filters express; that boundary is accepted for the problem domain (L3/L4 segmentation).
- Per-OS enforcement backends are required; the enforcement interface is the seam.

## Amendments

- **2026-09-13 (ADR-0020).** The core decision stands: the native host firewall, one owned table never mutated by or mutating other software, atomic application, conntrack first. The atomicity bullet is corrected in place to state the unit of atomicity precisely: a kernel transaction. A full apply replaces the table as a unit; a peer-only change updates the rule's named sets inside the owned table in one transaction, which is the high-churn path ADR-0015's rendered model was designed for. Both are all-or-nothing, and neither can leave a mixture of versions installed. ADR-0020 carries the enforcement design in full.
- **2026-12-03 (ADR-0024).** The core decision stands: the native host firewall, one owned table never mutated by or mutating other software, atomic application, conntrack first. The unit that is replaced atomically is no longer the table. The atomicity bullet is corrected in place: every application is one kernel transaction that touches only what changes, and the owned table is built whole only when it is absent or of another layout (ADR-0024 decision 9); the versions N and N+1 the bullet named are gone with the per-workload version. The title is corrected from "Enforce via native OS firewalls with an owned, atomically replaced ruleset" to "Enforce via native OS firewalls with an owned table, changed atomically".
- **2026-12-09 (PR #318, ADR-0025).** The product name and every identifier derived from it change to NoLateral by ADR-0025. The core decision stands: the native host firewall, one owned table never mutated by or mutating other software, atomic application, conntrack first. The ownership bullet is corrected in place to the new name and table, and gains the one exception ADR-0025 records: the agent removes the earlier release's own table, `innerwall`, after a convergence that leaves the owned table installed and on `nolateral-agent down`, and no other table.
- **2026-12-10 (PR #323, ADR-0025 as amended).** The core decision stands: the native host firewall, one owned table never mutated by or mutating other software, atomic application, conntrack first. The agent removed the `inet` table `innerwall` by family and name alone, so a table of that name that other software created would have gone with it. The ownership bullet is corrected in place: the exception is the earlier release's own table, recognized by its rules as ADR-0025 decision 3 now states, and a table of that name that is not recognized is left in place.
