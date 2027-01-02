//go:build dot && donut && pascal

package mic

import "github.com/HuskerMinion/techo5/echod/internal/lib/alsa"

// The Echo 3rd gen (pascal) capture path on Amazon's 4.4 kernel: seven microphones into four TLV320AIC3101s (ADC_A
// to ADC_D, i2c 0-0018 to 0-001b), on TDM into the MT8516's AFE, TDM_Capture (hw:0,1). It opens at 16 kHz, S32_LE,
// eight channels, 24 bits left-aligned in the 32. On unit 1 (2027-01-01) channels 0 to 6 read a quiet room at
// -57 to -59 dBFS at 20 dB of gain, and channel 7 is digital silence. The playback reference is DL1_AWB_Record
// (hw:0,7), as on the Echo Dot 3rd gen.
//
// The Echo Plus 2nd gen's four converters are wired the same way, with the center microphone on channel 6. That it is
// so here has not been checked with a tap test.
const (
	Channels      = 9
	CaptureDevice = pascalMicDevice

	// Mics is how many channels are microphones; RefFirst the first of the two reference channels.
	Mics     = 7
	RefFirst = 7
	Refs     = 2

	// maxMics is the largest Mics this build has to hold.
	maxMics = 7

	CenterMic = 6

	// CancelOnMix runs the echo canceller on the mix, as on the other Echos with seven microphones.
	CancelOnMix = true

	pascalMicDevice = 1
	pascalRefDevice = 7
)

// boardReferenceFollows reports whether a silent reference means a silent speaker: only while it is the card's own.
func boardReferenceFollows() bool { return pairedHardRef.Load() }

// adcs are the four converters the microphones arrive on (gain.go).
var adcs = []string{"A", "B", "C", "D"}

// pascalControls: the microphones are on the external converters, where the Dot 3 takes "INT ADC" (item 0). With the
// wrong one every sample is zero.
var pascalControls = []athenaControl{{"AIN Mux", 1}}

// pascalRefControls are DL1's two channels into the ones DL1_AWB_Record records.
var pascalRefControls = []athenaControl{
	{"O05 I05 Switch", 1},
	{"O06 I06 Switch", 1},
	{"O05 I07 Switch", 0},
	{"O06 I08 Switch", 0},
}

var pascalKernel = athenaKernel{
	micDevice:   pascalMicDevice,
	micChannels: 8,
	micUse:      Mics,
	micFull:     1 << 31,
	refDevice:   pascalRefDevice,
	refName:     "DL1_AWB_Record",
	refControls: pascalRefControls,
	controls:    pascalControls,
	softRef:     true,
	micRates:    []int{Rate},
	refRate:     Rate,
	// As the Dot 3's: 80 ms.
	micPeriods: 8,
	refPeriods: 8,
}

// boardKernel is the capture handed to the paired capture (athena.go).
var boardKernel = &pascalKernel

// MediaService is the init service that holds the capture device on Fire OS.
const MediaService = "media"

// VendorBeamformer is off: this Echo's coefficients have not been tried.
const VendorBeamformer = false

// vendorBeamformerSkipped is false: this board was never offered it.
const vendorBeamformerSkipped = false

// resetsOnMute is false until the mute latch has been tried with the capture open.
func resetsOnMute() bool { return false }

// openDevice is the paired capture: the microphones and the playback reference made into one frame.
func openDevice() (capture, error) { return openAthena() }

// setBoardGain is false: the gain is the converters' own PGA controls (applyGain).
func setBoardGain(*alsa.Mixer, int) bool { return false }
