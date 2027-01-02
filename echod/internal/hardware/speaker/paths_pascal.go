//go:build dot && donut && pascal

package speaker

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/lib/asp"
)

// Output is one of the device's audio outputs.
type Output string

const (
	OutputSpeaker   Output = "speaker"
	OutputHeadphone Output = "headphone"
	// OutputBoth is the speaker and the jack at once, which this board does not do (HasBoth).
	OutputBoth Output = "both"
)

// The Echo 3rd gen (pascal) plays DL1 over I2S to a TLV320AIC32x4 (i2c 2-0018). Its left line output drives the
// woofer and its right one the tweeter, each behind filters that run in the codec, and HPL/HPR are the 3.5 mm jack.
// The player mixes the speaker to mono, so both drivers get the whole signal and the codec's filters split it.
//
// The paths are Fire OS's mixer_paths.xml, the filters read from the unit's own copy of it (Amazon's, so never kept
// here). Without them the tweeter would be sent the bass: the speaker then stays muted, rather than play like that.
//
// The amplifier has a switch and a mute of its own, and starts muted. They are used in the Echo 2nd gen's order
// (paths_radar_dot.go): mute on, path and filters, switch on, silence, and the mute let go last.

// vendorMixerFiles are where the unit's mixer file is read from: the boot script's copy, then Fire OS's own place.
var vendorMixerFiles = []string{"/store/techo5/mixer_paths.xml", "/vendor/etc/mixer_paths.xml"}

const (
	speakerPath   = "normal-playback speaker"
	headphonePath = "normal-playback headphone"

	eqControl = "biquad coefficients"
	// eqBytes is the filter chain's length, as the card's control has it.
	eqBytes = 117

	ampMute = "MFP Gpio Mute"
	// dacMux is the other way around from the Dots': off for the jack, on for the speaker, and on at start. Fire OS
	// sets it outside its mixer file. Found on a unit on 2027-01-01: the jack is silent while it is on.
	dacMux = "Audio_DacMux_Setting"
	loGain = "LO Driver Gain Volume"
	hpGain = "HP Driver Gain Volume"
)

// openSequence is the route DL1 needs before it opens: with no back end on, the card refuses it. The SoC's own codec
// has nothing on it here and stays off.
var openSequence = []kctl{
	{name: "O03 I05 Switch", level: 1},
	{name: "O04 I06 Switch", level: 1},
	{name: "O03 I07 Switch", level: 0},
	{name: "O04 I08 Switch", level: 0},
	{name: "INT ADDA O03_O04 Switch", level: 0},
	{name: "I2S O03_O04 Switch", level: 1},
}

// initSequence is written once at start, and by Close: muted, with the amplifier off.
var initSequence = slices.Concat([]kctl{
	{name: ampMute, value: "On"},
	{name: AmpSwitch, value: "Off"},
	{name: "MFP4 Gpio Mux", value: "Off"},
	{name: "PCM Playback Volume", level: 127}, // 0 dB; the volume is made in software
	{name: loGain, level: 6},                  // 0 dB
}, openSequence, headphoneOff)

var pathSequence, _ = pascalPaths(vendorMixerFiles)

// pascalPaths are the two outputs' paths, and whether the speaker's filters were found.
func pascalPaths(files []string) (map[Output][]kctl, bool) {
	speaker, jack, err := pascalFilters(files)
	if err != nil {
		slog.Error("speaker: no crossover filters from the unit's mixer file, so the speaker stays muted", "err", err)
	}
	lo := []kctl{}
	if speaker != nil {
		lo = append(lo, kctl{name: eqControl, blob: speaker})
	}
	lo = append(lo,
		kctl{name: dacMux, level: 1},
		kctl{name: "HPL Output Mixer L_DAC Switch", level: 0},
		kctl{name: "HPR Output Mixer R_DAC Switch", level: 0},
		kctl{name: "HP DAC Playback Switch", level: 0},
		kctl{name: "LOL Output Mixer L_DAC Switch", level: b2i(speaker != nil)},
		kctl{name: "LOR Output Mixer R_DAC Switch", level: b2i(speaker != nil)},
		kctl{name: "LO DAC Playback Switch", level: b2i(speaker != nil)},
	)
	hp := []kctl{
		{name: ampMute, value: "On"},
		{name: "MFP4 Gpio Mux", value: "Off"},
		{name: "LO DAC Playback Switch", level: 0},
		{name: "LOL Output Mixer L_DAC Switch", level: 0},
		{name: "LOR Output Mixer R_DAC Switch", level: 0},
		{name: eqControl, blob: jack},
		{name: "HPL Output Mixer L_DAC Switch", level: 1},
		{name: "HPR Output Mixer R_DAC Switch", level: 1},
		{name: "HP DAC Playback Switch", level: 1},
		{name: hpGain, level: 11},
		{name: dacMux, level: 0},
	}
	return map[Output][]kctl{OutputSpeaker: lo, OutputHeadphone: hp}, speaker != nil
}

