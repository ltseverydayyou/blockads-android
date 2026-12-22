//go:build windows

package main

import (
	"log"
	"runtime"
	"time"
	"unsafe"

	core "github.com/ltseverydayyou/blockads-windows-core"
	"golang.org/x/sys/windows"
)

type shutdownClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	SmallIcon                          uintptr
}
type shutdownMessage struct {
	Window         uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	X, Y           int32
	Private        uint32
}

// The core is a GUI-subsystem executable, so a console signal hook is not
// sufficient for shutdown/logoff. A hidden TOP-LEVEL window gets the OS
// session-ending broadcast. A message-only window would not.
func startShutdownListener(m *core.Manager) {
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		user := windows.NewLazySystemDLL("user32.dll")
		kernel := windows.NewLazySystemDLL("kernel32.dll")
		instance, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
		_, _, _ = kernel.NewProc("SetProcessShutdownParameters").Call(0x300, 0)
		def := user.NewProc("DefWindowProcW")
		proc := windows.NewCallback(func(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
			switch msg {
			case 0x0011: // WM_QUERYENDSESSION: do not veto or clean up a cancelled shutdown.
				return 1
			case 0x0016: // WM_ENDSESSION
				if wparam != 0 {
					done := make(chan struct{})
					go func() {
						defer close(done)
						if err := m.Shutdown(true); err != nil {
							log.Printf("shutdown recovery: %v", err)
						}
					}()
					// Give ordinary shutdown the first chance; the independently registered
					// boot/logon tasks recover from forced shutdown, crashes or power loss.
					select {
					case <-done:
					case <-time.After(2500 * time.Millisecond):
						log.Print("shutdown recovery will retry at boot/logon")
					}
				}
				return 0
			}
			result, _, _ := def.Call(hwnd, uintptr(msg), wparam, lparam)
			return result
		})
		name, _ := windows.UTF16PtrFromString("BlockAdsRecoverySessionWindow")
		wc := shutdownClass{Proc: proc, Instance: instance, ClassName: name}
		wc.Size = uint32(unsafe.Sizeof(wc))
		atom, _, err := user.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 {
			log.Printf("register shutdown listener: %v", err)
			return
		}
		hwnd, _, err := user.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, 0, 0, instance, 0)
		if hwnd == 0 {
			log.Printf("create shutdown listener: %v", err)
			return
		}
		defer user.NewProc("DestroyWindow").Call(hwnd)
		var message shutdownMessage
		for {
			result, _, _ := user.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
			if int32(result) <= 0 {
				return
			}
			user.NewProc("TranslateMessage").Call(uintptr(unsafe.Pointer(&message)))
			user.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&message)))
		}
	}()
}
