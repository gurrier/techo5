//go:build !dot && !spot

package display

import (
	"image"
	"testing"
	"time"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/dashboard"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wifiqr"
)

// readCode is the QR code on the picture as a phone's camera would read it, and the white plate it is on.
func readCode(img *image.RGBA) (text string, plate image.Rectangle, err error) {
	for y := 0; y < img.Rect.Dy(); y++ {
		for x := 0; x < img.Rect.Dx(); x++ {
			if i := img.PixOffset(x, y); img.Pix[i] == 255 && img.Pix[i+1] == 255 && img.Pix[i+2] == 255 {
				plate = plate.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	bmp, _ := gozxing.NewBinaryBitmap(gozxing.NewHybridBinarizer(gozxing.NewLuminanceSourceFromImage(img)))
	res, err := qrcode.NewQRCodeReader().Decode(bmp, nil)
	if err != nil {
		return "", plate, err
	}
	return res.GetText(), plate, nil
}

// A QR code card on a drawn dashboard is a code that reads, as a phone's camera would read it, to the
// Wi-Fi network the card names, at every panel size, among other cards and alone on its view, where it
// is larger. With SHOW_PREVIEW set, each is written there to look at.
func TestDashboardDrawsAWifiCode(t *testing.T) {
	previewFont(t)
	at := time.Date(2026, 10, 4, 14, 7, 0, 0, time.Local)
	share := wifiqr.Share("Lakehouse Guests", "sunny-otter-42", wifiqr.TypeWPA, false)
	code := dashboard.Block{Code: &dashboard.Code{Title: "Guest Wi-Fi", Text: share, Note: "Lakehouse Guests"}}
	tile := func(name, value string) dashboard.Tile {
		return dashboard.Tile{Name: name, Icon: "lightbulb", Value: value, Tap: &dashboard.Action{Entity: "light.x", Service: "light.toggle"}}
	}
	among := dashboard.Drawn{Sections: []dashboard.Section{
		{Blocks: []dashboard.Block{{Heading: "Living room"}, {Tiles: []dashboard.Tile{
			tile("Ceiling", "Off"), tile("Lamp", "Off"), tile("Fan", "Off"), tile("Blinds", "Closed")}}}},
		{Blocks: []dashboard.Block{code}},
	}}
	alone := dashboard.Drawn{Sections: []dashboard.Section{{Blocks: []dashboard.Block{code}}}}

	for _, panel := range []struct {
		name       string
		wide, high int
	}{{"", showWide, showHigh}, {"-show8", show8Wide, show8High}, {"-skylight", skylightWide, skylightHigh}} {
		sides := map[string]int{}
		for name, view := range map[string]dashboard.Drawn{"among": among, "alone": alone} {
			img := image.NewRGBA(image.Rect(0, 0, panel.wide, panel.high))
			r := newRenderer(img)
			r.draw(scene{now: at, phase: "idle", showDash: true, dashMode: config.DashboardDrawn, drawn: view})
			text, plate, err := readCode(img)
			if err != nil || text != share {
				t.Errorf("%s %s: the code reads %q, %v", panel.name, name, text, err)
			}
			if net, err := wifiqr.Parse(text); err != nil || net.SSID != "Lakehouse Guests" || net.Passphrase != "sunny-otter-42" {
				t.Errorf("%s %s: joins %+v, %v", panel.name, name, net, err)
			}
			// A plate with whole pixels to a module, at least three of them: what a phone reads off a
			// screen at arm's length.
			if plate.Dx() != plate.Dy() || !plate.In(img.Rect) {
				t.Errorf("%s %s: the plate is %v", panel.name, name, plate)
			}
			c := codeFor(share)
			if px := plate.Dx() / (c.Size + 8); px < 3 || px*(c.Size+8) != plate.Dx() {
				t.Errorf("%s %s: %d pixels across for %d modules", panel.name, name, plate.Dx(), c.Size+8)
			}
			sides[name] = plate.Dx()
			// The code is not a tap, and takes none from the tiles beside it.
			if tiles, _ := r.dash(); (name == "among") != (len(tiles) == 4) {
				t.Errorf("%s %s: %d taps", panel.name, name, len(tiles))
			}
			writePreview(t, img, "dash-code-"+name+panel.name+".png")
		}
		if sides["alone"] <= sides["among"] {
			t.Errorf("%s: alone on its view the code is %d across, among cards %d: not larger", panel.name, sides["alone"], sides["among"])
		}
	}
}

// A code card with nothing to make a code from draws its reason and no code, as a card and as a page.
func TestDashboardCodeCardSaysItsProblem(t *testing.T) {
	previewFont(t)
	at := time.Date(2026, 10, 4, 14, 7, 0, 0, time.Local)
	bad := dashboard.Block{Code: &dashboard.Code{Title: "Guest Wi-Fi", Problem: "input_text.guest_password has no value now."}}
	for name, view := range map[string]dashboard.Drawn{
		"among": {Sections: []dashboard.Section{{Blocks: []dashboard.Block{{Heading: "Hall"}, bad}}}},
		"alone": {Sections: []dashboard.Section{{Blocks: []dashboard.Block{bad}}}},
	} {
		img := image.NewRGBA(image.Rect(0, 0, show8Wide, show8High))
		before := image.NewRGBA(img.Rect)
		r := newRenderer(img)
		r.draw(scene{now: at, phase: "idle", showDash: true, dashMode: config.DashboardDrawn, drawn: view})
		if _, plate, err := readCode(img); err == nil || plate.Dx() > show8Wide/10 {
			t.Errorf("%s: a code was drawn (%v, plate %v)", name, err, plate)
		}
		// Something is drawn all the same: the reason, not an empty page.
		empty := dashboard.Drawn{Sections: []dashboard.Section{{Blocks: []dashboard.Block{{Heading: "Hall"}}}}}
		newRenderer(before).draw(scene{now: at, phase: "idle", showDash: true, dashMode: config.DashboardDrawn, drawn: empty})
		same := true
		for i := range img.Pix {
			if img.Pix[i] != before.Pix[i] {
				same = false
				break
			}
		}
		if same {
			t.Errorf("%s: nothing says why there is no code", name)
		}
		writePreview(t, img, "dash-code-problem-"+name+".png")
	}
}
