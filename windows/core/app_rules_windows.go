package blockadswin

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const firewallGroup = "BlockAds managed application rules"

func (m *Manager) syncFirewall(rules []AppRule, active bool) error {
	owner, ownerErr := currentRecoveryOwner()
	if ownerErr != nil {
		return ownerErr
	}
	paths := []string{}
	if active {
		for _, rule := range rules {
			if rule.Blocked {
				paths = append(paths, rule.Path)
			}
		}
	}
	b, _ := json.Marshal(paths)
	data := string(b)
	script := `$ErrorActionPreference='Stop';$old=@(Get-NetFirewallRule -ErrorAction Stop|Where-Object{$_.Group -eq 'BlockAds managed application rules' -and $_.Description -eq 'BlockAds ` + owner.marker() + `'});$new=@();$paths=ConvertFrom-Json '` + strings.ReplaceAll(data, "'", "''") + `';try{foreach($path in $paths){$new+=New-NetFirewallRule -DisplayName ('BlockAds: '+[IO.Path]::GetFileName($path)) -Group 'BlockAds managed application rules' -Description 'BlockAds ` + owner.marker() + `' -Direction Outbound -Action Block -Program $path -Profile Any -Enabled True}}catch{if($new.Count -gt 0){$new|Remove-NetFirewallRule -ErrorAction SilentlyContinue};throw};if($old.Count -gt 0){$old|Remove-NetFirewallRule -ErrorAction Stop};if($paths.Count -eq 0){$remaining=@(Get-NetFirewallRule -ErrorAction Stop|Where-Object{$_.Group -eq 'BlockAds managed application rules' -and $_.Description -eq 'BlockAds ` + owner.marker() + `'});if($remaining.Count -gt 0){throw 'BlockAds firewall rules still present after cleanup'}}`
	if len(paths) > 0 {
		check := `$ErrorActionPreference='Stop';$p=@(Get-NetFirewallProfile);if(@($p|Where-Object{-not $_.Enabled}).Count -gt 0){throw 'Enable Windows Defender Firewall for all network profiles before using app blocking'}`
		if out, err := hiddenCommand("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", check).CombinedOutput(); err != nil {
			return fmt.Errorf("firewall not active: %s", strings.TrimSpace(string(out)))
		}
	}
	if out, err := hiddenCommand("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput(); err != nil {
		return fmt.Errorf("update Windows firewall rules: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func clientExecutable(addr string) string {
	_, raw, err := net.SplitHostPort(addr)
	if err != nil {
		return ""
	}
	port, err := strconv.Atoi(raw)
	if err != nil {
		return ""
	}
	proc := windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")
	var size uint32
	r, _, _ := proc.Call(0, uintptr(unsafe.Pointer(&size)), 0, windows.AF_INET, 5, 0)
	if r != uintptr(windows.ERROR_INSUFFICIENT_BUFFER) || size < 4 || size > 16*1024*1024 {
		return ""
	}
	buf := make([]byte, size)
	r, _, _ = proc.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, windows.AF_INET, 5, 0)
	if r != 0 {
		return ""
	}
	count := int(binary.LittleEndian.Uint32(buf[:4]))
	for i := 0; i < count; i++ {
		start := 4 + i*24
		if start+24 > len(buf) {
			return ""
		}
		row := buf[start : start+24]
		if int(binary.BigEndian.Uint16(row[8:10])) != port || binary.BigEndian.Uint16(row[16:18]) != 8755 {
			continue
		}
		if row[4] != 127 || row[12] != 127 {
			continue
		}
		pid := binary.LittleEndian.Uint32(row[20:24])
		process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
		if err != nil {
			return ""
		}
		chars := make([]uint16, 32768)
		n := uint32(len(chars))
		err = windows.QueryFullProcessImageName(process, 0, &chars[0], &n)
		_ = windows.CloseHandle(process)
		if err != nil {
			return ""
		}
		return windows.UTF16ToString(chars[:n])
	}
	return ""
}
