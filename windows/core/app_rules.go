package blockadswin

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type AppRule struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Blocked   bool   `json:"blocked"`
	BypassWeb bool   `json:"bypassWeb"`
}

func appRule(path string, blocked, bypass bool) (AppRule, error) {
	path = strings.TrimSpace(path)
	if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Ext(path), ".exe") {
		return AppRule{}, errors.New("select an absolute .exe path")
	}
	path = filepath.Clean(path)
	if strings.EqualFold(filepath.Base(path), "BlockAdsCore.exe") || strings.EqualFold(filepath.Base(path), "BlockAds.exe") {
		return AppRule{}, errors.New("BlockAds cannot block its own connection")
	}
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return AppRule{}, errors.New("executable does not exist")
	}
	sum := sha256.Sum256([]byte(strings.ToLower(path)))
	return AppRule{ID: hex.EncodeToString(sum[:12]), Name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), Path: path, Blocked: blocked, BypassWeb: bypass}, nil
}

func (m *Manager) AppRules() []AppRule {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]AppRule{}, m.appRules...)
}

func (m *Manager) SetAppRule(path string, blocked, bypass bool) error {
	rule, err := appRule(path, blocked, bypass)
	if err != nil {
		return err
	}
	m.lifecycleMu.Lock()
	defer m.lifecycleMu.Unlock()
	m.mu.RLock()
	rules := append([]AppRule{}, m.appRules...)
	active := m.running && m.settings.FirewallEnabled
	m.mu.RUnlock()
	found := false
	for i := range rules {
		if rules[i].ID == rule.ID {
			rules[i] = rule
			found = true
			break
		}
	}
	if !found {
		rules = append(rules, rule)
	}
	if err = m.syncFirewall(rules, active); err != nil {
		return err
	}
	if err = writeStateJSON(filepath.Join(m.dataDir, "app_rules.json"), rules); err != nil {
		_ = m.syncFirewall(m.AppRules(), active)
		return err
	}
	m.mu.Lock()
	m.appRules = rules
	m.mu.Unlock()
	return nil
}

func (m *Manager) DeleteAppRule(id string) error {
	m.lifecycleMu.Lock()
	defer m.lifecycleMu.Unlock()
	rules := m.AppRules()
	next := make([]AppRule, 0, len(rules))
	found := false
	for _, rule := range rules {
		if rule.ID == id {
			found = true
		} else {
			next = append(next, rule)
		}
	}
	if !found {
		return errors.New("app rule not found")
	}
	m.mu.RLock()
	active := m.running && m.settings.FirewallEnabled
	m.mu.RUnlock()
	if err := m.syncFirewall(next, active); err != nil {
		return err
	}
	if err := writeStateJSON(filepath.Join(m.dataDir, "app_rules.json"), next); err != nil {
		_ = m.syncFirewall(rules, active)
		return err
	}
	m.mu.Lock()
	m.appRules = next
	m.mu.Unlock()
	return nil
}

func (m *Manager) BypassWebFiltering(client string) bool {
	rules := m.AppRules()
	hasBypass := false
	for _, rule := range rules {
		if rule.BypassWeb {
			hasBypass = true
			break
		}
	}
	if !hasBypass {
		return false
	}
	path := clientExecutable(client)
	if path == "" {
		return false
	}
	for _, rule := range rules {
		if rule.BypassWeb && strings.EqualFold(rule.Path, path) {
			return true
		}
	}
	return false
}