func b2i(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

// pascalFilters are the speaker's and the jack's filters from the first file that has both. The jack falls back to
// flat ones; the speaker has no fallback.
func pascalFilters(files []string) (speaker, jack []byte, err error) {
	var errs []error
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		s, serr := mixerFilters(b, speakerPath)
		j, jerr := mixerFilters(b, headphonePath)
		if serr != nil || jerr != nil {
			errs = append(errs, fmt.Errorf("%s: %w", f, errors.Join(serr, jerr)))
			continue
		}
		slog.Info("speaker filters read from the unit's mixer file", "file", f)
		return s, j, nil
	}
	return nil, flatFilters(), errors.Join(errs...)
}

// flatFilters is a chain of five flat biquads a channel, which is how Fire OS has the jack's first ones.
func flatFilters() []byte {
	out := make([]byte, eqBytes)
	for i := 0; i+2 < 7*15; i += 15 {
		out[i], out[i+2] = 0x80, 0x01
	}
	return out
}

// mixerFilters is the filter chain path writes: every byte there, each once, in hex, and not all of them zero.
func mixerFilters(file []byte, path string) ([]byte, error) {
	var m struct {
		Paths []struct {
			Name string `xml:"name,attr"`
			Ctl  []struct {
				Name  string `xml:"name,attr"`
				ID    string `xml:"id,attr"`
				Value string `xml:"value,attr"`
			} `xml:"ctl"`
		} `xml:"path"`
	}
	d := xml.NewDecoder(strings.NewReader(string(file)))
	d.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	if err := d.Decode(&m); err != nil {
		return nil, err
	}
	for _, p := range m.Paths {
		if p.Name != path || len(p.Ctl) == 0 {
			continue
		}
		out, seen, loud := make([]byte, eqBytes), make([]bool, eqBytes), false
		n := 0
		for _, c := range p.Ctl {
			if c.Name != eqControl {
				continue
			}
			id, err := strconv.Atoi(c.ID)
			if err != nil || id < 0 || id >= eqBytes || seen[id] {
				return nil, fmt.Errorf("%s: filter byte %q is out of place", path, c.ID)
			}
			v, err := strconv.ParseUint(c.Value, 16, 8)
			if err != nil {
				return nil, fmt.Errorf("%s: filter byte %d is %q", path, id, c.Value)
			}
			out[id], seen[id], loud = byte(v), true, loud || v != 0
			n++
		}
		if n != eqBytes || !loud {
			return nil, fmt.Errorf("%s: %d usable filter bytes of %d", path, n, eqBytes)
		}
		return out, nil
	}
	return nil, fmt.Errorf("no path %q", path)
}

// headphoneOff takes the jack's path down when it is left.
var headphoneOff = []kctl{
	{name: dacMux, level: 1},
	{name: "HP DAC Playback Switch", level: 0},
}

// gainOnPath is off: what the speaker takes above 0 dB has not been measured.
const gainOnPath = false

func withSpeakerGain(seq []kctl, _ Output, _ int) []kctl { return seq }

func speakerGainControls(int) []kctl { return nil }

// jackState is the kernel's headphone jack switch, and jackPoll how often it is read.
const (
	jackState = "/sys/class/switch/h2w/state"
	jackPoll  = 500 * time.Millisecond
)

