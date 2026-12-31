package system

import "strings"

// CuratedServices are the services `system services set` may change.
func CuratedServices() []CuratedService { return curatedServices }

// ServiceGroup returns the group of a service that the service commands never
// change, "" for all others.
func ServiceGroup(name string) string { return neverTouchServices[strings.ToUpper(name)] }

// SafeTasks returns the paths `system tasks` may disable, with their profile.
func SafeTasks() map[string]string {
	out := map[string]string{}
	for _, t := range safeTasks {
		out[t.Path] = t.Profile
	}
	return out
}
