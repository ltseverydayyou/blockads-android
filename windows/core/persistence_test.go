package blockadswin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestLocalStateRecoveryDoesNotPartiallyMutate(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	first := defaultSettings()
	first.AccentColor = "purple"
	first.DNSProviderID = "custom"
	second := first
	second.AccentColor = "blue"
	if err := writeStateJSON(p, first); err != nil {
		t.Fatal(err)
	}
	if err := writeStateJSON(p, second); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"accentColor":"oops","autoReconnect":"bad"}`), 0600); err != nil {
		t.Fatal(err)
	}
	got := defaultSettings()
	(&Manager{}).loadJSON(p, &got)
	if got.AccentColor != "purple" || got.DNSProviderID != "custom" || !got.AutoReconnect {
		t.Fatalf("bad recovery: %+v", got)
	}
	raw, err := os.ReadFile(p)
	if err != nil || !json.Valid(raw) {
		t.Fatal("state was not restored", err)
	}
}
func TestMalformedStateNoBackupPreservesDefaults(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(p, []byte(`{"accentColor":"oops","autoReconnect":"bad"}`), 0600); err != nil {
		t.Fatal(err)
	}
	got := defaultSettings()
	(&Manager{}).loadJSON(p, &got)
	if got.AccentColor != "green" || !got.AutoReconnect {
		t.Fatal("partial mutation", got)
	}
}
func TestAtomicStateWritesAndNoLogRecovery(t *testing.T) {
	p := filepath.Join(t.TempDir(), "dns_logs.json")
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := writeJSON(p, []int{i}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	raw, err := os.ReadFile(p)
	if err != nil || !json.Valid(raw) {
		t.Fatal("corrupt state", err)
	}
	if _, err = os.Stat(p + ".last-good"); !os.IsNotExist(err) {
		t.Fatal("query history must not be backed up")
	}
}
