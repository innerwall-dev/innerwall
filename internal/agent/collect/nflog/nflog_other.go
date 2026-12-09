//go:build !linux

package nflog

import (
	"context"
	"errors"
	"log/slog"

	"github.com/nolateral/nolateral/internal/agent/collect"
	nolateralv1 "github.com/nolateral/nolateral/internal/gen/nolateral/v1"
)

// Source is the log event source; unsupported on this host.
type Source struct {
	Group      uint16
	Decide     func() nolateralv1.PolicyDecision
	Log        *slog.Logger
	Gaps       *collect.Gaps
	ReadBuffer int
}

var _ collect.Source = (*Source)(nil)

// Run implements collect.Source.
func (s *Source) Run(context.Context, func(collect.Observation)) error {
	return errors.New("nflog: log observation is supported on Linux only")
}
