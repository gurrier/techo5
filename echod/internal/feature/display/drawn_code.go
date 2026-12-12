//go:build !dot

package display

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"sync"

	"rsc.io/qr"

	"github.com/HuskerMinion/techo5/echod/internal/feature/dashboard"
)

// A QR code card on the drawn dashboard: the card's title, the code on a white plate with the quiet
// zone a phone's camera needs around it, whatever the theme's colors, and a line under it (a Wi-Fi
// network's name). The only card of a view, it is the page: the code as large as the screen takes it,
// to be read from where a guest stands.

// codeSide is the most a code card's plate is across, in the sizes of drawn_cards.go.
const codeSide = 260

// codes are the codes last made: the page is drawn again for every step of a scroll, and the same
// words give the same squares.
var codes struct {
	sync.Mutex
	made map[string]*qr.Code
}

// codeFor is text as a QR code, or nil when no code holds it.
func codeFor(text string) *qr.Code {
	codes.Lock()
	defer codes.Unlock()
	if c, ok := codes.made[text]; ok {
		return c
	}
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		c = nil
	}
	if codes.made == nil || len(codes.made) >= 8 {
		codes.made = map[string]*qr.Code{}
	}
	codes.made[text] = c
	return c
}

// codePlate draws c in the middle of box, black on a white plate with the four-module quiet zone, as
// large as fits in whole pixels per module, and says where the plate went. Nothing is drawn, and the
// rectangle is empty, when box has no room for a pixel a module.
func (r *paint) codePlate(c *qr.Code, box image.Rectangle) image.Rectangle {
	if c == nil {
		return image.Rectangle{}
	}
	n := c.Size + 8
	px := min(box.Dx(), box.Dy()) / n
	if px < 1 {
		return image.Rectangle{}
	}
	side := px * n
	x, y := box.Min.X+(box.Dx()-side)/2, box.Min.Y+(box.Dy()-side)/2
	at := image.Rect(x, y, x+side, y+side)
	white := color.RGBA{255, 255, 255, 255}
	r.roundFill(at, float64(px*2), white, white)
	black := image.NewUniform(color.Black)
	for my := 0; my < c.Size; my++ {
		for mx := 0; mx < c.Size; mx++ {
			if c.Black(mx, my) {
				m := image.Rect(x+(mx+4)*px, y+(my+4)*px, x+(mx+5)*px, y+(my+5)*px)
				draw.Draw(r.dst, m, black, image.Point{}, draw.Src)
			}
		}
	}
	return at
}

// codeCard draws a QR code card at x, y, w wide, and says how tall it is. A card with nothing to make
// a code from says why instead.
func (r *paint) codeCard(c dashboard.Code, x, y, w int, pal dashPal) int {
	fc := r.faces()
	pad := r.s(cardPad) + r.s(4)
	titleH, noteH := 0, 0
	if c.Title != "" {
		titleH = r.s(cardTitleH)
	}
	if c.Note != "" {
		noteH = r.s(textLineH) + r.s(6)
	}

	if c.Text == "" {
		lines := r.wrapLines(fc.label, c.Problem, w-2*pad)
		h := pad*2 + titleH + len(lines)*r.s(textLineH)
		if !r.visible(y, y+h) {
			return h
		}
		r.card(image.Rect(x, y, x+w, y+h), pal.rad, pal.card)
		ty := y + pad
		if c.Title != "" {
			r.text(fc.labelBold, r.fit(fc.labelBold, c.Title, w-2*pad), x+pad, ty+r.s(26), pal.text)
			ty += titleH
		}
		for _, line := range lines {
			ty += r.s(textLineH)
			r.text(fc.label, line, x+pad, ty-r.s(8), pal.sub)
		}
		return h
	}

	// As wide as the card lets it up to codeSide, and no taller than leaves the whole card on the screen.
	side := min(w-2*pad, r.s(codeSide), r.h-2*r.s(dashSide)-2*pad-titleH-noteH)
	side = max(side, 0)
	h := pad*2 + titleH + side + noteH
	if !r.visible(y, y+h) {
		return h
	}
	r.card(image.Rect(x, y, x+w, y+h), pal.rad, pal.card)
	ty := y + pad
	if c.Title != "" {
		title := r.fit(fc.labelBold, c.Title, w-2*pad)
		r.text(fc.labelBold, title, x+(w-r.width(fc.labelBold, title))/2, ty+r.s(26), pal.text)
		ty += titleH
	}
	r.codePlate(codeFor(c.Text), image.Rect(x+pad, ty, x+w-pad, ty+side))
	if c.Note != "" {
		note := r.fit(fc.label, c.Note, w-2*pad)
		r.text(fc.label, note, x+(w-r.width(fc.label, note))/2, ty+side+noteH-r.s(8), pal.sub)
	}
	return h
}

// loneCode is the view's one card, when it has exactly one and it is a QR code.
func loneCode(v dashboard.Drawn) (dashboard.Code, bool) {
	if len(v.Sections) != 1 || len(v.Sections[0].Blocks) != 1 || v.Sections[0].Blocks[0].Code == nil {
		return dashboard.Code{}, false
	}
	return *v.Sections[0].Blocks[0].Code, true
}

