//go:build windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func put(t *testing.T, p, value string) {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte(value), 0600); e != nil {
		t.Fatal(e)
	}
}
func read(t *testing.T, p, want string) {
	t.Helper()
	b, e := os.ReadFile(p)
	if e != nil || string(b) != want {
		t.Fatalf("%s: %q, %v", p, b, e)
	}
}
func TestPartialImageRollback(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "BlockAds")
	data := filepath.Join(base, "BlockAdsData")
	put(t, filepath.Join(dir, "app", "blockads-windows-desktop-2.1.0-broken.jar"), "old")
	put(t, filepath.Join(dir, "runtime", "lib", "modules"), "partial")
	put(t, filepath.Join(dir, "settings.json"), "legacy")
	put(t, filepath.Join(data, "settings.json"), "current")
	if e := migrateLegacy(dir, data); e != nil {
		t.Fatal(e)
	}
	b, e := stage(dir)
	if e != nil || b.saved == "" {
		t.Fatal(b, e)
	}
	if _, e = os.Stat(dir); !os.IsNotExist(e) {
		t.Fatal("old image still present")
	}
	read(t, filepath.Join(data, "settings.json"), "current")
	put(t, filepath.Join(dir, "runtime", "legal", "java.net.http", "ASSEMBLY_EXCEPTION"), "failed")
	if e := restore(b); e != nil {
		t.Fatal(e)
	}
	read(t, filepath.Join(dir, "app", "blockads-windows-desktop-2.1.0-broken.jar"), "old")
	read(t, filepath.Join(dir, "settings.json"), "legacy")
	read(t, filepath.Join(data, "settings.json"), "current")
}
func TestFreshAndForeignFolders(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "BlockAds")
	if b, e := stage(dir); e != nil || b.saved != "" {
		t.Fatal(b, e)
	}
	put(t, filepath.Join(dir, "unrelated.txt"), "keep")
	if _, e := stage(dir); e == nil {
		t.Fatal("foreign folder staged")
	}
	read(t, filepath.Join(dir, "unrelated.txt"), "keep")
	if _, e := stage(base); e == nil {
		t.Fatal("broad folder staged")
	}
}
func TestSuccessfulBackupCleanup(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "BlockAds")
	put(t, filepath.Join(dir, "app", "blockads-windows-desktop-2.1.2-x.jar"), "old")
	b, e := stage(dir)
	if e != nil {
		t.Fatal(e)
	}
	cleanupStandardBackup(b.saved)
	if _, e = os.Stat(b.saved); !os.IsNotExist(e) {
		t.Fatal("known backup not cleaned")
	}
	put(t, filepath.Join(dir, "BlockAds.exe"), "old")
	put(t, filepath.Join(dir, "settings.json"), "keep")
	b, e = stage(dir)
	if e != nil {
		t.Fatal(e)
	}
	cleanupStandardBackup(b.saved)
	read(t, filepath.Join(b.saved, "settings.json"), "keep")
}
func TestCompleteImage(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "app", "blockads-windows-desktop-2.1.3-x.jar"), "new")
	if completeImage(dir, "2.1.3") {
		t.Fatal("partial image accepted")
	}
	for _, p := range []string{"BlockAds.exe", "app/BlockAds.cfg", "runtime/bin/server/jvm.dll", "runtime/lib/modules", "runtime/legal/java.net.http/ASSEMBLY_EXCEPTION"} {
		put(t, filepath.Join(dir, filepath.FromSlash(p)), "ok")
	}
	if !completeImage(dir, "2.1.3") || completeImage(dir, "2.1.2") {
		t.Fatal("version validation failed")
	}
}

func TestWindowsVersionUpgrade(t *testing.T) {
	previous := version
	defer func() { version = previous }()
	version = "2.1.3"
	base := t.TempDir()
	dir := filepath.Join(base, "BlockAds")
	if compare("2.1.2", version) >= 0 {
		t.Fatal("previous Windows release is not treated as an upgrade")
	}
	if got, e := target(base, []product{{version: "2.1.2", dir: dir}}); e != nil || got != dir {
		t.Fatal(got, e)
	}
	if _, e := target(base, []product{{version: "2.1.4", dir: dir}}); e == nil {
		t.Fatal("downgrade allowed")
	}
}

func TestExactPackageRepairDetection(t *testing.T) {
	installed := []product{{version: "2.1.3", code: "{AAAAAAAA-AAAA-AAAA-AAAA-AAAAAAAAAAAA}"}}
	if !isExactPackage(installed, "{aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa}") {
		t.Fatal("identical package not detected for repair")
	}
	if isExactPackage(installed, "{BBBBBBBB-BBBB-BBBB-BBBB-BBBBBBBBBBBB}") ||
		isExactPackage(installed, "") || isExactPackage(nil, installed[0].code) ||
		isExactPackage(append(installed, installed[0]), installed[0].code) {
		t.Fatal("unrelated or ambiguous package treated as repair")
	}
}
