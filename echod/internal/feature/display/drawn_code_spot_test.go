//go:build spot

package display

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/dashboard"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wifiqr"
)

// On the Spot's round screen a QR code card reads too, as a phone's camera would read it: under a
// heading in the column, and alone on its view, where it is the page. With SHOW_PREVIEW set, each is
// written there to look at.
func TestSpotDashboardDrawsAWifiCode(t *testing.T) {
	at := time.Date(2026, 10, 4, 14, 7, 0, 0, time.Local)
	share := wifiqr.Share("Lakehouse Guests", "sunny-otter-42", wifiqr.TypeWPA, false)
	code := dashboard.Block{Code: &dashboard.Code{Title: "Guest Wi-Fi", Text: share, Note: "Lakehouse Guests"}}
	for name, view := range map[string]dashboard.Drawn{
		"among": {Sections: []dashboard.Section{{Blocks: []dashboard.Block{{Heading: "Hall"}, code}}}},
		"alone": {Sections: []dashboard.Section{{Blocks: []dashboard.Block{code}}}},
	} {
		r := spotRenderer()
		r.draw(roundScene{now: at, phase: "idle", showDash: true, dashMode: config.DashboardDrawn, drawn: view})
		img := r.dst
		bmp, _ := gozxing.NewBinaryBitmap(gozxing.NewHybridBinarizer(gozxing.NewLuminanceSourceFromImage(img)))
		res, err := qrcode.NewQRCodeReader().Decode(bmp, nil)
		if err != nil || res.GetText() != share {
			t.Errorf("%s: the code reads %v, %v", name, res, err)
		}
		if dir := os.Getenv("SHOW_PREVIEW"); dir != "" {
			f, err := os.Create(filepath.Join(dir, "spot-dash-code-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, img)
			f.Close()
		}
	}
}
