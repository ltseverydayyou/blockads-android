//go:build windows

package main

import (
	core "github.com/ltseverydayyou/blockads-windows-core"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var shellExecuteW = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteW")

func ensureElevated() bool {
	if windows.GetCurrentProcessToken().IsElevated() {
		return true
	}

	exe, err := os.Executable()
	if err != nil {
		return false
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(exe)
	cwd, _ := os.Getwd()
	dir, _ := windows.UTF16PtrFromString(cwd)

	_, _, _ = shellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		0,
		uintptr(unsafe.Pointer(dir)),
		0,
	)
	return false
}

func startDNSCleanupWatchdog() {
	pid := strconv.Itoa(os.Getpid())
	owner, ownerErr := core.CurrentOwnerToken()
	if ownerErr != nil {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	script := "$targetPid=" + pid + ";try{Wait-Process -Id $targetPid -ErrorAction Stop}catch{};for($i=0;$i -lt 3;$i++){try{$p=Start-Process -FilePath '" + strings.ReplaceAll(exe, "'", "''") + "' -ArgumentList '--cleanup-owner " + owner + "' -WindowStyle Hidden -Wait -PassThru -ErrorAction Stop;if($p.ExitCode -eq 0){break}}catch{};Start-Sleep -Seconds 2}"
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return
	}
	path := filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe")
	// Escape the desktop/core job when permitted; fall back to a normal
	// detached watchdog if a host job disallows breakaway.
	for _, flags := range []uint32{0x09000000, 0x08000000} {
		cmd := exec.Command(path, "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags}
		if err := cmd.Start(); err == nil {
			_ = cmd.Process.Release()
			return
		}
	}
}
