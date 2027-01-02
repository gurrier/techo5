//go:build dot && donut && pascal

package speaker

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/asp"
)

// pascalMixer is a mixer file in the shape of Fire OS's, its filters made up: byte i of each path is i plus add.
func pascalMixer(speakerBytes int) string {
	path := func(name string, n, add int) string {
		var b strings.Builder
		fmt.Fprintf(&b, "<path name=%q>\n", name)
		for i := range n {
			fmt.Fprintf(&b, "<ctl name=\"biquad coefficients\" id=\"%d\" value=\"%02x\" />\n", i, (i+add)&0xff)
		}
		return b.String() + "</path>\n"
	}
	return "<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?>\n<mixer>\n" +
		path(speakerPath, speakerBytes, 1) + path(headphonePath, eqBytes, 2) + "</mixer>\n"
}

func pascalFile(t *testing.T, body string) []string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "mixer_paths.xml")
	if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return []string{filepath.Join(t.TempDir(), "missing.xml"), f}
}

func find(seq []kctl, name string) (kctl, bool) {
	for _, c := range seq {
		if c.name == name {
			return c, true
		}
	}
	return kctl{}, false
}

func TestTheEcho3TakesItsFiltersFromItsOwnFile(t *testing.T) {
	paths, ok := pascalPaths(pascalFile(t, pascalMixer(eqBytes)))
	if !ok {
		t.Fatal("the filters were not found")
	}
	for out, add := range map[Output]byte{OutputSpeaker: 1, OutputHeadphone: 2} {
		c, _ := find(paths[out], eqControl)
		if len(c.blob) != eqBytes || c.blob[0] != add || c.blob[116] != 116+add {
			t.Errorf("%s: filters %v", out, c.blob)
		}
	}
	if c, _ := find(paths[OutputSpeaker], "LO DAC Playback Switch"); c.level != 1 {
		t.Error("the speaker's path is not up")
	}
	if paths[OutputSpeaker][0].name != eqControl {
		t.Error("the speaker's output comes up before its filters are in")
	}
}

// Without its filters the tweeter would be sent the bass, so the speaker's path stays down. The jack still plays.
func TestTheEcho3sSpeakerStaysDownWithoutItsFilters(t *testing.T) {
	for name, body := range map[string]string{
		"no file":    "",
		"not enough": pascalMixer(eqBytes - 1),
		"not xml":    "<mixer><path",
	} {
		t.Run(name, func(t *testing.T) {
			paths, ok := pascalPaths(pascalFile(t, body))
			if ok {
				t.Fatal("the speaker was taken as tuned")
			}
			for _, n := range []string{"LO DAC Playback Switch", "LOL Output Mixer L_DAC Switch", "LOR Output Mixer R_DAC Switch"} {
				if c, have := find(paths[OutputSpeaker], n); !have || c.level != 0 {
					t.Errorf("%s is not held down", n)
				}
			}
			if _, have := find(paths[OutputSpeaker], eqControl); have {
				t.Error("filters were written that the unit does not have")
			}
			c, _ := find(paths[OutputHeadphone], eqControl)
			if !bytes.Equal(c.blob, flatFilters()) {
				t.Error("the jack does not play flat")
			}
		})
	}
}

// The ring must be over the 36 KB the AFE's SRAM takes: a smaller one panics the kernel.
func TestTheEcho3sRingStaysOutOfSRAM(t *testing.T) {
	for _, out := range []Output{OutputSpeaker, OutputHeadphone} {
		f := formatFor(out)
		if f.rate != 48000 || f.bits != 32 {
			t.Fatalf("%s: %d Hz %d-bit", out, f.rate, f.bits)
		}
		if b := period * periods * Channels * f.bits / 8; b <= 36<<10 {
			t.Errorf("%s: a ring of %d bytes", out, b)
		}
	}
}

