package blockadswin

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func CleanupOwnedState(token string) error {
	owner, err := parseRecoveryOwner(token)
	if err != nil {
		return err
	}
	// A detached watchdog only runs after the exact owner has exited.
	if owner.alive() {
		return nil
	}
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "BlockAdsData")
	m := &Manager{dataDir: dir}
	var proxyErr error
	if _, e := os.Stat(filepath.Join(dir, "proxy_backup.json")); e == nil {
		proxyErr = m.withProxyLock(func() error {
			saved, e := m.readProxyBackup()
			if os.IsNotExist(e) {
				return nil
			}
			if e != nil {
				return e
			}
			if sameRecoveryOwner(owner, recoveryOwner{saved.Owner, saved.OwnerStart}) {
				return m.restoreSystemProxyLocked()
			}
			return nil
		})
	} else if !os.IsNotExist(e) {
		proxyErr = e
	}
	// A failed proxy restore must not prevent DNS/firewall from recovering.
	script := fmt.Sprintf(`$ErrorActionPreference='Stop';$old=@(Get-DnsClientNrptRule -ErrorAction Stop|Where-Object{$_.DisplayName -eq 'BlockAds DNS Filter' -and $_.Comment -eq 'BlockAds DNS-only interception %s'});foreach($r in $old){Remove-DnsClientNrptRule -Name $r.Name -Force};Get-NetFirewallRule -Group 'BlockAds managed application rules' -ErrorAction SilentlyContinue|Where-Object{$_.Description -eq 'BlockAds %s'}|Remove-NetFirewallRule;if($old.Count -gt 0){Clear-DnsClientCache}`, owner.marker(), owner.marker())
	return errors.Join(proxyErr, powershellRecovery(script))
}
