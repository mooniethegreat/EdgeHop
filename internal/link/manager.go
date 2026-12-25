package link

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"path/filepath"
	"sync"
	"time"
)

const Port = "43186"

var (
	errPermission = errors.New("Allow Accessibility on the Mac")
	errIdentity   = errors.New("Device identity changed. Check both devices before forgetting a pair")
	errProtocol   = errors.New("Update both computers to EdgeHop 0.2.0")
	errStorage    = errors.New("Could not save pairing")
	errDenied     = errors.New("Pairing canceled")
)

type Request struct {
	Code, Peer string
	decision   chan bool
}

func (r *Request) Decide(ok bool) {
	select {
	case r.decision <- ok:
	default:
	}
}

type State struct {
	Address, Message string
	Paired, Paused   bool
	Mine, Theirs     bool
	Pending          *Request
	Live             *Session
}

type Manager struct {
	mu     sync.Mutex
	cfg    preferences
	state  State
	dir    string
	cert   tls.Certificate
	gen    uint64
	cancel context.CancelFunc
	wake   chan struct{}
}

func New(base string) (*Manager, error) {
	dir := filepath.Join(base, "EdgeHop")
	p, cert, err := load(dir)
	if err != nil {
		return nil, err
	}
	m := &Manager{dir: dir, cert: cert, cfg: p, wake: make(chan struct{}, 1)}
	m.refresh()
	return m, nil
}
func (m *Manager) refresh() {
	m.state = State{Address: m.cfg.Address, Paused: m.cfg.Paused, Paired: m.cfg.Pin != "", Message: "Open EdgeHop on both computers"}
	if m.cfg.Paused {
		m.state.Message = "Sharing paused"
	}
}
func (m *Manager) State() State { m.mu.Lock(); defer m.mu.Unlock(); return m.state }
func (m *Manager) change(edit func(*preferences)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.cfg
	edit(&p)
	if err := p.store(m.dir); err != nil {
		return err
	}
	m.cfg = p
	if m.cancel != nil {
		m.cancel()
	}
	m.gen++
	m.refresh()
	select {
	case m.wake <- struct{}{}:
	default:
	}
	return nil
}
func local(host string) bool {
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Is4() && (ip.IsPrivate() || ip.IsLinkLocalUnicast())
}
func (m *Manager) Connect(host string) error {
	if !local(host) {
		return errors.New("Enter the Mac’s private IPv4 address, for example 192.168.1.24.")
	}
	return m.change(func(p *preferences) { p.Address = host; p.Paused = false })
}
func (m *Manager) Forget() error { return m.change(func(p *preferences) { *p = preferences{} }) }
func (m *Manager) Pause(paused bool) error {
	return m.change(func(p *preferences) { p.Paused = paused })
}

// Endpoint identifies the TCP listener separately from who controls input.
type Endpoint struct {
	Receiver
	Mac bool
}

func (m *Manager) Run(parent context.Context, rx Endpoint) {
	for parent.Err() == nil {
		m.mu.Lock()
		ctx, cancel := context.WithCancel(parent)
		m.cancel = cancel
		p, gen := m.cfg, m.gen
		select {
		case <-m.wake:
		default:
		}
		m.mu.Unlock()
		idle := p.Paused || (!rx.Mac && p.Address == "")
		if !idle {
			err := m.attempt(ctx, rx, p, gen)
			// A rejected request stays closed until the user explicitly retries.
			if !rx.Mac && errors.Is(err, errDenied) {
				idle = true
			}
			m.mu.Lock()
			if gen == m.gen {
				m.state.Pending = nil
				m.state.Mine = false
				m.state.Theirs = false
				msg := "Mac unavailable. Retrying…"
				if rx.Mac {
					msg = "Listening for your PC"
				}
				switch {
				case errors.Is(err, errPermission), errors.Is(err, errProtocol), errors.Is(err, errIdentity), errors.Is(err, errStorage), errors.Is(err, errDenied):
					msg = err.Error()
				case errors.Is(err, errListen):
					msg = "Cannot listen on TCP " + Port
				}
				m.state.Message = msg
			}
			m.mu.Unlock()
		}
		cancel()
		var retry <-chan time.Time
		if !idle {
			delay := 1800 * time.Millisecond
			if rx.Mac {
				delay = 150 * time.Millisecond
			}
			retry = time.After(delay)
		}
		select {
		case <-parent.Done():
			return
		case <-m.wake:
		case <-retry:
		}
	}
}

