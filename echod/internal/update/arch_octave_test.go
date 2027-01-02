//go:build dot && octave

package update

import "testing"

// The Studio looks at the Dot's releases, and must find nothing for itself in one.
func TestTheStudioIsNoDot(t *testing.T) {
	if archSuffix != "-octave" || rootfsArch() != arch+"-octave" {
		t.Errorf("the Studio takes %q and %q", archSuffix, rootfsArch())
	}
}