// codePage draws a view's only QR code over the whole of area: the code as large as the screen takes
// it, with its title and the line under it beside it on a wide screen, under it on a tall one, and over
// and under it on the Spot's round one (codeRound). The page does not scroll.
func (r *paint) codePage(c dashboard.Code, area image.Rectangle, pal dashPal) {
	defer r.setDash(nil, area.Dy())
	in := area.Inset(r.s(dashSide))
	if r.round {
		in = in.Inset(in.Dx() * 14 / 100) // the square a circle holds
	}
	if c.Text == "" {
		paras := []string{c.Problem}
		if c.Title != "" {
			paras = []string{c.Title, c.Problem}
		}
		r.centeredWords(in.Inset(r.s(dashSide)), paras, false, stepsDown(48, 20, 4), pal.sub)
		return
	}

	var words []string
	for _, s := range []string{c.Title, c.Note} {
		if s != "" {
			words = append(words, s)
		}
	}
	code := codeFor(c.Text)
	if r.round {
		r.codeRound(c, code, area, pal)
		return
	}
	if len(words) == 0 {
		r.codePlate(code, in)
		return
	}
	// The words: the title in bold over the note, in the half of their box each, or the one there is
	// in the middle of it.
	say := func(box image.Rectangle) {
		if c.Title != "" && c.Note != "" {
			mid := box.Min.Y + box.Dy()/2
			r.wordsAt(image.Rect(box.Min.X, box.Min.Y, box.Max.X, mid-r.s(6)), c.Title, true, 1, pal.text)
			r.wordsAt(image.Rect(box.Min.X, mid+r.s(6), box.Max.X, box.Max.Y), c.Note, false, -1, pal.sub)
			return
		}
		r.wordsAt(box, words[0], c.Title != "", 0, pal.text)
	}
	if in.Dx() > in.Dy() {
		// Beside the code: the code takes the page's height, and no more than 60% of its width.
		plate := r.codePlate(code, image.Rect(in.Min.X, in.Min.Y, in.Min.X+min(in.Dy(), in.Dx()*60/100), in.Max.Y))
		say(image.Rect(plate.Max.X+r.s(32), in.Min.Y, in.Max.X, in.Max.Y))
		return
	}
	// Under the code.
	wordsH := in.Dy() * 26 / 100
	plate := r.codePlate(code, image.Rect(in.Min.X, in.Min.Y, in.Max.X, in.Max.Y-wordsH))
	say(image.Rect(in.Min.X, plate.Max.Y+r.s(8), in.Max.X, in.Max.Y))
}

// codeRound is codePage on the Spot's round screen: the code in the middle of the circle, as large as
// a square the circle holds whole, with its title in the room over it and the line that goes under it
// there, each no wider than the circle is at the area's edge.
func (r *paint) codeRound(c dashboard.Code, code *qr.Code, area image.Rectangle, pal dashPal) {
	cx, cy := r.w/2, r.h/2
	rad := float64(r.w) * 0.47 // clear of the rim
	band := 0
	if c.Title != "" || c.Note != "" {
		band = area.Dy() * 9 / 100
	}
	side := min(int(rad*math.Sqrt2), area.Dy()-2*band)
	plate := r.codePlate(code, image.Rect(cx-side/2, cy-side/2, cx+side-side/2, cy+side-side/2))
	if plate.Empty() {
		return
	}
	far := float64(max(cy-area.Min.Y, area.Max.Y-cy))
	half := int(math.Sqrt(max(rad*rad-far*far, 0)))
	if c.Title != "" {
		r.wordsAt(image.Rect(cx-half, area.Min.Y, cx+half, plate.Min.Y-r.s(4)), c.Title, true, 1, pal.text)
	}
	if c.Note != "" {
		r.wordsAt(image.Rect(cx-half, plate.Max.Y+r.s(4), cx+half, area.Max.Y), c.Note, false, -1, pal.sub)
	}
}

// wordsAt draws text as large as box takes it, up to a size that suits a page's caption, each line
// centered across the box. toward puts the lines at the foot of the box (1), at its head (-1) or in its
// middle (0), so that two boxes one over the other keep their words together.
func (r *paint) wordsAt(box image.Rectangle, text string, bold bool, toward int, c color.RGBA) {
	if box.Dx() <= 0 || box.Dy() <= 0 {
		return
	}
	lines, face, lineH := r.fitWords(bold, text, box.Dx(), box.Dy(), stepsDown(72, 20, 4))
	if face == nil {
		return
	}
	y := box.Min.Y + (box.Dy()-len(lines)*lineH)/2
	switch toward {
	case 1:
		y = box.Max.Y - len(lines)*lineH
	case -1:
		y = box.Min.Y
	}
	for _, line := range lines {
		r.text(face, line, box.Min.X+(box.Dx()-r.width(face, line))/2, y+face.Metrics().Ascent.Ceil(), c)
		y += lineH
	}
}
