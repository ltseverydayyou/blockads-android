//go:build windows

package blockadswin

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecoveryOwnerGeneration(t *testing.T) {
	token, err := CurrentOwnerToken()
	if err != nil {
		t.Fatal(err)
	}
	owner, err := parseRecoveryOwner(token)
	if err != nil {
		t.Fatal(err)
	}
	if owner.PID != os.Getpid() || owner.Start == 0 || !owner.alive() {
		t.Fatalf("current owner not recognized: %+v", owner)
	}
	reused := owner
	reused.Start--
	if reused.alive() || sameRecoveryOwner(owner, reused) {
		t.Fatal("reused PID was treated as the same owner")
	}
	for _, bad := range []string{"", "0", "12:0", "12:-1", "1:2:3", "12;evil"} {
		if _, err := parseRecoveryOwner(bad); err == nil {
			t.Fatalf("accepted invalid token %q", bad)
		}
	}
}

func TestRecoveryBootScriptPreservesLiveAndForeignRules(t *testing.T) {
	// Shadow the network cmdlets; this exercises the exact startup task script
	// without reading or changing the machine's live DNS/firewall settings.
	mocks := `
 $script:fixtureTime=[datetime]::UtcNow
 $ticks=$script:fixtureTime.ToFileTimeUtc()
 $script:removed=@()
 function Get-Process { [CmdletBinding()] param([int]$Id)
  if($Id -eq 11 -or $Id -eq 12){[pscustomobject]@{ProcessName='BlockAdsCore';StartTime=$script:fixtureTime}}
  elseif($Id -eq 13){[pscustomobject]@{ProcessName='unrelated';StartTime=$script:fixtureTime}}
 }
 function Get-DnsClientNrptRule { [CmdletBinding()] param()
  [pscustomobject]@{Name='live';DisplayName='BlockAds DNS Filter';Comment=("BlockAds DNS-only interception owner=11 start="+$ticks)}
  [pscustomobject]@{Name='reused';DisplayName='BlockAds DNS Filter';Comment=("BlockAds DNS-only interception owner=12 start="+($ticks-100))}
  [pscustomobject]@{Name='dead';DisplayName='BlockAds DNS Filter';Comment='BlockAds DNS-only interception owner=14'}
  [pscustomobject]@{Name='legacy-reused';DisplayName='BlockAds DNS Filter';Comment='BlockAds DNS-only interception owner=13'}
  [pscustomobject]@{Name='manual';DisplayName='BlockAds DNS Filter';Comment='custom policy'}
  [pscustomobject]@{Name='foreign';DisplayName='Another DNS Filter';Comment='BlockAds DNS-only interception owner=14'}
 }
 function Remove-DnsClientNrptRule { [CmdletBinding()] param([string]$Name,[switch]$Force) $script:removed+=('dns:'+$Name) }
 function Get-NetFirewallRule { [CmdletBinding()] param([string]$Group)
  [pscustomobject]@{Name='live';Description=("BlockAds owner=11 start="+$ticks)}
  [pscustomobject]@{Name='stale';Description='BlockAds owner=14'}
  [pscustomobject]@{Name='manual';Description='custom rule'}
 }
 function Remove-NetFirewallRule { [CmdletBinding()] param([string]$Name) $script:removed+=('fw:'+$Name) }
 function Clear-DnsClientCache { [CmdletBinding()] param() $script:removed+='cache' }
 `
	result := `
 $expected=@('dns:reused','dns:dead','dns:legacy-reused','fw:stale','cache')
 if(Compare-Object $expected $script:removed){throw "Unexpected changes: $($script:removed -join ',')"}
 `
	if err := powershellRecovery(mocks + staleMachineRecoveryScript + result); err != nil {
		t.Fatal(err)
	}
}
func TestRecoveryTaskRegistrationUsesTrustedSystemActionAndLimitedUserAction(t *testing.T) {
	ps, err := trustedPowerShell()
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(t.TempDir(), "BlockAdsCore.exe")
	script := recoveryRegistrationScript(exe, ps)
	if !strings.Contains(script, "-LogonType ServiceAccount -RunLevel Highest") || !strings.Contains(script, "-LogonType Interactive -RunLevel Limited") {
		t.Fatal("incorrect task privilege boundaries")
	}
	// Parse the exact registration command without executing it or modifying
	// the host's Task Scheduler. Never invoke Register-ScheduledTask in tests.
	if !strings.Contains(script, psLiteral(ps)) || !strings.Contains(script, "-AtStartup") || !strings.Contains(script, "-AtLogOn") || !strings.Contains(script, psLiteral(exe)) || !strings.Contains(script, "--recover-proxy") {
		t.Fatal("incorrect recovery task action/trigger")
	}
	parseOnly := "$source=[Text.Encoding]::Unicode.GetString([Convert]::FromBase64String('" + encodePowerShell(script) + "'));$null=[ScriptBlock]::Create($source)"
	if err := powershellRecovery(parseOnly); err != nil {
		t.Fatal(err)
	}
}
func TestLogonRecoverySkipsActiveOwner(t *testing.T) {
	base := t.TempDir()
	t.Setenv("LOCALAPPDATA", base)
	dir := filepath.Join(base, "BlockAdsData")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	m := &Manager{dataDir: dir}
	owner, err := currentRecoveryOwner()
	if err != nil {
		t.Fatal(err)
	}
	backup := proxyBackup{Owner: owner.PID, OwnerStart: owner.Start, Config: proxyConfig{Flags: 1, Server: "custom.example:8000"}}
	if err = m.writeProxyBackup(backup); err != nil {
		t.Fatal(err)
	}
	if err = RecoverStaleProxy(); err != nil {
		t.Fatal(err)
	}
	saved, err := m.readProxyBackup()
	if err != nil || saved != backup {
		t.Fatalf("active backup modified: %+v %v", saved, err)
	}
}

