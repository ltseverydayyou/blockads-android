package blockadswin

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestClientExecutableAndWebBypass(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:8755")
	if err != nil {
		t.Skip("proxy port in use:", err)
	}
	defer listener.Close()
	client, err := net.Dial("tcp4", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if got := clientExecutable(conn.RemoteAddr().String()); !strings.EqualFold(got, path) {
		t.Fatalf("process attribution = %q, want %q", got, path)
	}
	m := &Manager{appRules: []AppRule{{Path: path, BypassWeb: true}}}
	if !m.BypassWebFiltering(conn.RemoteAddr().String()) {
		t.Fatal("selected executable did not bypass web filtering")
	}
	m.appRules[0].BypassWeb = false
	if m.BypassWebFiltering(conn.RemoteAddr().String()) {
		t.Fatal("disabled bypass remained active")
	}
}

func TestFirewallProbeChild(t *testing.T) {
	addr := os.Getenv("BLOCKADS_PROBE_ADDR")
	if addr == "" {
		return
	}
	conn, err := net.DialTimeout("tcp", addr, 4*time.Second)
	if conn != nil {
		_ = conn.Close()
	}
	wanted := os.Getenv("BLOCKADS_PROBE_ALLOW") == "1"
	if (err == nil) != wanted {
		t.Fatalf("outbound connection allowed=%v, want %v, err=%v", err == nil, wanted, err)
	}
}

func TestWindowsFirewallEnforcement(t *testing.T) {
	if os.Getenv("BLOCKADS_WINDOWS_INTEGRATION") != "1" {
		t.Skip("set BLOCKADS_WINDOWS_INTEGRATION=1 for the reversible Windows firewall test")
	}
	if !isAdmin() {
		t.Fatal("administrator privileges required")
	}
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{dataDir: t.TempDir()}
	probe := func(allow bool) error {
		cmd := exec.Command(path, "-test.run=^TestFirewallProbeChild$", "-test.timeout=15s")
		flag := "0"
		if allow {
			flag = "1"
		}
		cmd.Env = append(os.Environ(), "BLOCKADS_PROBE_ADDR=1.1.1.1:443", "BLOCKADS_PROBE_ALLOW="+flag)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Log(string(out))
		}
		return err
	}
	if err := probe(true); err != nil {
		t.Fatal("baseline outbound probe failed:", err)
	}
	rule, err := appRule(path, true, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := m.syncFirewall(nil, false); err != nil {
			t.Error("firewall cleanup:", err)
		}
	}()
	if err = m.syncFirewall([]AppRule{rule}, true); err != nil {
		t.Fatal(err)
	}
	if err = probe(false); err != nil {
		t.Fatal("Windows firewall did not block the selected executable:", err)
	}
	if err = m.syncFirewall(nil, false); err != nil {
		t.Fatal(err)
	}
	if err = probe(true); err != nil {
		t.Fatal("connectivity did not recover after rule removal:", err)
	}
}

func TestAppRulePersistence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Example.exe")
	if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := appRule(path, false, true)
	if err != nil {
		t.Fatal(err)
	}
	b, err := appRule(strings.ToUpper(path), true, false)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != b.ID {
		t.Fatal("path casing created duplicate application rules")
	}
	if _, err := appRule(filepath.Join(dir, "BlockAdsCore.exe"), true, false); err == nil {
		t.Fatal("self-block rule accepted")
	}
}
