//go:build !linux

package agent

import (
	"context"
	"englishlisten/sdwan/internal/egress"
	"errors"
)

func applyEgress(context.Context, Config, egress.Plan) (*egress.Report, error) {
	return nil, errors.New("business egress hub requires Linux")
}
