// Package engine runs the Windows engine: PowerShell modules that are embedded
// in the program, unpacked to disk and started with Windows PowerShell 5.1.
//
// The engine owns the Windows profiles (safe, performance, aggressive) and
// keeps its own backups. This package gives them the same rules as every other
// command: preview first, administrator rights and a confirmation to apply,
// one JSON document, one rollback.
package engine

import (
	"path/filepath"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

// Commands returns the commands of this package.
func Commands() []*cli.Command {
	return []*cli.Command{
		{Path: "windows profile list", Summary: "The three Windows profiles: what they do, what they cost, which one fits this PC", Run: runProfileList},
		{Path: "windows profile apply", Summary: "Preview or apply a Windows profile: services, privacy, tasks, startup, power plan, network, apps",
			Usage:   profileApplyUsage,
			Mutates: true, Run: runProfileApply},
		{Path: "windows audit", Summary: "Report about this Windows: load, hardware, start-up, power plan, sound, interrupts, network adapters, FACEIT", Run: runAudit},
		{Path: "windows faceit", Summary: "Does this PC meet the published requirements of FACEIT Anti-Cheat? Read-only", Run: runFaceit},
		{Path: "windows healthcheck", Summary: "Health of Windows after a change: services, network, audio, devices, updates, errors, drift", Run: runHealth},
		{Path: "windows explain", Summary: "Every service, scheduled task and app: what each profile does with it, and why", Usage: explainUsage, Run: runExplain},
		{Path: "windows snapshot", Summary: "Record the configuration of Windows, to see later what changed", Usage: snapshotUsage, Run: runSnapshot},
		{Path: "windows snapshot list", Summary: "List the snapshots", Run: runSnapshotList},
		{Path: "windows snapshot compare", Summary: "What differs between a snapshot and now, or between two snapshots", Run: runSnapshotCompare},
	}
}

// BackupDir is the folder of the engine's backups: C:\ProgramData\Zazzop-CS2,
// the one the standalone toolkit uses as well, so its runs can be undone here.
func BackupDir(c *cli.Ctx) string {
	return filepath.Join(filepath.Dir(c.Paths.State), "Zazzop-CS2")
}
