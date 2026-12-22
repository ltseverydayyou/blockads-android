//go:build windows

package blockadswin

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// Persistent settings are tagged with PID AND process creation time. A PID
// alone is not a valid owner across reboot or after PID reuse.
type recoveryOwner struct {
	PID   int
	Start uint64
}

func processCreationTime(h windows.Handle) (uint64, error) {
	var c, e, k, u windows.Filetime
	if err := windows.GetProcessTimes(h, &c, &e, &k, &u); err != nil {
		return 0, err
	}
	return uint64(c.HighDateTime)<<32 | uint64(c.LowDateTime), nil
}
func currentRecoveryOwner() (recoveryOwner, error) {
	start, err := processCreationTime(windows.CurrentProcess())
	return recoveryOwner{os.Getpid(), start}, err
}
func CurrentOwnerToken() (string, error) {
	o, err := currentRecoveryOwner()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d:%d", o.PID, o.Start), nil
}
func parseRecoveryOwner(s string) (recoveryOwner, error) {
	p := strings.Split(s, ":")
	if len(p) < 1 || len(p) > 2 {
		return recoveryOwner{}, fmt.Errorf("invalid recovery owner")
	}
	pid, err := strconv.Atoi(p[0])
	if err != nil || pid <= 0 {
		return recoveryOwner{}, fmt.Errorf("invalid recovery owner")
	}
	o := recoveryOwner{PID: pid}
	if len(p) == 2 {
		o.Start, err = strconv.ParseUint(p[1], 10, 64)
		if err != nil || o.Start == 0 {
			return recoveryOwner{}, fmt.Errorf("invalid recovery owner")
		}
	}
	return o, nil
}
func (o recoveryOwner) marker() string {
	if o.Start == 0 {
		return fmt.Sprintf("owner=%d", o.PID)
	}
	return fmt.Sprintf("owner=%d start=%d", o.PID, o.Start)
}
func sameRecoveryOwner(a, b recoveryOwner) bool { return a.PID == b.PID && a.Start == b.Start }
func (o recoveryOwner) alive() bool {
	if o.PID <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(o.PID))
	if err != nil {
		return errors.Is(err, windows.ERROR_ACCESS_DENIED)
	}
	defer windows.CloseHandle(h)
	var exitCode uint32
	if windows.GetExitCodeProcess(h, &exitCode) == nil && exitCode != 259 {
		return false
	} // STILL_ACTIVE
	if o.Start != 0 {
		start, e := processCreationTime(h)
		return e != nil || start == o.Start
	}
	// Old releases stored only a PID. Do not mistake unrelated processes for BlockAds.
	chars := make([]uint16, 32768)
	n := uint32(len(chars))
	if err := windows.QueryFullProcessImageName(h, 0, &chars[0], &n); err != nil {
		return true
	}
	return strings.EqualFold(filepath.Base(windows.UTF16ToString(chars[:n])), "BlockAdsCore.exe")
}

// This SYSTEM startup action is intentionally self-contained and invokes
// only the trusted Windows PowerShell binary. Never run user-writable files
// or consume user-supplied commands from an elevated scheduled task.
const staleMachineRecoveryScript = `
$ErrorActionPreference='Stop'
function Test-StaleBlockAdsOwner([string]$text,[string]$prefix) {
  $pattern='^'+[regex]::Escape($prefix)+'owner=(\d+)(?: start=(\d+))?$'
  if($text -notmatch $pattern){return $false}
  $id=[int]$Matches[1];$stamp=$Matches[2]
  $ownerProcess=Get-Process -Id $id -ErrorAction SilentlyContinue
  if($null -eq $ownerProcess){return $true}
  if($ownerProcess.ProcessName -ine 'BlockAdsCore'){return $true}
  if($stamp){try{return $ownerProcess.StartTime.ToUniversalTime().ToFileTimeUtc() -ne [long]$stamp}catch{return $false}}
  return $false
}
$changed=$false
$rules=@(Get-DnsClientNrptRule -ErrorAction Stop | Where-Object {$_.DisplayName -eq 'BlockAds DNS Filter' -and (Test-StaleBlockAdsOwner $_.Comment 'BlockAds DNS-only interception ')})
foreach($rule in $rules){Remove-DnsClientNrptRule -Name $rule.Name -Force -ErrorAction Stop;$changed=$true}
$firewall=@(Get-NetFirewallRule -Group 'BlockAds managed application rules' -ErrorAction SilentlyContinue | Where-Object {Test-StaleBlockAdsOwner $_.Description 'BlockAds '})
foreach($rule in $firewall){Remove-NetFirewallRule -Name $rule.Name -ErrorAction Stop}
if($changed){Clear-DnsClientCache -ErrorAction Stop}
`

