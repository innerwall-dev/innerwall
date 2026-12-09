import type { components, operations } from "./generated";

// The operator surface's shapes as the console names them. Every type
// here is an alias into src/api/generated.ts, which is generated from
// api/openapi.yaml; the description is the contract and nothing in this
// file restates a field.

type Schemas = components["schemas"];

export type Me = Schemas["Me"];
export type Problem = Schemas["Problem"];

export type Mode = Schemas["Mode"];
export type SyncState = Schemas["SyncState"];
export type Lifecycle = Schemas["Lifecycle"];
export type Verdict = Schemas["Verdict"];
export type Protocol = Schemas["Protocol"];
export type LabelMap = Schemas["LabelMap"];
export type Labels = Schemas["Labels"];
export type Workload = Schemas["Workload"];
export type WorkloadRef = Schemas["WorkloadRef"];
export type RenderedPolicy = Schemas["RenderedPolicy"];
export type RenderedRule = RenderedPolicy["rules"][number];
export type Flow = Schemas["Flow"];
export type FlowsPage = Schemas["FlowsPage"];
export type PeerRef = Schemas["PeerRef"];
export type RuleRef = Schemas["RuleRef"];
export type Rollup = Schemas["Rollup"];
export type EvidenceGaps = Schemas["EvidenceGaps"];
export type EvidenceGap = Schemas["EvidenceGap"];
export type RollupGroup = Rollup["groups"][number];
export type AddressGroup = Schemas["AddressGroup"];
export type RollupGrouping = NonNullable<
	operations["getFlowsRollup"]["parameters"]["query"]
>["group_by"];
export type Selector = Schemas["Selector"];
export type Rule = Schemas["Rule"];
// A persisted ruleset's rules are persisted rules; the generated type
// intersects the authored and persisted arrays, and TypeScript reads an
// element of that intersection as the authored form alone.
export type Ruleset = Omit<Schemas["Ruleset"], "rules"> & { rules: Rule[] };
export type RuleInput = Schemas["RuleInput"];
export type RulesetInput = Schemas["RulesetInput"];
export type Finding = Schemas["Finding"];
export type DryRunRequest =
	operations["renderDryRun"]["requestBody"]["content"]["application/json"];
export type DryRunResult = Schemas["DryRunResult"];
export type WorkloadDiff = DryRunResult["workloads"][number];
export type RenderedRuleDelta = Schemas["RenderedRuleDelta"];
export type Peer = Schemas["Peer"];
export type Entry = Schemas["Entry"];
export type Service = Schemas["Service"];
export type SelectorPreview =
	operations["previewSelector"]["responses"][200]["content"]["application/json"];
export type ModeChangeRequest = Schemas["ModeChangeRequest"];
export type ModeChangeAck = Schemas["ModeChangeAck"];
export type ResendSnapshotAck = Schemas["ResendSnapshotAck"];
export type RetirementAck = Schemas["RetirementAck"];
export type ProvisioningToken = Schemas["ProvisioningToken"];
export type TokenState = Schemas["TokenState"];
export type MintTokenRequest =
	operations["mintProvisioningToken"]["requestBody"]["content"]["application/json"];
export type MintedToken =
	operations["mintProvisioningToken"]["responses"][201]["content"]["application/json"];
export type WorkloadCounts = Schemas["WorkloadCounts"];
export type WorkloadsPage =
	operations["listWorkloads"]["responses"][200]["content"]["application/json"];

// ProblemTypeURN is the closed set of problem types the surface emits.
export type ProblemTypeURN = Problem["type"];

// The problem types the console branches on. Each value is checked
// against the description's closed set, so a type the surface stops
// emitting fails the build rather than going quietly unmatched.
export const ProblemType = {
	unauthenticated: "urn:nolateral:problem:unauthenticated",
	invalidCredentials: "urn:nolateral:problem:invalid-credentials",
	noPassword: "urn:nolateral:problem:no-password",
	crossOrigin: "urn:nolateral:problem:cross-origin",
	tooManyAttempts: "urn:nolateral:problem:too-many-attempts",
	invalidRequest: "urn:nolateral:problem:invalid-request",
	invalidParameter: "urn:nolateral:problem:invalid-parameter",
	matchCountMismatch: "urn:nolateral:problem:match-count-mismatch",
	preconditionFailed: "urn:nolateral:problem:precondition-failed",
	duplicateName: "urn:nolateral:problem:duplicate-name",
	alreadyRevoked: "urn:nolateral:problem:already-revoked",
	agentOffline: "urn:nolateral:problem:agent-offline",
	workloadRetired: "urn:nolateral:problem:workload-retired",
	validation: "urn:nolateral:problem:validation",
	notFound: "urn:nolateral:problem:not-found",
	methodNotAllowed: "urn:nolateral:problem:method-not-allowed",
	internal: "urn:nolateral:problem:internal",
} as const satisfies Record<string, ProblemTypeURN>;
