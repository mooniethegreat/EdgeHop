package link

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

type preferences struct {
	Address, Pin   string
	Paused, Duplex bool
}

func save(path string, b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".edgehop-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
func (p preferences) store(dir string) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return save(filepath.Join(dir, "settings.json"), b)
}
func load(dir string) (preferences, tls.Certificate, error) {
	var p preferences
	var cert tls.Certificate
	if err := os.MkdirAll(dir, 0700); err != nil {
		return p, cert, err
	}
	b, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err == nil {
		if err = json.Unmarshal(b, &p); err != nil {
			return p, cert, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return p, cert, err
	}
	keyPath := filepath.Join(dir, "identity.der")
	raw, err := os.ReadFile(keyPath)
	var key *ecdsa.PrivateKey
	if errors.Is(err, os.ErrNotExist) {
		key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return p, cert, err
		}
		raw, err = x509.MarshalECPrivateKey(key)
		if err != nil {
			return p, cert, err
		}
		if err = save(keyPath, raw); err != nil {
			return p, cert, err
		}
	} else if err != nil {
		return p, cert, err
	} else if key, err = x509.ParseECPrivateKey(raw); err != nil {
		return p, cert, err
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "EdgeHop"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(1, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return p, cert, err
	}
	return p, tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}
func peerPin(cs tls.ConnectionState) string {
	hash := sha256.Sum256(cs.PeerCertificates[0].RawSubjectPublicKeyInfo)
	return hex.EncodeToString(hash[:])
}

func secure(cert tls.Certificate, pin string, server bool) *tls.Config {
	// Private identities have no DNS name or public CA. Both endpoints require a
	// TLS proof of possession, then check the saved public key. On first use,
	// the UI must confirm the same channel-bound number on BOTH computers.
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert},
		SessionTicketsDisabled: true, InsecureSkipVerify: !server,
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) != 1 {
				return errIdentity
			}
			if pin != "" && !bytes.Equal([]byte(pin), []byte(peerPin(cs))) {
				return errIdentity
			}
			return nil
		}}
	if server {
		cfg.ClientAuth = tls.RequireAnyClientCert
	}
	return cfg
}
