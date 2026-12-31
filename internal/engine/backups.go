package engine

import "strings"

const sessionPrefix = "engine-"

// sessionID names a run of the engine in the rollback list: the time stamp of
// its backup file, backup-20260101-120000.json.
func sessionID(backupFile string) string {
	return sessionPrefix + strings.TrimSuffix(strings.TrimPrefix(backupFile, "backup-"), ".json")
}
