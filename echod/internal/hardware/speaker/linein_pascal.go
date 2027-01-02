//go:build dot && donut && pascal

package speaker

// HasLineIn is true: the Echo 3rd gen's jack is an input too, as Fire OS had it.
const HasLineIn = true

// boardLineIn is Fire OS's "normal-capture line-in": the socket turned to the codec's input (MFP4), its amplifier and
// converter on, 6 dB in front of it. What that file leaves out is how the converter reaches the card's second capture
// device (MultiMedia1_Capture): I03 and I04, the codec's I2S link, into O09 and O10. I00 and I01 there are only zeros.
//
// dacMux is off for it, as for the jack as an output: while it is on, next to nothing of the signal gets in (-80 dBFS
// of a tone that is -30 with it off), and the speaker plays either way. Found on a unit on 2027-01-02. It goes back on
// in quiet and not in unroute, which is written after the jack's own path when the jack becomes an output.
//
// The link is the speaker's too, and the card refuses a stream whose samples are not as wide as the one already
// open, so the input is read in 32 bits. Both run on the codec's clock, so what comes in and what goes out keep the
// same pace.
var boardLineIn = &lineInPath{
	device: 2,
	wide:   true,
	mute:   lineInMute(1),
	up: []kctl{
		{name: "MFP4 Gpio Mux", value: "On"},
		{name: dacMux, level: 0},
		{name: "Mic PGA Switch", level: 1},
		{name: "PGA Level Volume", level: 12},
		{name: "Left Input Mixer IN1_L P Switch", level: 1},
		{name: "Right Input Mixer IN1_R P Switch", level: 1},
		{name: "O09 I03 Switch", level: 1},
		{name: "O10 I04 Switch", level: 1},
	},
	unmute: lineInMute(0),
	quiet: append(lineInMute(1),
		kctl{name: "Mic PGA Switch", level: 0},
		kctl{name: "MFP4 Gpio Mux", value: "Off"},
		kctl{name: dacMux, level: 1}),
	unroute: []kctl{
		{name: "Left Input Mixer IN1_L P Switch", level: 0},
		{name: "Right Input Mixer IN1_R P Switch", level: 0},
		{name: "PGA Level Volume", level: 0},
		{name: "O09 I03 Switch", level: 0},
		{name: "O10 I04 Switch", level: 0},
	},
}

func lineInMute(on int32) []kctl {
	return []kctl{{name: "ADCFGA Left Mute Switch", level: on}, {name: "ADCFGA Right Mute Switch", level: on}}
}
