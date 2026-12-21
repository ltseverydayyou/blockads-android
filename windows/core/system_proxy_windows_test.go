package blockadswin

import (
	"os"
	"reflect"
	"testing"
)

func TestSystemProxyActivationAndRecovery(t *testing.T) {
	if os.Getenv("BLOCKADS_WINDOWS_INTEGRATION") != "1" {
		t.Skip("set BLOCKADS_WINDOWS_INTEGRATION=1 for the reversible system proxy test")
	}
	before, err := readSystemProxy()
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{dataDir: t.TempDir()}
	defer func() {
		if err := writeSystemProxy(before); err != nil {
			t.Error(err)
		}
	}()
	if err = m.applySystemProxy(); err != nil {
		t.Fatal(err)
	}
	active, err := readSystemProxy()
	if err != nil {
		t.Fatal(err)
	}
	if active.Server != webProxyAddr || active.Flags&2 == 0 {
		t.Fatalf("proxy inactive: %+v", active)
	}
	if err = m.restoreSystemProxy(); err != nil {
		t.Fatal(err)
	}
	after, err := readSystemProxy()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("proxy settings not restored: before=%+v after=%+v", before, after)
	}
}