// The mute is the first thing on and the last thing off.
func TestTheEcho3sAmplifierIsMutedFirstAndLetGoLast(t *testing.T) {
	if c := initSequence[0]; c.name != ampMute || c.value != "On" {
		t.Errorf("the start writes %v first", c)
	}
	if off := ampOff(); off[0].name != ampMute || off[0].value != "On" || off[1].name != AmpSwitch {
		t.Errorf("going off: %v", off)
	}
	on, unmute := ampOn(true)
	if len(on) != 1 || on[0].name != AmpSwitch || len(unmute) != 1 || unmute[0].value != "Off" {
		t.Errorf("going on: %v then %v", on, unmute)
	}
	if c := pathSequence[OutputHeadphone][0]; c.name != ampMute || c.value != "On" {
		t.Error("the jack's path does not mute the speaker first")
	}
}

func TestTheEcho3PlaysItsOwnTuning(t *testing.T) {
	if !DriverTuning || tuningSet != &asp.Lidar || !ownVolumeTable() {
		t.Error("the tuning is not the one this model's AFE.cfg names")
	}
}

// The jack is silent while the DAC's switch is on, which is how the card starts, and the speaker needs it on.
func TestTheEcho3sJackTurnsTheDACSwitchOff(t *testing.T) {
	for out, want := range map[Output]int32{OutputSpeaker: 1, OutputHeadphone: 0} {
		if c, have := find(pathSequence[out], dacMux); !have || c.level != want {
			t.Errorf("%s: %s is %d, want %d", out, dacMux, c.level, want)
		}
	}
	for name, seq := range map[string][]kctl{"the start": initSequence, "leaving the jack": headphoneOff} {
		if c, have := find(seq, dacMux); !have || c.level != 1 {
			t.Errorf("%s does not turn %s on", name, dacMux)
		}
	}
}

// The jack as an input leaves the speaker's own controls alone, and takes down all it puts up.
func TestTheEcho3sLineIn(t *testing.T) {
	b := boardLineIn
	if !HasLineIn || b.device != 2 || !b.wide {
		t.Errorf("line in %v, device %d, wide %v", HasLineIn, b.device, b.wide)
	}
	down := append(append([]kctl{}, b.quiet...), b.unroute...)
	for _, c := range b.up {
		if c.name == dacMux {
			continue // the speaker's too, and below
		}
		d, have := find(down, c.name)
		if !have || d.level != 0 || c.value != "" && d.value != "Off" {
			t.Errorf("%s stays up when the input closes", c.name)
		}
		if _, ours := find(pathSequence[OutputSpeaker], c.name); ours {
			t.Errorf("%s is the speaker's", c.name)
		}
	}
	for what, want := range map[string]struct {
		seq   []kctl
		level int32
	}{"before": {b.mute, 1}, "after": {b.unmute, 0}, "off": {b.quiet, 1}} {
		for _, n := range []string{"ADCFGA Left Mute Switch", "ADCFGA Right Mute Switch"} {
			if c, have := find(want.seq, n); !have || c.level != want.level {
				t.Errorf("%s: %s is %d, want %d", what, n, c.level, want.level)
			}
		}
	}
	// The signal gets in only with the DAC's switch off. It is on again before the jack's path is written, which turns
	// it off once more, and never after it.
	if c, have := find(b.up, dacMux); !have || c.level != 0 {
		t.Errorf("line in does not turn %s off", dacMux)
	}
	if c, have := find(b.quiet, dacMux); !have || c.level != 1 {
		t.Errorf("leaving line in does not turn %s on", dacMux)
	}
	if _, have := find(b.unroute, dacMux); have {
		t.Errorf("%s is written after the jack's path", dacMux)
	}
	// The jack plays only with the socket turned to the output.
	if c, have := find(pathSequence[OutputHeadphone], "MFP4 Gpio Mux"); !have || c.value != "Off" {
		t.Error("the jack's path does not turn the socket back to an output")
	}
}

// The mute is held until the codec's own start is over, and no longer than a moment.
func TestTheEcho3sMuteWaitsOutTheCodecsStart(t *testing.T) {
	held := time.Duration(unmutePeriods()) * period * time.Second / Rate
	if held < 450*time.Millisecond || held > 600*time.Millisecond {
		t.Errorf("the mute is let go %v after the stream starts, want 450 to 600 ms", held)
	}
}
