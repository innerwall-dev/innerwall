package rendered

import (
	"fmt"
	"strings"

	nolateralv1 "github.com/nolateral/nolateral/internal/gen/nolateral/v1"
)

// RuleID returns the identity of the resolved rule rendered from authored
// rule authoredID for one protocol. A resolved rule carries exactly one
// protocol while an authored rule may permit several, so an authored rule
// renders to one resolved rule per protocol, each with its own identity,
// which a segment's rule keeps (ADR-0024 decision 2). The authored id is
// the prefix, so provenance is a string split away (ADR-0018).
func RuleID(authoredID string, p nolateralv1.Protocol) string {
	return authoredID + "/" + protoName(p)
}

// Provenance splits a resolved-rule id into the authored rule id and the
// protocol it was rendered for.
func Provenance(ruleID string) (authoredID string, p nolateralv1.Protocol, err error) {
	authoredID, suffix, ok := strings.Cut(ruleID, "/")
	if !ok || authoredID == "" {
		return "", nolateralv1.Protocol_PROTOCOL_UNSPECIFIED, fmt.Errorf("rendered: rule id %q is not <authored-id>/<protocol>", ruleID)
	}
	v, ok := nolateralv1.Protocol_value["PROTOCOL_"+strings.ToUpper(suffix)]
	if !ok || v == 0 {
		return "", nolateralv1.Protocol_PROTOCOL_UNSPECIFIED, fmt.Errorf("rendered: rule id %q names unknown protocol %q", ruleID, suffix)
	}
	return authoredID, nolateralv1.Protocol(v), nil
}

func protoName(p nolateralv1.Protocol) string {
	return strings.ToLower(strings.TrimPrefix(p.String(), "PROTOCOL_"))
}
