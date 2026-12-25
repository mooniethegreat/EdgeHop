package link

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"testing"
	"time"
)

type simulatedMac struct {
	inputs   chan Frame
	released chan struct{}
}

func (s *simulatedMac) Display() (Size, bool) { return Size{1440, 900}, true }
func (s *simulatedMac) Release()              { s.released <- struct{}{} }
func (s *simulatedMac) Apply(f Frame) error   { s.inputs <- f; return nil }
func setup(t *testing.T, dir string) *Manager {
	t.Helper()
	m, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	return m
}
func wait(t *testing.T, condition func() bool) {
	t.Helper()
	for deadline := time.Now().Add(4 * time.Second); !condition(); {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for state")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Real loopback TCP sockets exercise TLS framing, both approval paths,
// heartbeat expiry and the same stream code as the desktop processes.
func runPair(t *testing.T, win, mac *Manager, rx Receiver) func() {
	return duplex(t, win, mac, &simulatedMac{make(chan Frame, 16), make(chan struct{}, 4)}, rx)
}
func duplex(t *testing.T, win, mac *Manager, pc, rx Receiver) func() {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	a, err := net.Dial("tcp4", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	b, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 2)
	start := func(m *Manager, c net.Conn, r Receiver) {
		defer c.Close()
		isMac := r != nil
		if !isMac {
			r = pc
		}
		result <- m.handle(ctx, c, Endpoint{r, isMac}, m.cfg, m.gen, "test")
	}
	go start(win, a, nil)
	go start(mac, b, rx)
	return func() {
		cancel()
		a.Close()
		b.Close()
		for i := 0; i < 2; i++ {
			select {
			case <-result:
			case <-time.After(4 * time.Second):
				t.Fatal("stuck session")
			}
		}
	}
}
func TestMutualConsentReconnectAndDrop(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	rx := &simulatedMac{make(chan Frame, 8), make(chan struct{}, 4)}
	w, m := setup(t, a), setup(t, b)
	stop := runPair(t, w, m, rx)
	wait(t, func() bool { return w.State().Pending != nil && m.State().Pending != nil })
	if w.State().Pending.Code != m.State().Pending.Code {
		t.Fatal("codes differ")
	}
	w.State().Pending.Decide(true)
	wait(t, func() bool { return w.State().Mine && m.State().Theirs })
	if w.State().Live != nil || m.State().Live != nil || w.State().Paired {
		t.Fatal("one-sided consent")
	}
	m.State().Pending.Decide(true)
	wait(t, func() bool { return w.State().Live != nil && m.State().Live != nil })
	if !w.State().Paired || !m.State().Paired {
		t.Fatal("not paired")
	}
	session := w.State().Live
	if session.Size != (Size{1440, 900}) {
		t.Fatal("display")
	}
	for _, f := range []Frame{{Enter, 1399, 90}, {Move, 1, 0}, {Scroll, -120, 0}, {Button, 2, 1}, {Key, 0x41, 1}} {
		if f.Kind == Move {
			wait(t, func() bool { return session.Mode() == Sending })
		}
		if !session.Send(f) {
			t.Fatal("could not send")
		}
		select {
		case got := <-rx.inputs:
			if f != got {
				t.Fatalf("got %v want %v", got, f)
			}
		case <-time.After(time.Second):
			t.Fatal("input lost")
		}
	}
	stop()
	if session.Alive() || w.State().Live != nil || m.State().Live != nil || len(rx.released) != 1 {
		t.Fatal("failed to release")
	}
	w, m = setup(t, a), setup(t, b)
	stop = runPair(t, w, m, rx)
	wait(t, func() bool { return w.State().Live != nil })
	// Remaining idle for longer than a read timeout must not drop the connection.
	time.Sleep(2450 * time.Millisecond)
	if w.State().Live == nil || !w.State().Live.Alive() {
		t.Fatal("heartbeat timeout")
	}
	stop()
}
func TestRejectAndPinMismatch(t *testing.T) {
	rx := &simulatedMac{make(chan Frame, 8), make(chan struct{}, 4)}
	w, m := setup(t, t.TempDir()), setup(t, t.TempDir())
	stop := runPair(t, w, m, rx)
	wait(t, func() bool { return w.State().Pending != nil && m.State().Pending != nil })
	m.State().Pending.Decide(false)
	w.State().Pending.Decide(true)
	stop()
	if m.State().Paired || w.State().Paired || len(rx.inputs) != 0 {
		t.Fatal("declined pairing persisted")
	}
	cfg := secure(w.cert, "wrong", false)
	if cfg.VerifyConnection(tls.ConnectionState{}) == nil {
		t.Fatal("accepted missing certificate")
	}
	for _, server := range []bool{false, true} {
		bad := secure(w.cert, "bad pin", server)
		if bad.VerifyConnection(tls.ConnectionState{PeerCertificates: []*x509.Certificate{{RawSubjectPublicKeyInfo: []byte{1}}}}) == nil {
			t.Fatal("accepted substituted peer")
		}
	}
}
func TestPrivateAddresses(t *testing.T) {
	for host, want := range map[string]bool{"10.0.0.88": true, "192.168.0.6": true, "169.254.1.7": true, "172.18.1.1": true, "8.8.8.8": false, "127.0.0.1": false, "hostname": false, "::1": false, "0.0.0.0": false} {
		if local(host) != want {
			t.Fatal(host)
		}
	}
}
func TestNoStall(t *testing.T) {
	s := Session{out: make(chan Frame, 1), stop: make(chan struct{}, 1), done: make(chan struct{})}
	if !s.queue(Frame{}) || s.queue(Frame{}) || len(s.stop) != 1 {
		t.Fatal("overflow must stop the connection")
	}
}
