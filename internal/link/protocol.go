// Package link carries input only inside an approved, mutually pinned TLS session.
package link

import (
	"encoding/binary"
	"io"
	"net"
	"time"
)

const (
	hello    uint32 = 0x45480101 // EH, version 1
	accepted uint32 = 2
	ping     uint32 = 3
	ready    uint32 = 4
	Enter    uint32 = 10 + iota
	Move
	Button
	Scroll
	Key
	Leave
)

// Input frames are fixed length. Coordinates are absolute Mac display points.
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

// Only the Windows UI thread writes to a Session. A stalled peer must never
// hold up a low-level input callback or leave a button stuck.
type Session struct {
	Size
	out  chan Frame
	stop chan struct{}
	done chan struct{}
}

func (s *Session) Send(f Frame) bool {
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
	select {
	case s.stop <- struct{}{}:
	default:
	}
}
func (s *Session) Alive() bool {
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
	var size Size
	if rx != nil {
		var ok bool
		size, ok = rx.Display()
		if !ok {
			_ = write(c, Frame{Kind: ready})
			return errPermission
		}
		if err := write(c, Frame{ready, size.Width, size.Height}); err != nil {
			return err
		}
	} else {
		f, err := read(c)
		if err != nil {
			return err
		}
		if f.Kind != ready {
			return errProtocol
		}
		if f.A == 0 {
			return errPermission
		}
		size = Size{f.A, f.B}
	}
	if size.Width < 32 || size.Height < 32 || size.Width > 65536 || size.Height > 65536 {
		return errProtocol
	}
	s := &Session{size, make(chan Frame, 256), make(chan struct{}, 1), make(chan struct{})}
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
		m.state.Remote = false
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
					if now, ok := rx.Display(); !ok || size != now {
						return
					}
				}
				f.Kind = ping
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
		if f.Kind == ping {
			continue
		}
		if rx == nil || f.Kind < Enter || f.Kind > Leave {
			return errProtocol
		}
		if err := rx.Apply(f); err != nil {
			return err
		}
		if f.Kind == Enter || f.Kind == Leave {
			m.mu.Lock()
			m.state.Remote = f.Kind == Enter
			m.mu.Unlock()
		}
	}
}
