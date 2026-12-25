package link

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func endpoint() *simulatedMac { return &simulatedMac{make(chan Frame, 32), make(chan struct{}, 5)} }
func approve(t *testing.T, w, m *Manager) {
	t.Helper()
	wait(t, func() bool { return w.State().Pending != nil && m.State().Pending != nil })
	w.State().Pending.Decide(true)
	wait(t, func() bool { return w.State().Mine && m.State().Theirs })
	if w.State().Pending.Code != m.State().Pending.Code || !strings.Contains(w.State().Panel(false).Hint, "Mac") || !strings.Contains(m.State().Panel(true).Hint, "Your turn") {
		t.Fatal("unclear second approval")
	}
	m.State().Pending.Decide(true)
	wait(t, func() bool { return w.State().Live != nil && m.State().Live != nil })
}
func checkFrame(t *testing.T, r *simulatedMac, f Frame) {
	t.Helper()
	select {
	case got := <-r.inputs:
		if got != f {
			t.Fatalf("%v != %v", got, f)
		}
	case <-time.After(time.Second):
		t.Fatal("input not delivered")
	}
}
func TestBothDirectionsAndExclusiveControl(t *testing.T) {
	w, m := setup(t, t.TempDir()), setup(t, t.TempDir())
	pc, mac := endpoint(), endpoint()
	stop := duplex(t, w, m, pc, mac)
	defer stop()
	approve(t, w, m)
	for i := 0; i < 6; i++ {
		sender, target, rx := w, m, mac
		title := "PC controls Mac"
		if i%2 == 1 {
			sender, target, rx = m, w, pc
			title = "Mac controls PC"
		}
		tx, r := sender.State().Live, target.State().Live
		entry := Frame{Enter, 111, 222}
		if !tx.Send(entry) {
			t.Fatal("request")
		}
		checkFrame(t, rx, entry)
		wait(t, func() bool { return tx.Mode() == Sending && r.Mode() == Receiving })
		if r.Send(entry) || r.Send(Frame{Key, 65, 1}) {
			t.Fatal("echo or second owner")
		}
		if w.State().Panel(false).Title != title || m.State().Panel(true).Title != title {
			t.Fatal("disagree about direction")
		}
		for _, f := range []Frame{{Move, 111, 223}, {Button, 0, 1}, {Move, 100, 200}, {Button, 0, 0}, {Scroll, -120, 0}, {Key, 65, 1}, {Key, 65, 0}, {Leave, 0, 0}} {
			if !tx.Send(f) {
				t.Fatal(f)
			}
			checkFrame(t, rx, f)
			if f.Kind == Button && f.B == 1 && i < 2 {
				wait(t, func() bool { return tx.confirmed.Load() > 0 })
			}
		}
		wait(t, func() bool { return tx.Mode() == Idle && r.Mode() == Idle })
		if tx.Send(Frame{Key, 66, 1}) {
			t.Fatal("post-exit input")
		}
	}
}

type blocked struct {
	*simulatedMac
	gate chan struct{}
}

func (r *blocked) Apply(f Frame) error {
	<-r.gate
	return errors.New("cursor blocked")
}
func TestNoInputWithoutCursorAck(t *testing.T) {
	w, m := setup(t, t.TempDir()), setup(t, t.TempDir())
	b := &blocked{endpoint(), make(chan struct{})}
	stop := duplex(t, w, m, endpoint(), b)
	defer stop()
	approve(t, w, m)
	tx := w.State().Live
	tx.Send(Frame{Enter, 22, 99})
	if tx.Mode() != Requesting || tx.Send(Frame{Key, 65, 1}) {
		close(b.gate)
		t.Fatal("captured before cursor ack")
	}
	close(b.gate)
	wait(t, func() bool { return tx.Failed() && tx.Mode() == Idle })
	if tx.Send(Frame{Move, 5, 6}) || len(b.inputs) != 0 {
		t.Fatal("input after refusal")
	}
}
func TestUpgradeRequiresNewConsent(t *testing.T) {
	w, m := setup(t, t.TempDir()), setup(t, t.TempDir())
	stop := duplex(t, w, m, endpoint(), endpoint())
	approve(t, w, m)
	stop()
	// Simulate upgrade from a one-way pairing, preserving both peer identities.
	w.cfg.Duplex = false
	stop = duplex(t, w, m, endpoint(), endpoint())
	defer stop()
	approve(t, w, m)
}
