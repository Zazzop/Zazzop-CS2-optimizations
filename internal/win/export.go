package win

// PlaceboDefaults are the values `windows tweaks defaults --placebo` resets.
func PlaceboDefaults() []PlaceboDefault { return placeboDefaults }

// RemovableApps are the apps `windows debloat` may remove.
func RemovableApps() []AppxEntry { return appxCatalog }

// ProtectedApp reports an app that `windows debloat` never removes.
func ProtectedApp(name string) bool { return isProtectedAppx(name) }
