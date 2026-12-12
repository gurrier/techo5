//go:build !dot

package dashboard

import (
	"strings"
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wifiqr"
)

// codeOf is the one QR code block a card comes to with what Home Assistant says in states.
func codeOf(t *testing.T, card raw, states map[string]hass.LiveEntity) (Code, needs) {
	t.Helper()
	n, need := compileCard(card)
	if _, ok := n.(codeNode); !ok {
		t.Fatalf("compiled to %T", n)
	}
	b := n.blocks(look{states: states})
	if len(b) != 1 || b[0].Code == nil {
		t.Fatalf("blocks %+v", b)
	}
	return *b[0].Code, need
}

// A QR code card for a Wi-Fi network is a code a phone joins the network from, with the network's
// name under it: the card as the HACS QR Code Generator card writes it.
func TestACodeCardForWifi(t *testing.T) {
	c, need := codeOf(t, raw{"type": "custom:qr-code-card", "source": "wifi", "title": "Guest Wi-Fi",
		"auth_type": "WPA", "ssid": "Guests; upstairs", "password": `pass:word"1`}, nil)
	if c.Title != "Guest Wi-Fi" || c.Note != "Guests; upstairs" || c.Problem != "" {
		t.Errorf("code %+v", c)
	}
	net, err := wifiqr.Parse(c.Text)
	if err != nil || net.SSID != "Guests; upstairs" || net.Passphrase != `pass:word"1` || net.Type != wifiqr.TypeWPA || net.Hidden {
		t.Errorf("the code %q reads as %+v, %v", c.Text, net, err)
	}
	if len(need.entities) != 0 {
		t.Errorf("follows %v", need.entities)
	}

	// A password of digits is a number once YAML has read it, and a hidden network says so.
	c, _ = codeOf(t, raw{"type": "custom:qr-code-card", "source": "wifi", "auth_type": "WPA", "ssid": "Guests",
		"password": 12345678.0, "is_hidden": true}, nil)
	if net, err := wifiqr.Parse(c.Text); err != nil || net.Passphrase != "12345678" || !net.Hidden {
		t.Errorf("the code %q reads as %+v, %v", c.Text, net, err)
	}

	// An open network has no password in its code, whatever the card gives.
	c, _ = codeOf(t, raw{"type": "custom:qr-code-card", "source": "wifi", "auth_type": "nopass", "ssid": "Open", "password": "x"}, nil)
	if c.Text != "WIFI:T:nopass;S:Open;;" {
		t.Errorf("an open network's code is %q", c.Text)
	}
	// A card that names no kind is WPA with a password and open without, and one that names no source
	// but a network is a Wi-Fi card.
	c, _ = codeOf(t, raw{"type": "custom:qr-code-card", "ssid": "Guests", "password": "eightchar"}, nil)
	if c.Text != "WIFI:T:WPA;S:Guests;P:eightchar;;" {
		t.Errorf("with no auth_type and a password: %q", c.Text)
	}
	c, _ = codeOf(t, raw{"type": "custom:qr-code-card", "source": "wifi", "ssid": "Guests"}, nil)
	if c.Text != "WIFI:T:nopass;S:Guests;;" {
		t.Errorf("with no auth_type and no password: %q", c.Text)
	}
	c, _ = codeOf(t, raw{"type": "custom:qr-code-card", "source": "wifi", "auth_type": "wpa2", "ssid": "Guests", "password": "eightchar"}, nil)
	if c.Text != "WIFI:T:WPA;S:Guests;P:eightchar;;" {
		t.Errorf("auth_type wpa2: %q", c.Text)
	}
}