var errListen = errors.New("unable to listen")

func (m *Manager) attempt(ctx context.Context, rx Endpoint, p preferences, gen uint64) error {
	var conn net.Conn
	var err error
	if !rx.Mac {
		dial := net.Dialer{Timeout: 3 * time.Second}
		conn, err = dial.DialContext(ctx, "tcp4", net.JoinHostPort(p.Address, Port))
	} else {
		listener, e := net.Listen("tcp4", ":"+Port)
		if e != nil {
			return errListen
		}
		stop := context.AfterFunc(ctx, func() { listener.Close() })
		conn, err = listener.Accept()
		stop()
		listener.Close()
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	host, _, _ := net.SplitHostPort(conn.RemoteAddr().String())
	if !local(host) {
		return errDenied
	}
	return m.handle(ctx, conn, rx, p, gen, host)
}

func (m *Manager) handle(ctx context.Context, raw net.Conn, rx Endpoint, p preferences, gen uint64, host string) error {
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	defer stop()
	config := secure(m.cert, p.Pin, rx.Mac)
	var c *tls.Conn
	if !rx.Mac {
		c = tls.Client(raw, config)
	} else {
		c = tls.Server(raw, config)
	}
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if err := c.HandshakeContext(ctx); err != nil {
		return err
	}
	cs := c.ConnectionState()
	var known int32
	if p.Pin != "" && p.Duplex {
		known = 1
	}
	if err := write(c, Frame{Kind: hello, A: known}); err != nil {
		return err
	}
	f, err := read(c)
	if err != nil {
		return err
	}
	if f.Kind != hello {
		return errProtocol
	}
	if known == 0 || f.A != 1 {
		material, err := cs.ExportKeyingMaterial("EXPORTER-EdgeHop-compare-v1", nil, 8)
		if err != nil {
			return err
		}
		n := binary.BigEndian.Uint64(material) % 1000000
		req := &Request{fmt.Sprintf("%03d %03d", n/1000, n%1000), host, make(chan bool, 1)}
		m.mu.Lock()
		if gen != m.gen {
			m.mu.Unlock()
			return context.Canceled
		}
		m.state.Mine = false
		m.state.Theirs = false
		m.state.Pending = req
		m.state.Message = "Check the number on both screens"
		m.mu.Unlock()
		c.SetDeadline(time.Now().Add(90 * time.Second))
		peer := make(chan bool, 1)
		go func() { ack, err := read(c); peer <- err == nil && ack.Kind == accepted }()
		approve := req.decision
		timer := time.NewTimer(90 * time.Second)
		defer timer.Stop()
		for peer != nil || approve != nil {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-timer.C:
				return errDenied
			case ok := <-peer:
				if !ok {
					return errDenied
				}
				peer = nil
				m.mu.Lock()
				if m.state.Pending == req {
					m.state.Theirs = true
				}
				m.mu.Unlock()
			case ok := <-approve:
				if !ok {
					return errDenied
				}
				if err := write(c, Frame{Kind: accepted}); err != nil {
					return err
				}
				approve = nil
				m.mu.Lock()
				if m.state.Pending == req {
					m.state.Message = "Waiting for the other computer"
					m.state.Mine = true
				}
				m.mu.Unlock()
			}
		}
		m.mu.Lock()
		if gen != m.gen {
			m.mu.Unlock()
			return context.Canceled
		}
		p.Pin = peerPin(cs)
		p.Duplex = true
		m.state.Pending = nil
		m.state.Mine = false
		m.state.Theirs = false
		err = p.store(m.dir)
		if err == nil {
			m.cfg = p
			m.state.Paired = true
		}
		m.mu.Unlock()
		if err != nil {
			return errStorage
		}
	}
	c.SetDeadline(time.Now().Add(4 * time.Second))
	return m.stream(c, rx.Receiver, gen)
}
