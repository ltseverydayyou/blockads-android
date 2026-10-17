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
	Owner  int         `json:"owner"`
	Config proxyConfig `json:"config"`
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

func (m *Manager) applySystemProxy() error {
	old, err := readSystemProxy()
	if err != nil {
		return err
	}
	path := filepath.Join(m.dataDir, "proxy_backup.json")
	if _, err = os.Stat(path); os.IsNotExist(err) {
		if err = writeJSON(path, proxyBackup{Owner: os.Getpid(), Config: old}); err != nil {
			return err
		}
	} else if err != nil {
		return err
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
		_ = writeSystemProxy(old)
		_ = os.Remove(path)
	}
	return err
}

func (m *Manager) restoreSystemProxy() error {
	path := filepath.Join(m.dataDir, "proxy_backup.json")
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var saved proxyBackup
	if err = json.Unmarshal(b, &saved); err != nil {
		return err
	}
	current, err := readSystemProxy()
	if err != nil {
		return err
	}
	if current.Server == webProxyAddr && current.Flags&2 != 0 {
		if err = writeSystemProxy(saved.Config); err != nil {
			return err
		}
	}
	return os.Remove(path)
}
