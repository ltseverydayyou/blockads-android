package blockadswin

import (
	"encoding/json"
	"errors"
	"fmt"
	tunnel "github.com/nqmgaming/blockads-tunnel"
	"strings"
)

func (m *Manager) start(useSystemDNS bool) (startErr error) {
	m.lifecycleMu.Lock()
	defer m.lifecycleMu.Unlock()
	defer func() {
		m.mu.Lock()
		if startErr != nil {
			m.startError = startErr.Error()
		} else {
			m.startError = ""
		}
		m.mu.Unlock()
	}()
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return nil
	}
	m.mu.Unlock()
	if useSystemDNS {
		// Register fail-open recovery before changing any persistent Windows settings.
		if err := ensureRecoveryTasks(); err != nil {
			return err
		}
		if err := recoverStaleMachineState(); err != nil {
			return err
		}
		if err := m.restoreDNS(); err != nil {
			return fmt.Errorf("restore previous DNS settings: %w", err)
		}
	}
	m.mu.Lock()
	e := tunnel.NewEngine()
	m.healthQueries.Store(0)
	m.engine = e
	m.mu.Unlock()
	if err := m.configureEngine(e); err != nil {
		e.Stop()
		m.mu.Lock()
		m.engine = nil
		m.mu.Unlock()
		return err
	}
	if _, err := m.loadEnabledFilters(false); err != nil {
		e.Stop()
		m.mu.Lock()
		m.engine = nil
		m.mu.Unlock()
		return err
	}
	var cleanup func() error
	if useSystemDNS {
		var err error
		cleanup, err = startWindowsFullTunnel(e)
		if err != nil {
			e.Stop()
			m.mu.Lock()
			m.engine = nil
			m.mu.Unlock()
			return err
		}
	} else {
		m.mu.RLock()
		port := m.settings.ListenPort
		m.mu.RUnlock()
		if err := e.StartStandalone(port); err != nil {
			m.mu.Lock()
			m.engine = nil
			m.mu.Unlock()
			return err
		}
	}
	port := 53
	if !useSystemDNS {
		port = m.settings.ListenPort
	}
	if err := verifyDNS(port); err != nil {
		if cleanup != nil {
			_ = cleanup()
		}
		e.Stop()
		m.mu.Lock()
		m.engine = nil
		m.mu.Unlock()
		return err
	}
	m.mu.RLock()
	s := m.settings
	m.mu.RUnlock()
	if err := m.startWebProxy(e, useSystemDNS, s); err != nil {
		if cleanup != nil {
			_ = cleanup()
		}
		e.Stop()
		m.mu.Lock()
		m.engine = nil
		m.mu.Unlock()
		return err
	}
	if useSystemDNS {
		if err := m.syncFirewall(m.AppRules(), s.FirewallEnabled); err != nil {
			_ = m.restoreSystemProxy()
			m.mu.Lock()
			proxy := m.webProxy
			m.webProxy = nil
			m.engine = nil
			m.mu.Unlock()
			if proxy != nil {
				proxy.Stop()
			}
			if cleanup != nil {
				_ = cleanup()
			}
			e.Stop()
			return err
		}
	}
	m.mu.Lock()
	m.systemMode = useSystemDNS
	m.systemTunnelCleanup = cleanup
	m.running = true
	m.settings.ProtectionEnabled = true
	m.pausedTrusted = false
	m.mu.Unlock()
	_ = m.saveSettings()
	return nil
}

func (m *Manager) stop(restore bool) error {
	return m.stopInternal(restore, true)
}

func (m *Manager) shutdown(restore bool) error {
	return m.stopInternal(restore, false)
}

func (m *Manager) stopInternal(restore bool, disableProtection bool) error {
	m.lifecycleMu.Lock()
	defer m.lifecycleMu.Unlock()
	m.mu.RLock()
	e := m.engine
	proxy := m.webProxy
	system := m.systemMode
	cleanup := m.systemTunnelCleanup
	m.mu.RUnlock()
	// Restore interception settings BEFORE closing their local listeners.
	// If Windows rejects cleanup, keep the listeners alive so a normal Stop
	// request doesn't cause the very outage it is meant to prevent.
	var err error
	if cleanup != nil {
		err = errors.Join(err, cleanup())
	}
	if system {
		err = errors.Join(err, m.restoreSystemProxy(), m.syncFirewall(nil, false))
	}
	if restore {
		err = errors.Join(err, m.restoreDNS())
	}
	if err != nil {
		return fmt.Errorf("network cleanup incomplete; listeners kept running: %w", err)
	}
	m.mu.Lock()
	m.webProxy = nil
	m.systemMode = false
	m.systemTunnelCleanup = nil
	m.engine = nil
	m.running = false
	if disableProtection {
		m.settings.ProtectionEnabled = false
	}
	m.mu.Unlock()
	if proxy != nil {
		proxy.Stop()
	}
	if e != nil {
		e.Stop()
	}
	_ = m.saveSettings()
	return nil
}

func (m *Manager) applySettings(s Settings) error {
	m.lifecycleMu.Lock()
	defer m.lifecycleMu.Unlock()
	m.mu.RLock()
	old := m.settings
	running := m.running
	system := m.systemMode
	m.mu.RUnlock()
	if s.HTTPSFilteringEnabled && !s.WebFilteringEnabled {
		return fmt.Errorf("enable web filtering before HTTPS filtering")
	}
	if running && (old.WebFilteringEnabled != s.WebFilteringEnabled || old.HTTPSFilteringEnabled != s.HTTPSFilteringEnabled) {
		return fmt.Errorf("pause protection before changing web filtering mode")
	}
	if s.HTTPSFilteringEnabled {
		info, err := m.certificateInfo(false)
		if err != nil || !info.Trusted {
			return fmt.Errorf("install the local HTTPS certificate first")
		}
	}
	s.RoutingMode = "direct"
	s.FilterHTTP3 = false
	s.CrashReportingEnabled = false
	s.DailySummaryEnabled = false
	s.MilestoneNotificationsEnabled = false
	if running && system && old.FirewallEnabled != s.FirewallEnabled {
		if err := m.syncFirewall(m.AppRules(), s.FirewallEnabled); err != nil {
			return err
		}
	}
	if s.NetworkSwitchDelaySec <= 0 {
		s.NetworkSwitchDelaySec = 30
	}
	if s.ListenPort <= 0 {
		s.ListenPort = 53
	}
	if strings.EqualFold(s.DNSProviderID, "system") {
		s.UpstreamDNS = ""
		s.FallbackDNS = ""
		s.DoHURL = ""
	}

	m.mu.RLock()
	e := m.engine
	m.mu.RUnlock()
	if e != nil {
		if err := m.configureEngineWithSettings(e, s); err != nil {
			return err
		}
	}

	m.mu.Lock()
	m.settings = s
	m.mu.Unlock()
	if err := m.saveSettings(); err != nil {
		return err
	}
	if e != nil {
		_, _ = m.loadEnabledFilters(false)
	}
	m.startAutoUpdater()
	return nil
}

func (m *Manager) stats() Stats {
	m.mu.RLock()
	e := m.engine
	m.mu.RUnlock()
	if e == nil {
		return Stats{}
	}
	var s Stats
	_ = json.Unmarshal([]byte(e.GetStats()), &s)
	health := m.healthQueries.Load()
	s.TotalQueries = max(0, s.TotalQueries-health)
	s.BlockedQueries = max(0, s.BlockedQueries-health)
	return s
}

func (m *Manager) debugSummary() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return fmt.Sprintf("running=%v filters=%d rules=%d logs=%d", m.running, len(m.filters), len(m.rules), len(m.logs))
}
