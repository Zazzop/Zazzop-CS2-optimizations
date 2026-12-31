package cli

import (
	"context"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

// Fork returns an independent context for one command run by a front end:
// same system access, its own output, options and rollback session.
func (c *Ctx) Fork(ctx context.Context, ui *core.UI, opts Options, argv []string) *Ctx {
	return &Ctx{
		Context: ctx, UI: ui, Run: c.Run, Reg: c.Reg, Paths: c.Paths, Cfg: c.Cfg, Log: c.Log, Opts: opts,
		Elevated: c.Elevated, ForeignUserSID: c.ForeignUserSID, Argv: append([]string{"cs2opt"}, argv...),
	}
}
