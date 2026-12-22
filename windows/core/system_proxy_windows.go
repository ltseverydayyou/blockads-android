package blockadswin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

const webProxyAddr = "127.0.0.1:8755"

type proxyConfig struct {
	Flags    uint32 `json:"flags"`
	Server   string `json:"server"`
	Override string `json:"override"`
	PAC      string `json:"pac"`
}

type proxyBackup struct {
	Owner      int         `json:"owner"`
	OwnerStart uint64      `json:"ownerStart,omitempty"`
	Config     proxyConfig `json:"config"`
}

type internetOption struct {
	Kind  uint32
	Value uint64
}
type internetOptionList struct {
	Size       uint32
	Connection *uint16
	Count      uint32
	Error      uint32
	Options    *internetOption
}

var wininetDLL = windows.NewLazySystemDLL("wininet.dll")
var setInternetOption = wininetDLL.NewProc("InternetSetOptionW")
var queryInternetOption = wininetDLL.NewProc("InternetQueryOptionW")
var globalFree = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalFree")

func readSystemProxy() (proxyConfig, error) {
	opts := []internetOption{{Kind: 1}, {Kind: 2}, {Kind: 3}, {Kind: 4}}
	list := internetOptionList{Count: 4, Options: &opts[0]}
	list.Size = uint32(unsafe.Sizeof(list))
	size := list.Size
	r, _, err := queryInternetOption.Call(0, 75, uintptr(unsafe.Pointer(&list)), uintptr(unsafe.Pointer(&size)))
	if r == 0 {
		return proxyConfig{}, fmt.Errorf("read Windows proxy: %w", err)
	}
	texts := make([]string, 3)
	for i := 1; i < len(opts); i++ {
		if opts[i].Value != 0 {
			ptr := *(**uint16)(unsafe.Pointer(&opts[i].Value))
			texts[i-1] = windows.UTF16PtrToString(ptr)
			_, _, _ = globalFree.Call(uintptr(unsafe.Pointer(ptr)))
		}
	}
	return proxyConfig{uint32(opts[0].Value), texts[0], texts[1], texts[2]}, nil
}

func writeSystemProxy(config proxyConfig) error {
	texts := make([][]uint16, 3)
	for i, s := range []string{config.Server, config.Override, config.PAC} {
		v, err := windows.UTF16FromString(s)
		if err != nil {
			return err
		}
		texts[i] = v
	}
	opts := []internetOption{{Kind: 1, Value: uint64(config.Flags)}, {Kind: 2, Value: uint64(uintptr(unsafe.Pointer(&texts[0][0])))}, {Kind: 3, Value: uint64(uintptr(unsafe.Pointer(&texts[1][0])))}, {Kind: 4, Value: uint64(uintptr(unsafe.Pointer(&texts[2][0])))}}
	list := internetOptionList{Count: 4, Options: &opts[0]}
	list.Size = uint32(unsafe.Sizeof(list))
	r, _, err := setInternetOption.Call(0, 75, uintptr(unsafe.Pointer(&list)), uintptr(list.Size))
	runtime.KeepAlive(texts)
	if r == 0 {
		return fmt.Errorf("set Windows proxy: %w", err)
	}
	_, _, _ = setInternetOption.Call(0, 39, 0, 0)
	_, _, _ = setInternetOption.Call(0, 37, 0, 0)
	return nil
}

// A logon recovery task and the elevated core may start concurrently.
// Serializing proxy state changes prevents restoring or deleting a new backup.
func (m *Manager) withProxyLock(fn func() error) error {
	f, err := os.OpenFile(filepath.Join(m.dataDir, "proxy_recovery.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	var ov windows.Overlapped
	h := windows.Handle(f.Fd())
	if err = windows.LockFileEx(h, windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, &ov); err != nil {
		return err
	}
	defer windows.UnlockFileEx(h, 0, 1, 0, &ov)
	return fn()
}

func (m *Manager) readProxyBackup() (proxyBackup, error) {
	var saved proxyBackup
	b, err := os.ReadFile(filepath.Join(m.dataDir, "proxy_backup.json"))
	if err != nil {
		return saved, err
	}
	err = json.Unmarshal(b, &saved)
	return saved, err
}

func (m *Manager) writeProxyBackup(saved proxyBackup) error {
	// Flush the backup before installing persistent WinINET settings. If power
	// is cut immediately afterwards the original configuration is still recoverable.
	path := filepath.Join(m.dataDir, "proxy_backup.json")
	temp := path + ".tmp"
	b, err := json.Marshal(saved)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(temp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		_ = os.Remove(temp)
		return err
	}
	from, err := windows.UTF16PtrFromString(temp)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}

func (m *Manager) applySystemProxy() error {
	return m.withProxyLock(func() error {
		owner, err := currentRecoveryOwner()
		if err != nil {
			return err
		}
		path := filepath.Join(m.dataDir, "proxy_backup.json")
		saved, err := m.readProxyBackup()
		if err == nil && !sameRecoveryOwner(owner, recoveryOwner{saved.Owner, saved.OwnerStart}) {
			if (recoveryOwner{saved.Owner, saved.OwnerStart}).alive() {
				return fmt.Errorf("another BlockAds core owns the system proxy")
			}
			if err = m.restoreSystemProxyLocked(); err != nil {
				return err
			}
			err = os.ErrNotExist
		}
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		old, readErr := readSystemProxy()
		if readErr != nil {
			return readErr
		}
		created := os.IsNotExist(err)
		if created {
			if err = m.writeProxyBackup(proxyBackup{Owner: owner.PID, OwnerStart: owner.Start, Config: old}); err != nil {
				return err
			}
		}
		err = writeSystemProxy(proxyConfig{Flags: 3, Server: webProxyAddr, Override: "<local>;localhost;127.*;[::1]"})
		if err == nil {
			var got proxyConfig
			got, err = readSystemProxy()
			if err == nil && (got.Server != webProxyAddr || got.Flags&2 == 0) {
				err = fmt.Errorf("Windows proxy policy prevented activation")
			}
		}
		if err != nil {
			// Keep the durable backup if rollback fails; the startup task can retry.
			if rollback := writeSystemProxy(old); rollback == nil && created {
				if got, readErr := readSystemProxy(); readErr == nil && got == old {
					_ = os.Remove(path)
				}
			}
		}
		return err
	})
}

func (m *Manager) restoreSystemProxy() error {
	return m.withProxyLock(m.restoreSystemProxyLocked)
}

func (m *Manager) restoreSystemProxyLocked() error {
	return m.restoreProxyWith(readSystemProxy, writeSystemProxy)
}

func (m *Manager) restoreProxyWith(read func() (proxyConfig, error), write func(proxyConfig) error) error {
	path := filepath.Join(m.dataDir, "proxy_backup.json")
	saved, err := m.readProxyBackup()
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	current, err := read()
	if err != nil {
		return err
	}
	if current.Server == webProxyAddr && current.Flags&2 != 0 {
		original := saved.Config
		// An older interrupted release may have captured its own dead proxy.
		// Do not restore that dead endpoint; preserve PAC/autodetection flags.
		if original.Server == webProxyAddr && original.Flags&2 != 0 {
			original.Flags = (original.Flags &^ 2) | 1
			original.Server = ""
		}
		if err = write(original); err != nil {
			return err
		}
		got, err := read()
		if err != nil {
			return err
		}
		if got != original {
			return fmt.Errorf("Windows proxy restore did not match saved settings; backup retained")
		}
	}
	return os.Remove(path)
}