// DetectOutput picks the output to use: the jack while something is plugged in.
func DetectOutput() Output {
	b, err := os.ReadFile(jackState)
	if err != nil || strings.TrimSpace(string(b)) == "0" {
		return OutputSpeaker
	}
	return OutputHeadphone
}

// VolumeSteps is the number of volume steps; the range is config's.
const VolumeSteps = config.VolumeSteps

// volumeCurves are attenuation in dB per step, for an untuned speaker and for the jack. The speaker's is this model's
// music_volTab (Fire OS 8888's AFE.cfg); with the tuning, the unit's own copy of it is used (ownVolumeTable).
var volumeCurves = map[Output][VolumeSteps + 1]float64{
	OutputSpeaker: {
		-90, -60.2, -60.2, -50.1, -47.5, -44.5, -42, -39, -37, -34,
		-31, -29, -27, -26, -24.5, -23.5, -21, -19, -17, -15,
		-13.5, -12.5, -11.5, -10, -8, -6, -5, -4, -2, -1, 0,
	},
	OutputHeadphone: {
		-100, -39, -38, -36, -34, -33, -31, -29, -27, -26,
		-25, -24, -23, -21, -20, -19, -18, -17, -15, -14,
		-13, -12, -11, -9, -8, -7, -6, -4, -3, -2, 0,
	},
}

// The playback ring is over 36 KB, always: this AFE driver puts a smaller one in its SRAM, and clearing that panics
// the kernel (paths_donut.go). 48 kHz in 32-bit containers, six periods of 1024 frames, is 48 KB and 128 ms.
const (
	period  = 1024
	periods = 6
)

// DRAMHold is unused here.
const DRAMHold = ""

// startFull is off: no restart storm has been seen on this kernel.
const startFull = false

// softRef is on, for when DL1_AWB_Record does not open.
const softRef = true

// PlaybackDevice is DL1_Playback, at 48 kHz in S24_LE.
const (
	PlaybackDevice = 6
	hwTrimDB       = 0.0
)

func formatFor(Output) cardFormat { return cardFormat{rate: Rate, bits: 32, open: openSequence} }

// MediaService is the init service that owns Android's audio HAL on Fire OS.
const MediaService = "media"

// AmpSwitch is the speaker amplifier's switch.
const AmpSwitch = "Ext_Speaker_Amp_Switch"

// MuteSwitch is the amplifier's mute, and idleGate holds it while nothing plays. Without the filters the speaker has
// no path, so there is nothing for it to play.
var (
	MuteSwitch = ampMute
	idleGate   = &ampGate{mute: ampMute, muted: "On", unmuted: "Off"}
)

// The codec's start was heard as a pop: the mute was let go 20 ms after the stream began. Measured on a unit's own
// microphones on 2027-01-02, four starts each over a room at -60 dBFS: -25 at 20 ms, -33 at 75, -44 at 150, and the
// room alone from 300. The first periods only fill the ring, so the card has played 120 ms less than this.
func init() { unmuteWait = 500 * time.Millisecond }

// mayHaveTAS5805M is false: the codec is a TLV320AIC32x4.
const mayHaveTAS5805M = false

// OutputBoost is make-up gain on the output.
const OutputBoost = 1.0

// DriverTuning is Fire OS's own tuning, in front of the codec's filters. This model's AFE.cfg ("Hardware Definition":
// "Pascal") has the Echo Plus 2nd gen's chain: EQ_50, EQ_90 and EQ_100, a parametric EQ, MBCL and no trim. Its files
// are its own.
const DriverTuning = true

var tuningSet = &asp.Lidar

var (
	firstCurves      = map[string][VolumeSteps + 1]float64{}
	builtinMusicRows = map[string][VolumeSteps + 1]int{}
)

// HasJack is true. HasBoth is not tried.
const (
	HasJack = true
	HasBoth = false
)

// ownVolumeTable is true: the unit's AFE.cfg has a music volume table of 31 steps.
func ownVolumeTable() bool { return true }
