//go:build dot && donut && pascal

package update

// archSuffix marks the Echo 3rd gen's builds. They are the Dot 3's with a capture and a speaker of their own, so a
// release that has only the Dot 3's "-donut" assets offers this device nothing (Manifest.Serves).
const archSuffix = "-pascal"

// rootfsArch is the key this device's root filesystem is published under: arm-pascal.
func rootfsArch() string { return arch }
