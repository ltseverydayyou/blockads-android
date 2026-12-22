//go:build windows

package main

import (
	core "github.com/ltseverydayyou/blockads-windows-core"
	"os"
	"os/exec"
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
	script := "$targetPid=" + pid + ";try{Wait-Process -Id $targetPid -ErrorAction Stop}catch{};for($i=0;$i -lt 3;$i++){& '" + strings.ReplaceAll(exe, "'", "''") + "' --cleanup-owner " + owner + ";if($LASTEXITCODE -eq 0){break};Start-Sleep -Seconds 2}"
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if err := cmd.Start(); err == nil {
		_ = cmd.Process.Release()
	}
}
