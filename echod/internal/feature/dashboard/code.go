//go:build !dot

package dashboard

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/HuskerMinion/techo5/echod/internal/lib/wifiqr"
)

// A QR code card: the QR Code Generator card people add from HACS (custom:qr-code-card), read as that
// card writes it, so the same dashboard shows the same code in a browser. Its source says what the code
// holds: a Wi-Fi network for a guest's phone to join (wifi), words or an address as they are written
// (text), or an entity's state (entity). A Wi-Fi network's name and password are either written on the
// card or read from an entity, its state or one of its attributes, so the code follows a guest
// password Home Assistant changes.
//
// The device makes the code itself: nothing has to be installed in Home Assistant for it to be drawn.

// codeMost is the longest text a code is made from, in bytes. A longer one makes a code whose squares
// are too small for a phone to read off a screen this size.
const codeMost = 500

// codeValue is a value a code card gives: written on the card, or an entity's state or attribute.
type codeValue struct {
	plain, entity, attribute string
}

// set is whether the card gave the value at all.
func (v codeValue) set() bool { return v.plain != "" || v.entity != "" }

// codeValueOf reads a value: words, a number or a truth as YAML read them (a password of digits is a
// number there), or an entity with, perhaps, an attribute.
func codeValueOf(v any) codeValue {
	if m, ok := v.(raw); ok {
		return codeValue{entity: str(m, "entity"), attribute: str(m, "attribute")}
	}
	return codeValue{plain: scalar(v)}
}

// scalar is a value of a card or of an entity's attributes as words: a whole number without a decimal
// point, and nothing for a list, a map or no value.
func scalar(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	}
	return ""
}

// get is the value as it stands, or why there is none yet.
func (v codeValue) get(l look) (value, problem string) {
	if v.entity == "" {
		return v.plain, ""
	}
	e, ok := l.states[v.entity]
	if !ok {
		return "", "Home Assistant has no " + v.entity + "."
	}
	if v.attribute != "" {
		s := scalar(e.Attrs[v.attribute])
		if s == "" {
			return "", fmt.Sprintf("%s has no %s.", v.entity, v.attribute)
		}
		return s, ""
	}
	if e.State == "unavailable" || e.State == "unknown" || e.State == "" {
		return "", v.entity + " has no value now."
	}
	return e.State, ""
}

// codeNode is a QR code card.
type codeNode struct {
	title, source string
	text          codeValue // a text card's words, or an entity card's entity
	auth          string    // a Wi-Fi network's kind, as its share code names it
	ssid, pass    codeValue
	hidden        bool
}

// codeCard compiles a QR code card. A card that leaves source out is read by what it does give.
func (c *compiler) codeCard(card raw) node {
	n := codeNode{title: str(card, "title"), source: str(card, "source")}
	if n.source == "" {
		switch {
		case card["ssid"] != nil:
			n.source = "wifi"
		case str(card, "entity") != "":
			n.source = "entity"
		default:
			n.source = "text"
		}
	}
	switch n.source {
	case "text":
		n.text = codeValue{plain: scalar(card["text"])}
	case "entity":
		n.text = codeValue{entity: str(card, "entity")}
	case "wifi":
		n.ssid, n.pass = codeValueOf(card["ssid"]), codeValueOf(card["password"])
		n.hidden, _ = card["is_hidden"].(bool)
		// The card's own kinds are WEP, WPA and nopass. One that names none is open without a
		// password and WPA with one, and any other name (WPA2, WPA3) is WPA, which phones join both by.
		switch auth := strings.ToUpper(str(card, "auth_type")); {
		case auth == "WEP":
			n.auth = "WEP"
		case auth == "NOPASS" || (auth == "" && !n.pass.set()):
			n.auth = wifiqr.TypeOpen
		default:
			n.auth = wifiqr.TypeWPA
		}
	}
	for _, v := range []codeValue{n.text, n.ssid, n.pass} {
		c.follow(v.entity)
	}
	return n
}

func (n codeNode) blocks(l look) []Block {
	code := Code{Title: n.title}
	switch n.source {
	case "text", "entity":
		code.Text, code.Problem = n.text.get(l)
		if code.Text == "" && code.Problem == "" {
			code.Problem = "This card has no " + n.source + " to make a code from."
		}
	case "wifi":
		code.Text, code.Note, code.Problem = n.wifi(l)
	default:
		code.Problem = "A code card's source is text, entity or wifi, not " + n.source + "."
	}
	if len(code.Text) > codeMost {
		code.Text, code.Note, code.Problem = "", "", "That is too long for a code to be read off this screen."
	}
	return []Block{{Code: &code}}
}

// wifi is a Wi-Fi network's share code and its name, or why there is none.
func (n codeNode) wifi(l look) (text, name, problem string) {
	if !n.ssid.set() {
		return "", "", "This Wi-Fi code has no network name (ssid)."
	}
	name, problem = n.ssid.get(l)
	if problem != "" {
		return "", "", problem
	}
	pass := ""
	if n.auth != wifiqr.TypeOpen {
		if !n.pass.set() {
			return "", "", "This Wi-Fi code has no password."
		}
		if pass, problem = n.pass.get(l); problem != "" {
			return "", "", problem
		}
	}
	return wifiqr.Share(name, pass, n.auth, n.hidden), name, ""
}
