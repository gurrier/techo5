//go:build dot && octave

package update

// archSuffix marks the Echo Studio's builds. No release carries one, so the Dot's releases, which this build
// looks at, offer it nothing rather than the Dot's program.
const archSuffix = "-octave"

// rootfsArch is a key no release publishes.
func rootfsArch() string { return arch + archSuffix }