// The network's name and password can each be an entity's state or one of its attributes, which the
// page follows, so the code changes when Home Assistant changes the guest password.
func TestACodeCardReadsItsWifiFromEntities(t *testing.T) {
	card := raw{"type": "custom:qr-code-card", "source": "wifi", "auth_type": "WPA",
		"ssid":     raw{"entity": "sensor.guest_network", "attribute": "ssid"},
		"password": raw{"entity": "input_text.guest_password"}}
	states := map[string]hass.LiveEntity{
		"sensor.guest_network":      {ID: "sensor.guest_network", State: "on", Attrs: map[string]any{"ssid": "Guests"}},
		"input_text.guest_password": {ID: "input_text.guest_password", State: "first-password", Attrs: map[string]any{}},
	}
	c, need := codeOf(t, card, states)
	if c.Text != "WIFI:T:WPA;S:Guests;P:first-password;;" || c.Note != "Guests" {
		t.Errorf("code %+v", c)
	}
	if len(need.entities) != 2 {
		t.Errorf("follows %v, want the network's entity and the password's", need.entities)
	}
	states["input_text.guest_password"] = hass.LiveEntity{ID: "input_text.guest_password", State: "second-password"}
	if c, _ := codeOf(t, card, states); c.Text != "WIFI:T:WPA;S:Guests;P:second-password;;" {
		t.Errorf("after the password changed: %q", c.Text)
	}

	// With no value to read there is no code, and the card says which entity is why.
	for name, st := range map[string]map[string]hass.LiveEntity{
		"an entity Home Assistant does not have": {"sensor.guest_network": states["sensor.guest_network"]},
		"an unavailable entity": {"sensor.guest_network": states["sensor.guest_network"],
			"input_text.guest_password": {ID: "input_text.guest_password", State: "unavailable"}},
		"a missing attribute": {"sensor.guest_network": {ID: "sensor.guest_network", State: "on"},
			"input_text.guest_password": states["input_text.guest_password"]},
	} {
		c, _ := codeOf(t, card, st)
		if c.Text != "" || c.Note != "" || !strings.Contains(c.Problem, "guest_") {
			t.Errorf("%s: %+v", name, c)
		}
	}
}

// A Wi-Fi card missing its network's name or its password says so and draws no code.
func TestACodeCardSaysWhatIsMissing(t *testing.T) {
	for name, card := range map[string]raw{
		"no ssid":        {"type": "custom:qr-code-card", "source": "wifi", "auth_type": "WPA", "password": "eightchar"},
		"no password":    {"type": "custom:qr-code-card", "source": "wifi", "auth_type": "WPA", "ssid": "Guests"},
		"no text":        {"type": "custom:qr-code-card", "source": "text"},
		"no entity":      {"type": "custom:qr-code-card", "source": "entity"},
		"another source": {"type": "custom:qr-code-card", "source": "nfc", "text": "x"},
		"too long":       {"type": "custom:qr-code-card", "source": "text", "text": strings.Repeat("x", codeMost+1)},
	} {
		if c, _ := codeOf(t, card, nil); c.Text != "" || c.Problem == "" {
			t.Errorf("%s: %+v", name, c)
		}
	}
}

// The card's other sources: words as they are written, and an entity's state.
func TestACodeCardForTextAndAnEntity(t *testing.T) {
	c, _ := codeOf(t, raw{"type": "custom:qr-code-card", "source": "text", "text": "https://example.com/menu", "title": "Menu"}, nil)
	if c.Text != "https://example.com/menu" || c.Title != "Menu" || c.Note != "" || c.Problem != "" {
		t.Errorf("text: %+v", c)
	}
	// The card's default source is text.
	if c, _ := codeOf(t, raw{"type": "custom:qr-code-card", "text": "hello"}, nil); c.Text != "hello" {
		t.Errorf("no source: %+v", c)
	}
	states := map[string]hass.LiveEntity{"sensor.invite": {ID: "sensor.invite", State: "https://example.com/i/42"}}
	c, need := codeOf(t, raw{"type": "custom:qr-code-card", "source": "entity", "entity": "sensor.invite"}, states)
	if c.Text != "https://example.com/i/42" || len(need.entities) != 1 || need.entities[0] != "sensor.invite" {
		t.Errorf("entity: %+v, follows %v", c, need.entities)
	}
}
