// Package link carries input only inside an approved, mutually pinned TLS session.
package link

import (
	"encoding/binary"
	"io"
	"net"
	"sync/atomic"
	"time"
)

const (
	hello    uint32 = 0x45480102 // EH, version 2
	accepted uint32 = 2
	ping     uint32 = 3
	ready    uint32 = 4
	granted  uint32 = 5
	denied   uint32 = 6
	Enter    uint32 = 10 + iota
	Move
	Button
	Scroll
	Key
	Leave
)

// Input frames are fixed length. Coordinates are absolute destination display points.
// For Button and Key, A is the button number or Windows virtual key, B is 1 for down.
type Frame struct {
	Kind uint32
	A, B int32
}
type Size struct{ Width, Height int32 }

func write(c net.Conn, f Frame) error {
	var buf [12]byte
	binary.BigEndian.PutUint32(buf[:], f.Kind)
	binary.BigEndian.PutUint32(buf[4:], uint32(f.A))
	binary.BigEndian.PutUint32(buf[8:], uint32(f.B))
	_, err := c.Write(buf[:])
	return err
}
func read(c net.Conn) (Frame, error) {
	var b [12]byte
	if _, err := io.ReadFull(c, b[:]); err != nil {
		return Frame{}, err
	}
	return Frame{binary.BigEndian.Uint32(b[:]), int32(binary.BigEndian.Uint32(b[4:])), int32(binary.BigEndian.Uint32(b[8:]))}, nil
}

// Each native UI thread writes to its session. A stalled peer must never
// hold up a low-level input callback or leave a button stuck.
type Session struct {
	Size
	out       chan Frame
	stop      chan struct{}
	done      chan struct{}
	mode      atomic.Uint32
	failed    atomic.Bool
	aborting  atomic.Bool
	moves     atomic.Uint64
	confirmed atomic.Uint32
}

func (s *Session) queue(f Frame) bool {
	select {
	case <-s.done:
		return false
	default:
	}
	select {
	case s.out <- f:
		return true
	default:
		s.Abort()
		return false
	}
}
func (s *Session) Abort() {
	s.aborting.Store(true)
	select {
	case s.stop <- struct{}{}:
	default:
	}
}
func (s *Session) Alive() bool {
	if s.aborting.Load() {
		return false
	}
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

type Receiver interface {
	Display() (Size, bool)
	Apply(Frame) error
	Release()
}

func (m *Manager) stream(c net.Conn, rx Receiver, gen uint64) error {
	if rx == nil {
		return errProtocol
	}
	local, ok := rx.Display()
	if !ok {
		local = Size{}
	}
	if err := write(c, Frame{ready, local.Width, local.Height}); err != nil {
		return err
	}
	peer, err := read(c)
	if err != nil {
		return err
	}
	if peer.Kind != ready {
		return errProtocol
	}
	if !ok || peer.A == 0 {
		return errPermission
	}
	size := Size{peer.A, peer.B}
	if size.Width < 32 || size.Height < 32 || size.Width > 65536 || size.Height > 65536 {
		return errProtocol
	}
	s := &Session{Size: size, out: make(chan Frame, 256), stop: make(chan struct{}, 1), done: make(chan struct{})}
	m.mu.Lock()
	if m.gen != gen {
		m.mu.Unlock()
		return errDenied
	}
	m.state.Live = s
	m.state.Message = "Connected"
	m.mu.Unlock()
	defer func() {
		close(s.done)
		if rx != nil {
			rx.Release()
		}
		c.Close()
		m.mu.Lock()
		m.state.Live = nil

		m.mu.Unlock()
	}()
	// Heartbeats flow in both directions even when the mouse is stationary.
	// Keep the single writer independent of local hooks.
	go func() {
		defer c.Close()
		tick := time.NewTicker(450 * time.Millisecond)
		defer tick.Stop()
		for {
			var f Frame
			select {
			case <-s.stop:
				return
			case <-s.done:
				return
			case f = <-s.out:
			case <-tick.C:
				if rx != nil {
					if now, ok := rx.Display(); !ok || local != now {
						return
					}
				}
				f.Kind = ping
				if s.Mode() == Receiving {
					f.A = int32(s.moves.Load())
					f.B = 1
				}
			}
			c.SetWriteDeadline(time.Now().Add(1500 * time.Millisecond))
			if write(c, f) != nil {
				return
			}
		}
	}()
	for {
		c.SetReadDeadline(time.Now().Add(2200 * time.Millisecond))
		f, err := read(c)
		if err != nil {
			return err
		}
		if !s.Alive() {
			return errDenied
		}
		if f.Kind == ping {
			if f.B == 1 && s.Mode() == Sending {
				s.confirmed.Store(uint32(f.A))
			}
			continue
		}
		switch f.Kind {
		case Enter:
			if !s.mode.CompareAndSwap(Idle, Receiving) {
				if !s.queue(Frame{Kind: denied}) {
					return errProtocol
				}
				continue
			}
			// Do not take the sender's input until the remote pointer actually moved.
			if err := rx.Apply(f); err != nil {
				rx.Release()
				s.failed.Store(true)
				s.mode.Store(Idle)
				if !s.queue(Frame{Kind: denied}) {
					return errProtocol
				}
				continue
			}
			s.failed.Store(false)
			s.moves.Store(0)
			if !s.queue(Frame{Kind: granted}) {
				return errProtocol
			}
		case granted:
			if !s.mode.CompareAndSwap(Requesting, Sending) {
				return errProtocol
			}
		case denied:
			s.failed.Store(true)
			if !s.mode.CompareAndSwap(Requesting, Idle) {
				return errProtocol
			}
		case Move, Button, Scroll, Key, Leave:
			if s.Mode() != Receiving {
				return errProtocol
			}
			if err := rx.Apply(f); err != nil {
				return err
			}
			if f.Kind == Move {
				s.moves.Add(1)
			}
			if f.Kind == Leave {
				s.mode.Store(Idle)
			}
		default:
			return errProtocol
		}
	}
}

const (
	Idle uint32 = iota
	Requesting
	Sending
	Receiving
)

func (s *Session) Mode() uint32 {
	if s == nil || !s.Alive() {
		return Idle
	}
	return s.mode.Load()
}
func (s *Session) Failed() bool { return s != nil && s.failed.Load() }
func (s *Session) Moves() uint64 {
	if s == nil {
		return 0
	}
	return s.moves.Load()
}

func (s *Session) Send(f Frame) bool {
	if !s.Alive() {
		return false
	}
	switch f.Kind {
	case Enter:
		if !s.mode.CompareAndSwap(Idle, Requesting) {
			return false
		}
		s.failed.Store(false)
		s.confirmed.Store(0)
		s.moves.Store(0)
	case Leave:
		if !s.mode.CompareAndSwap(Sending, Idle) {
			return false
		}
	case Move, Key, Button, Scroll:
		if s.Mode() != Sending {
			return false
		}
		if f.Kind == Move {
			s.moves.Add(1)
		}
	default:
		return false
	}
	return s.queue(f)
}
