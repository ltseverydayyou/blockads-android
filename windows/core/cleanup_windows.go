package blockadswin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func CleanupOwnedState(owner string) error {
	pid, err := strconv.Atoi(owner)
	if err != nil || pid <= 0 {
		return fmt.Errorf("invalid cleanup owner")
	}
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "BlockAdsData")
	m := &Manager{dataDir: dir}
	if b, e := os.ReadFile(filepath.Join(dir, "proxy_backup.json")); e == nil {
		var backup proxyBackup
		if json.Unmarshal(b, &backup) == nil && backup.Owner == pid {
			if err = m.restoreSystemProxy(); err != nil {
				return err
			}
		}
	}
	script := fmt.Sprintf(`$ErrorActionPreference='Stop';$old=@(Get-DnsClientNrptRule -ErrorAction SilentlyContinue|Where-Object{$_.DisplayName -eq 'BlockAds DNS Filter' -and $_.Comment -eq 'BlockAds DNS-only interception owner=%d'});foreach($r in $old){Remove-DnsClientNrptRule -Name $r.Name -Force};Get-NetFirewallRule -Group 'BlockAds managed application rules' -ErrorAction SilentlyContinue|Where-Object{$_.Description -eq 'BlockAds owner=%d'}|Remove-NetFirewallRule;Clear-DnsClientCache`, pid, pid)
	if out, err := hiddenCommand("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput(); err != nil {
		return fmt.Errorf("recover protection settings: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