func TestAbandonedProxyRestoresOriginalOrPreservesManualChange(t *testing.T) {
	for _, tc := range []struct {
		name      string
		current   proxyConfig
		fail      bool
		wantWrite bool
	}{
		{"stale BlockAds", proxyConfig{Flags: 3, Server: webProxyAddr}, false, true},
		{"manual proxy", proxyConfig{Flags: 3, Server: "other.example:80"}, false, false},
		{"disabled proxy", proxyConfig{Flags: 1, Server: webProxyAddr}, false, false},
		{"failed restoration", proxyConfig{Flags: 3, Server: webProxyAddr}, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &Manager{dataDir: t.TempDir()}
			original := proxyConfig{Flags: 9, Server: "old.example:8080", Override: "<local>", PAC: "https://example.test/proxy.pac"}
			if err := m.writeProxyBackup(proxyBackup{Owner: 777, OwnerStart: 123, Config: original}); err != nil {
				t.Fatal(err)
			}
			wrote := false
			current := tc.current
			err := m.restoreProxyWith(func() (proxyConfig, error) { return current, nil }, func(got proxyConfig) error {
				wrote = true
				if got != original {
					t.Fatalf("restored wrong settings: %+v", got)
				}
				if tc.fail {
					return errors.New("simulated failure")
				}
				current = got
				return nil
			})
			if (err != nil) != tc.fail || wrote != tc.wantWrite {
				t.Fatal("unexpected recovery result", err, wrote)
			}
			_, err = m.readProxyBackup()
			if tc.fail && err != nil {
				t.Fatal("lost backup after failed restoration", err)
			}
			if !tc.fail && !os.IsNotExist(err) {
				t.Fatal("completed backup retained", err)
			}
		})
	}
}

func TestStopKeepsListenersWhenRedirectCleanupFails(t *testing.T) {
	m := &Manager{running: true, systemTunnelCleanup: func() error { return errors.New("simulated DNS cleanup failure") }}
	if err := m.Stop(false); err == nil {
		t.Fatal("cleanup failure was swallowed")
	}
	if !m.running || m.systemTunnelCleanup == nil {
		t.Fatal("listeners were cleared despite persistent redirect")
	}
}

func TestShutdownFailureKeepsCoreAvailableForRetry(t *testing.T) {
	failed := true
	m := &Manager{running: true, settingsPath: filepath.Join(t.TempDir(), "settings.json"), systemTunnelCleanup: func() error {
		if failed {
			return errors.New("blocked cleanup")
		}
		return nil
	}}
	if err := m.Shutdown(false); err == nil || !m.running || m.shuttingDown {
		t.Fatal("failed exit closed the core or prevented retry")
	}
	failed = false
	if err := m.Shutdown(false); err != nil || m.running || !m.shuttingDown {
		t.Fatalf("retry failed: %v", err)
	}
	if err := m.Start(false); err == nil {
		t.Fatal("core allowed network reactivation after final shutdown")
	}
}

func TestProxyRestoreRetainsBackupWhenReadbackFails(t *testing.T) {
	m := &Manager{dataDir: t.TempDir()}
	original := proxyConfig{Flags: 1}
	if err := m.writeProxyBackup(proxyBackup{Owner: 777, Config: original}); err != nil {
		t.Fatal(err)
	}
	current := proxyConfig{Flags: 3, Server: webProxyAddr}
	if err := m.restoreProxyWith(func() (proxyConfig, error) { return current, nil }, func(proxyConfig) error { return nil }); err == nil {
		t.Fatal("unverified restore accepted")
	}
	if _, err := m.readProxyBackup(); err != nil {
		t.Fatal("backup missing", err)
	}
}
