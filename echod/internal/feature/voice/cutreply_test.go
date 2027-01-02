package voice

import (
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// A wake word over a reply leaves a stop something to end for a moment; a button does not, nor does a wake
// word with no reply to cut off, and nor does one of a while ago.
func TestCutReply(t *testing.T) {
	c, _, _ := followUpRig(t, config.DeliveryWhole, config.ToneNone, true, true)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	v := &Voice{turn: c}

	c.phase = phaseReplying
	c.handle(event{kind: evStart, slot: 0, asked: true, at: now})
	if v.CutReply() {
		t.Fatal("a press over a reply counts as a wake word's")
	}

	c.clearPending()
	c.phase = phaseReplying
	c.handle(event{kind: evStart, slot: 0, woke: true, at: now})
	if !v.CutReply() || c.pending == nil {
		t.Fatalf("a wake word over a reply: cut=%v pending=%v", v.CutReply(), c.pending != nil)
	}
	now = now.Add(cutReplyFor)
	if v.CutReply() {
		t.Fatal("still cut off after cutReplyFor")
	}
	now = now.Add(-time.Second)
	c.handle(event{kind: evCancel})
	if c.pending != nil {
		t.Fatal("the turn the word asked for still waits after its stop")
	}
	v.turn.cutReplyAt.Store(0)
	if v.CutReply() {
		t.Fatal("a stop is taken twice")
	}
}