func psLiteral(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
func encodePowerShell(s string) string {
	units := utf16.Encode([]rune(s))
	b := make([]byte, len(units)*2)
	for i, u := range units {
		binary.LittleEndian.PutUint16(b[i*2:], u)
	}
	return base64.StdEncoding.EncodeToString(b)
}
func trustedPowerShell() (string, error) {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"), nil
}
func powershellRecovery(script string) error {
	ps, err := trustedPowerShell()
	if err != nil {
		return err
	}
	out, err := hiddenCommand(ps, "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
func recoverStaleMachineState() error {
	if err := powershellRecovery(staleMachineRecoveryScript); err != nil {
		return fmt.Errorf("recover stale BlockAds network rules: %w", err)
	}
	return nil
}

func recoveryRegistrationScript(exe, ps string) string {
	encoded := encodePowerShell(staleMachineRecoveryScript)
	return `$ErrorActionPreference='Stop'
$ps=` + psLiteral(ps) + `
$settings=New-ScheduledTaskSettingsSet -StartWhenAvailable -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit (New-TimeSpan -Minutes 2) -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1) -MultipleInstances IgnoreNew
# Retry independently of desktop/core process trees, even if both are forcibly killed.
$periodic=New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(1) -RepetitionInterval (New-TimeSpan -Minutes 1)
$machineAction=New-ScheduledTaskAction -Execute $ps -Argument ` + psLiteral("-NoProfile -NonInteractive -WindowStyle Hidden -EncodedCommand "+encoded) + `
$systemPrincipal=New-ScheduledTaskPrincipal -UserId 'SYSTEM' -LogonType ServiceAccount -RunLevel Highest
Register-ScheduledTask -TaskName 'BlockAds-RecoverNetwork' -Action $machineAction -Trigger @((New-ScheduledTaskTrigger -AtStartup),(New-ScheduledTaskTrigger -AtLogOn)) -Principal $systemPrincipal -Settings $settings -Description 'Remove only abandoned BlockAds DNS and firewall rules after boot, logon or process loss; never start protection.' -Force | Out-Null
Register-ScheduledTask -TaskName 'BlockAds-RecoverNetworkPeriodic' -Action $machineAction -Trigger $periodic -Principal $systemPrincipal -Settings $settings -Description 'Retry abandoned BlockAds network cleanup even if the core and its watchdog were forcibly stopped.' -Force | Out-Null
$user=[Security.Principal.WindowsIdentity]::GetCurrent()
$sid=$user.User.Value
$userAction=New-ScheduledTaskAction -Execute ` + psLiteral(exe) + ` -Argument '--recover-proxy'
$userPrincipal=New-ScheduledTaskPrincipal -UserId $sid -LogonType Interactive -RunLevel Limited
Register-ScheduledTask -TaskName ('BlockAds-RecoverProxy-'+$sid) -Action $userAction -Trigger (New-ScheduledTaskTrigger -AtLogOn -User $user.Name) -Principal $userPrincipal -Settings $settings -Description 'Restore this user''s own proxy configuration if BlockAds was interrupted. Does not launch the app.' -Force | Out-Null
Register-ScheduledTask -TaskName ('BlockAds-RecoverProxyPeriodic-'+$sid) -Action $userAction -Trigger $periodic -Principal $userPrincipal -Settings $settings -Description 'Retry abandoned BlockAds proxy recovery without launching the desktop app.' -Force | Out-Null
`
}
func ensureRecoveryTasks() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	ps, err := trustedPowerShell()
	if err != nil {
		return err
	}
	if err = powershellRecovery(recoveryRegistrationScript(exe, ps)); err != nil {
		return fmt.Errorf("cannot enable safe reboot recovery (protection left off): %w", err)
	}
	return nil
}

// Periodic recovery is needed only while system interception may be owned.
// Keep independent boot/logon tasks installed but stop the extra interval
// checks after verified cleanup, so ordinary idle machines do no polling.
func removePeriodicRecoveryTasks() error {
	return powershellRecovery(`$ErrorActionPreference='Stop'
$sid=[Security.Principal.WindowsIdentity]::GetCurrent().User.Value
foreach($name in @('BlockAds-RecoverNetworkPeriodic',('BlockAds-RecoverProxyPeriodic-'+$sid))){
 $task=Get-ScheduledTask -TaskName $name -ErrorAction SilentlyContinue
 if($null -ne $task){Unregister-ScheduledTask -TaskName $name -Confirm:$false -ErrorAction Stop}
}`)
}

// Invoked by the limited, user-specific logon task before elevation/GUI.
// A concurrent new core is protected by the same on-disk proxy lock.
func RecoverStaleProxy() error {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return fmt.Errorf("LOCALAPPDATA unavailable")
	}
	dir := filepath.Join(base, "BlockAdsData")
	path := filepath.Join(dir, "proxy_backup.json")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	m := &Manager{dataDir: dir}
	return m.withProxyLock(func() error {
		saved, err := m.readProxyBackup()
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if (recoveryOwner{saved.Owner, saved.OwnerStart}).alive() {
			return nil
		}
		return m.restoreSystemProxyLocked()
	})
}
