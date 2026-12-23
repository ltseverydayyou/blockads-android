//go:build windows

package main

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var version = "dev"
var payloadProductCode = ""

func setup(args []string) (code int, err error) {
	quiet := false
	for _, arg := range args {
		switch strings.ToLower(arg) {
		case "/quiet", "/qn", "/passive":
			quiet = true
		case "/norestart":
		default:
			return 87, fmt.Errorf("Unsupported setup option: %s", arg)
		}
	}
	if len(payload) == 0 {
		return 1, fmt.Errorf("Embedded installer is missing")
	}
	base, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		return 1, err
	}
	data := filepath.Join(base, "BlockAdsData")
	if err = os.MkdirAll(data, 0700); err != nil {
		return 1, err
	}
	lock, err := windows.CreateFile(wide(filepath.Join(data, "setup.lock")), windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return 1618, fmt.Errorf("Another BlockAds setup is running: %w", err)
	}
	defer windows.CloseHandle(lock)
	products, err := installed()
	if err != nil {
		return 1, err
	}
	dir, err := target(base, products)
	if err != nil {
		return 1, err
	}
	change, err := eligible(dir)
	if err != nil {
		return 1, err
	}
	d, c, err := runningApps()
	if err != nil {
		return 1, err
	}
	repair := isExactPackage(products, payloadProductCode)
	if !quiet && (change || d || c || repair) {
		message := "Setup will close BlockAds, preserve your settings and replace the old application files. Continue?"
		if repair {
			message = "This exact BlockAds build is already installed. Setup will repair its application files and preserve your settings. Continue?"
		}
		if dialog(message, 0x21) != 1 {
			return 1602, nil
		}
	}
	if err = closeApps(data); err != nil {
		return 1, err
	}
	if change {
		if err = migrateLegacy(dir, data); err != nil {
			return 1, err
		}
	}
	// Equal-version builds use a new MSI ProductCode and the same UpgradeCode.
	// MSI replaces that registered package transactionally; leave the old image
	// in place for Windows Installer to roll back on failure. Older major
	// upgrades and unregistered partial images still use the staging backup.
	// Exact-package repair also stages the old image: the MSI Java runtime
	// cannot reliably be copied over the existing files (2349/1304).
	var b backup
	if repair || len(products) == 0 || compare(products[0].version, version) < 0 {
		b, err = stage(dir)
		if err != nil {
			return 1, err
		}
	}
	success := false
	defer func() {
		if !success && b.saved != "" {
			if e := restore(b); e != nil {
				err = fmt.Errorf("%v; previous installation preserved at %s (restore failed: %v)", err, b.saved, e)
			}
		}
	}()
	temp, err := os.MkdirTemp("", "BlockAdsSetup-")
	if err != nil {
		return 1, err
	}
	defer os.RemoveAll(temp)
	inner := filepath.Join(temp, "BlockAdsInstaller.msi")
	if err = os.WriteFile(inner, payload, 0600); err != nil {
		return 1, err
	}
	// Run MSI directly, not the nested EXE bootstrapper. A visible wizard (or
	// explicitly requested quiet/passive mode) reports the actual MSI result.
	// Keep the install log outside the temporary payload directory.
	var msiArgs = []string{"/i", inner, "/L*v", filepath.Join(data, "setup-msi.log"), "/norestart"}
	for _, arg := range args {
		switch strings.ToLower(arg) {
		case "/quiet", "/qn":
			msiArgs = append(msiArgs, "/qn")
		case "/passive":
			msiArgs = append(msiArgs, "/passive")
		}
	}
	if len(products) == 1 {
		msiArgs = append(msiArgs, "INSTALLDIR="+dir)
	}
	if repair {
		// Bypass the maintenance wizard's overlapping-file Repair action.
		// Reinstall all files into the now-empty application location, with
		// rollback to the staged original if MSI fails. Do not recache a
		// changed package or weaken Windows Installer's repair security.
		msiArgs = append(msiArgs, "REINSTALL=ALL", "REINSTALLMODE=amus")
		if !quiet {
			msiArgs = append(msiArgs, "/passive")
		}
	}
	systemDir, systemErr := windows.GetSystemDirectory()
	if systemErr != nil {
		return 1, systemErr
	}
	command := exec.Command(filepath.Join(systemDir, "msiexec.exe"), msiArgs...)
	command.Dir = temp
	err = command.Run()
	if err != nil {
		code = 1
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			code = exit.ExitCode()
		}
		if code == 1602 {
			return code, nil
		}
		if code != 3010 && code != 1641 {
			return code, fmt.Errorf("Windows Installer failed (%d). Your previous installation was preserved.", code)
		}
	}
	products, err = installed()
	if err != nil {
		return 1, err
	}
	for _, p := range products {
		if compare(p.version, version) == 0 && completeImage(p.dir, version) {
			success = true
			_ = os.Remove(filepath.Join(data, "setup-error.log"))
			if b.saved != "" {
				cleanupStandardBackup(b.saved)
			}
			return code, nil
		}
	}
	return 1602, fmt.Errorf("Windows Installer did not register the expected version; the previous installation was preserved.")
}
func main() {
	code, err := setup(os.Args[1:])
	quiet := false
	for _, a := range os.Args[1:] {
		if strings.EqualFold(a, "/quiet") || strings.EqualFold(a, "/qn") {
			quiet = true
		}
	}
	if err != nil {
		if base, e := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0); e == nil {
			_ = os.WriteFile(filepath.Join(base, "BlockAdsData", "setup-error.log"), []byte(err.Error()), 0600)
		}
		if !quiet {
			dialog(err.Error(), 0x10)
		}
		if code == 0 {
			code = 1
		}
	}
	os.Exit(code)
}
