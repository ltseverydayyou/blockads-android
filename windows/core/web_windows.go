package blockadswin

import (
	"crypto/sha1"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tunnel "github.com/nqmgaming/blockads-tunnel"
)

type CertificateInfo struct {
	Trusted    bool   `json:"trusted"`
	Thumbprint string `json:"thumbprint"`
	Path       string `json:"path"`
}

func (m *Manager) certificateInfo(create bool) (CertificateInfo, error) {
	dir := filepath.Join(m.dataDir, "web_ca")
	path := filepath.Join(dir, "ca.crt")
	if create {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return CertificateInfo{}, err
		}
		if _, err := tunnel.NewCertManager(dir); err != nil {
			return CertificateInfo{}, err
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return CertificateInfo{}, err
	}
	block, _ := pem.Decode(b)
	if block == nil {
		return CertificateInfo{}, errors.New("invalid local certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return CertificateInfo{}, err
	}
	sum := sha1.Sum(cert.Raw)
	_, trustErr := cert.Verify(x509.VerifyOptions{KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}})
	return CertificateInfo{Trusted: trustErr == nil, Thumbprint: strings.ToUpper(hex.EncodeToString(sum[:])), Path: path}, nil
}

func (m *Manager) Certificate() (CertificateInfo, error) {
	m.lifecycleMu.Lock()
	defer m.lifecycleMu.Unlock()
	return m.certificateInfo(true)
}

func (m *Manager) TrustCertificate(trust bool) (CertificateInfo, error) {
	m.lifecycleMu.Lock()
	defer m.lifecycleMu.Unlock()
	m.mu.RLock()
	active := m.running && m.settings.HTTPSFilteringEnabled
	m.mu.RUnlock()
	if !trust && active {
		return CertificateInfo{}, errors.New("pause protection before removing the HTTPS certificate")
	}
	info, err := m.certificateInfo(true)
	if err != nil {
		return info, err
	}
	args := []string{"-user", "-addstore", "Root", info.Path}
	if !trust {
		args = []string{"-user", "-delstore", "Root", info.Thumbprint}
	}
	if out, err := hiddenCommand("certutil.exe", args...).CombinedOutput(); err != nil {
		return info, fmt.Errorf("certificate update: %w: %s", err, strings.TrimSpace(string(out)))
	}
	info, err = m.certificateInfo(false)
	if err == nil && info.Trusted != trust {
		return info, errors.New("Windows certificate trust did not change")
	}
	return info, err
}

func (m *Manager) startWebProxy(e *tunnel.Engine, system bool, s Settings) error {
	if !s.WebFilteringEnabled {
		return nil
	}
	if s.HTTPSFilteringEnabled {
		info, err := m.certificateInfo(false)
		if err != nil || !info.Trusted {
			return errors.New("install the local HTTPS certificate before enabling HTTPS filtering")
		}
	}
	proxy, err := e.NewWebProxy(s.HTTPSFilteringEnabled, m)
	if err != nil {
		return err
	}
	port := 8755
	if !system && m.webProxyPort > 0 {
		port = m.webProxyPort
	}
	if err = proxy.Start(port); err != nil {
		return fmt.Errorf("start web proxy: %w", err)
	}
	// Keep the listener reachable until the caller has verified rollback
	// if proxy activation fails after changing persistent configuration.
	m.mu.Lock()
	m.webProxy = proxy
	m.mu.Unlock()
	if system {
		if err = m.applySystemProxy(); err != nil {
			return err
		}
	}
	return nil
}
