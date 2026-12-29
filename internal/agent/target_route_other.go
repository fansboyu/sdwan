//go:build !linux && !windows

package agent

import "context"

func targetUsesTunnel(context.Context, string, string) bool { return false }
