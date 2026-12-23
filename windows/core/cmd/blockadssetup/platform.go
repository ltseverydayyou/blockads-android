//go:build windows

package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unsafe"
)

const upgradeCode = "{6F7DEF8B-74D4-3B6D-A98A-187A0B911C40}"

var msi = windows.NewLazySystemDLL("msi.dll")
var enumRelated = msi.NewProc("MsiEnumRelatedProductsW")
var productInfo = msi.NewProc("MsiGetProductInfoW")
var messageBox = windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW")

type product struct{ version, dir, code string }

func wide(s string) *uint16 { return windows.StringToUTF16Ptr(s) }
func property(code *uint16, name string) (string, error) {
	out := make([]uint16, 32768)
	n := uint32(len(out))
	r, _, _ := productInfo.Call(uintptr(unsafe.Pointer(code)), uintptr(unsafe.Pointer(wide(name))), uintptr(unsafe.Pointer(&out[0])), uintptr(unsafe.Pointer(&n)))
	if r != 0 {
		return "", fmt.Errorf("Windows Installer property %s: %d", name, r)
	}
	return windows.UTF16ToString(out), nil
}
func installed() ([]product, error) {
	var products []product
	for i := uintptr(0); ; i++ {
		var code [39]uint16
		r, _, _ := enumRelated.Call(uintptr(unsafe.Pointer(wide(upgradeCode))), 0, i, uintptr(unsafe.Pointer(&code[0])))
		if r == 259 {
			return products, nil
		}
		if r != 0 {
			return nil, fmt.Errorf("Windows Installer product discovery: %d", r)
		}
		v, e := property(&code[0], "VersionString")
		if e != nil {
			return nil, e
		}
		d, e := property(&code[0], "InstallLocation")
		if e != nil {
			return nil, e
		}
		products = append(products, product{version: v, dir: d, code: windows.UTF16ToString(code[:])})
	}
}
func dialog(message string, flags uintptr) uintptr {
	ret, _, _ := messageBox.Call(0, uintptr(unsafe.Pointer(wide(message))), uintptr(unsafe.Pointer(wide("BlockAds Setup"))), flags|0x10000)
	return ret
}
func runningApps() (desktop, core bool, err error) {
	h, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false, false, err
	}
	defer windows.CloseHandle(h)
	var p windows.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	err = windows.Process32First(h, &p)
	for err == nil {
		switch strings.ToLower(windows.UTF16ToString(p.ExeFile[:])) {
		case "blockads.exe":
			desktop = true
		case "blockadscore.exe":
			core = true
		}
		err = windows.Process32Next(h, &p)
	}
	if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		err = nil
	}
	return
}

// Request graceful shutdown via the same loopback IPC the app uses; never kill.
func desktopExit(data string) bool {
	b, e := os.ReadFile(filepath.Join(data, "desktop.endpoint"))
	if e != nil || len(b) > 1024 {
		return false
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 2 {
		return false
	}
	p, e := strconv.Atoi(strings.TrimSpace(lines[0]))
	if e != nil || p < 1 || p > 65535 {
		return false
	}
	secret := strings.TrimSpace(lines[1])
	if len(secret) != 36 {
		return false
	}
	c, e := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", p), time.Second)
	if e != nil {
		return false
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(time.Second))
	var buf bytes.Buffer
	for _, s := range []string{secret, "--exit"} {
		_ = binary.Write(&buf, binary.BigEndian, uint16(len(s)))
		buf.WriteString(s)
	}
	_, e = c.Write(buf.Bytes())
	return e == nil
}

type shutdownRefusal struct{ status int }

func (e shutdownRefusal) Error() string {
	return fmt.Sprintf("BlockAds could not finish network cleanup (HTTP %d). Setup did not replace any files. Exit BlockAds safely and retry.", e.status)
}
func coreExit(data string) error {
	token, e := os.ReadFile(filepath.Join(data, "api.token"))
	if e != nil || len(token) > 1024 || len(strings.TrimSpace(string(token))) == 0 {
		return fmt.Errorf("Cannot authenticate to the running BlockAds core.")
	}
	req, _ := http.NewRequest("POST", "http://127.0.0.1:8754/shutdown", nil)
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	// New cores respond only after releasing Windows DNS/proxy interception.
	// Older cores respond early; closeApps still waits for the actual process.
	client := &http.Client{Timeout: 100 * time.Second, Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, e := client.Do(req)
	if e != nil {
		return e
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return shutdownRefusal{response.StatusCode}
	}
	return nil
}
func closeApps(data string) error {
	deadline := time.Now().Add(150 * time.Second)
	requestedDesktopExit := false
	requestedCoreExit := false
	for {
		d, c, e := runningApps()
		if e != nil {
			return e
		}
		if !d && !c {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("BlockAds is still running. Exit it from the notification area and retry. No files have been replaced.")
		}
		if d {
			if !requestedDesktopExit {
				requestedDesktopExit = desktopExit(data)
			}
			if !c {
				dismissExitedJvmDialog()
			}
		} else if c && !requestedCoreExit {
			requestedCoreExit = true
			if e := coreExit(data); e != nil {
				var refused shutdownRefusal
				if errors.As(e, &refused) {
					return e
				}
				// A scheduled recovery process uses the same executable name but
				// has no command listener. Give it time to finish, never kill it.
				requestedCoreExit = false
			}
		}
		time.Sleep(time.Second)
	}
}
func reparse(path string) (bool, error) {
	p, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return false, e
	}
	a, e := windows.GetFileAttributes(p)
	return a&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0, e
}

// Older jpackage launchers can display "Failed to launch JVM" after the
// desktop has actually exited and released the core. Close only that exact
// dialog belonging to BlockAds, never terminate a running process.
func dismissExitedJvmDialog() {
	user := windows.NewLazySystemDLL("user32.dll")
	enum := user.NewProc("EnumWindows")
	getText := user.NewProc("GetWindowTextW")
	getClass := user.NewProc("GetClassNameW")
	getPID := user.NewProc("GetWindowThreadProcessId")
	findChild := user.NewProc("FindWindowExW")
	post := user.NewProc("PostMessageW")
	textOf := func(hwnd uintptr, proc *windows.LazyProc) string {
		buf := make([]uint16, 256)
		proc.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		return windows.UTF16ToString(buf)
	}
	cb := windows.NewCallback(func(hwnd, lparam uintptr) uintptr {
		if textOf(hwnd, getClass) != "#32770" || !strings.EqualFold(textOf(hwnd, getText), "BlockAds.exe") {
			return 1
		}
		var pid uint32
		getPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		h, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
		if e != nil {
			return 1
		}
		defer windows.CloseHandle(h)
		buf := make([]uint16, 32768)
		n := uint32(len(buf))
		if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil || !strings.EqualFold(filepath.Base(windows.UTF16ToString(buf[:n])), "BlockAds.exe") {
			return 1
		}
		find, _, _ := findChild.Call(hwnd, 0, uintptr(unsafe.Pointer(wide("Static"))), uintptr(unsafe.Pointer(wide("Failed to launch JVM"))))
		if find != 0 {
			button, _, _ := findChild.Call(hwnd, 0, uintptr(unsafe.Pointer(wide("Button"))), uintptr(unsafe.Pointer(wide("OK"))))
			if button != 0 {
				post.Call(button, 0x00F5, 0, 0)
			} else {
				post.Call(hwnd, 0x0010, 0, 0)
			}
		}
		return 1
	})
	enum.Call(cb, 0)
}
