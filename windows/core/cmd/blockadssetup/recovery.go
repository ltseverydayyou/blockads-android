//go:build windows

package main

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func compare(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		x, y := 0, 0
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
	}
	return 0
}

// Only an exact MSI product identity is maintenance. Equal visible versions
// with different product codes must continue through the major upgrade path.
func isExactPackage(products []product, code string) bool {
	return len(products) == 1 && code != "" && strings.EqualFold(products[0].code, code)
}

func target(base string, products []product) (string, error) {
	dir := filepath.Join(base, "BlockAds")
	if len(products) > 1 {
		return "", fmt.Errorf("Multiple BlockAds installations are registered. Remove the extra installation before updating.")
	}
	if len(products) == 1 {
		p := products[0]
		if compare(p.version, version) > 0 {
			return "", fmt.Errorf("A newer BlockAds version (%s) is already installed.", p.version)
		}
		if strings.TrimSpace(p.dir) != "" {
			dir = filepath.Clean(p.dir)
		}
	}
	return dir, nil
}
func appImage(dir string) bool {
	matches, _ := filepath.Glob(filepath.Join(dir, "app", "blockads-windows-desktop-*.jar"))
	if len(matches) > 0 {
		return true
	}
	for _, name := range []string{"BlockAds.exe", "app/BlockAds.cfg", "runtime/BlockAdsCore.exe"} {
		if info, e := os.Stat(filepath.Join(dir, filepath.FromSlash(name))); e == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

// Refuse a broad user-selected folder, drive root, data directory or junction.
func eligible(dir string) (bool, error) {
	if !filepath.IsAbs(dir) || !strings.EqualFold(filepath.Base(filepath.Clean(dir)), "BlockAds") {
		return false, fmt.Errorf("Nonstandard install folder %q; choose a dedicated BlockAds folder.", dir)
	}
	info, e := os.Lstat(dir)
	if os.IsNotExist(e) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	if !info.IsDir() {
		return false, fmt.Errorf("Not a directory: %s", dir)
	}
	if link, e := reparse(dir); e != nil || link {
		return false, fmt.Errorf("Installation directory is a link or inaccessible: %s", dir)
	}
	entries, e := os.ReadDir(dir)
	if e != nil {
		return false, e
	}
	if len(entries) == 0 {
		return false, nil
	}
	if !appImage(dir) {
		return false, fmt.Errorf("Unrecognized existing folder: %s", dir)
	}
	return true, nil
}

type backup struct{ original, saved string }

func sibling(dir, suffix string) (string, error) {
	p, e := os.MkdirTemp(filepath.Dir(dir), filepath.Base(dir)+suffix)
	if e != nil {
		return "", e
	}
	return p, os.Remove(p)
}
func stage(dir string) (backup, error) {
	ok, e := eligible(dir)
	if e != nil || !ok {
		return backup{}, e
	}
	p, e := sibling(dir, ".install-backup-")
	if e != nil {
		return backup{}, e
	}
	if e = renameInstallDir(dir, p); e != nil {
		return backup{}, fmt.Errorf("Cannot move old BlockAds files: %w", e)
	}
	return backup{dir, p}, nil
}
func restore(b backup) error {
	if b.saved == "" {
		return nil
	}
	if _, e := os.Lstat(b.original); e == nil {
		p, e := sibling(b.original, ".install-failed-")
		if e != nil {
			return e
		}
		if e = os.Rename(b.original, p); e != nil {
			return e
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	return os.Rename(b.saved, b.original)
}

// Copy known pre-BlockAdsData preferences only if no newer data exists.
func migrateLegacy(oldDir, data string) error {
	for _, name := range []string{"settings.json", "filters.json", "rules.json", "dns_logs.json", "dns_backup.json", "remote_filters", "web_ca"} {
		src := filepath.Join(oldDir, name)
		if _, e := os.Lstat(src); os.IsNotExist(e) {
			continue
		} else if e != nil {
			return e
		}
		if e := filepath.WalkDir(src, func(path string, d os.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if link, e := reparse(path); e != nil || link {
				return fmt.Errorf("Linked legacy data: %s", path)
			}
			rel, e := filepath.Rel(oldDir, path)
			if e != nil {
				return e
			}
			dst := filepath.Join(data, rel)
			if d.IsDir() {
				return os.MkdirAll(dst, 0700)
			}
			info, e := d.Info()
			if e != nil {
				return e
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("Unsupported legacy file: %s", path)
			}
			if _, e := os.Lstat(dst); e == nil {
				return nil
			} else if !os.IsNotExist(e) {
				return e
			}
			b, e := os.ReadFile(path)
			if e != nil {
				return e
			}
			f, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if os.IsExist(e) {
				return nil
			}
			if e != nil {
				return e
			}
			_, e = f.Write(b)
			ce := f.Close()
			if e != nil {
				return e
			}
			return ce
		}); e != nil {
			return e
		}
	}
	return nil
}

// Retain backups containing any unknown or legacy information. A standard
// app image can be removed after the expected version was verified.
func cleanupStandardBackup(path string) {
	entries, e := os.ReadDir(path)
	if e != nil {
		return
	}
	for _, d := range entries {
		switch d.Name() {
		case "app", "runtime", "BlockAds.exe":
		default:
			return
		}
	}
	e = filepath.WalkDir(path, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		link, e := reparse(p)
		if e != nil {
			return e
		}
		if link {
			return fmt.Errorf("Linked backup")
		}
		return nil
	})
	if e == nil {
		_ = os.RemoveAll(path)
	}
}

func completeImage(dir, v string) bool {
	if dir == "" {
		return false
	}
	for _, name := range []string{"BlockAds.exe", "app/BlockAds.cfg", "runtime/bin/server/jvm.dll", "runtime/lib/modules", "runtime/legal/java.net.http/ASSEMBLY_EXCEPTION"} {
		if info, e := os.Stat(filepath.Join(dir, filepath.FromSlash(name))); e != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return false
		}
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "app", "blockads-windows-desktop-"+v+"-*.jar"))
	return len(matches) > 0
}

// Windows can briefly retain Java/JAR file handles even after the launcher
// and core have exited. Retry only transient access/sharing errors; never
// replace files if the app comes back or a permanent error occurs.
func renameInstallDir(source, destination string) error {
	deadline := time.Now().Add(20 * time.Second)
	for {
		err := os.Rename(source, destination)
		if err == nil {
			return nil
		}
		if !errors.Is(err, windows.ERROR_ACCESS_DENIED) && !errors.Is(err, windows.ERROR_SHARING_VIOLATION) && !errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			return err
		}
		if time.Now().After(deadline) {
			return err
		}
		desktop, core, inspectErr := runningApps()
		if inspectErr != nil {
			return inspectErr
		}
		if desktop || core {
			return fmt.Errorf("BlockAds reopened while setup was preparing the update")
		}
		time.Sleep(500 * time.Millisecond)
	}
}
