package main

// Right-click menu under HKEY_CURRENT_USER, so no admin rights are needed. On Windows 11
// it shows under "Show more options".

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

// One top-level entry per verb, named <menuKey>.<verb>. A flyout menu under menuKey (used
// before) breaks for mixed selections: Explorer then also puts it in the Windows 11 menu with
// an empty flyout.
const menuKey = `Software\Classes\AllFilesystemObjects\shell\GDriveCleanup`

// menuPrefix starts each entry, so the three are seen to belong together
const menuPrefix = "G-drive: "

var (
	advapi32        = syscall.NewLazyDLL("advapi32.dll")
	regCreateKeyExW = advapi32.NewProc("RegCreateKeyExW")
	regSetValueExW  = advapi32.NewProc("RegSetValueExW")
	regDeleteTreeW  = advapi32.NewProc("RegDeleteTreeW")
)

const errorFileNotFound = 2

// menuKeys lists every key install may have made, the old flyout menu included.
func menuKeys() []string {
	keys := []string{menuKey}
	for _, v := range verbs {
		keys = append(keys, menuKey+"."+v.name)
	}
	return keys
}

func menuInstalled() bool {
	for _, k := range menuKeys() {
		var h syscall.Handle
		key, _ := syscall.UTF16PtrFromString(k)
		if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, key, 0, syscall.KEY_READ, &h) == nil {
			syscall.RegCloseKey(h)
			return true
		}
	}
	return false
}

// setValues creates key and sets its string values; the name "" is the key's default value.
func setValues(key string, values map[string]string) error {
	var h syscall.Handle
	k, _ := syscall.UTF16PtrFromString(key)
	if r, _, _ := regCreateKeyExW.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(k)),
		0, 0, 0, uintptr(syscall.KEY_WRITE), 0, uintptr(unsafe.Pointer(&h)), 0); r != 0 {
		return fmt.Errorf("registry %s: %w", key, syscall.Errno(r))
	}
	defer syscall.RegCloseKey(h)
	for name, value := range values {
		var n *uint16
		if name != "" {
			n, _ = syscall.UTF16PtrFromString(name)
		}
		data, _ := syscall.UTF16FromString(value)
		if r, _, _ := regSetValueExW.Call(uintptr(h), uintptr(unsafe.Pointer(n)), 0, syscall.REG_SZ,
			uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)*2)); r != 0 {
			return fmt.Errorf("registry %s\\%s: %w", key, name, syscall.Errno(r))
		}
	}
	return nil
}

// installCopy copies this exe to the user's programs folder, so the menu does not depend on
// the drive it was started from and Windows does not warn about a program from the network.
func installCopy() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	dst := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "g-drive-cleanup", "g-drive-cleanup.exe")
	if pathEqual(self, dst) {
		return dst, nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o777); err != nil {
		return "", err
	}
	in, err := os.Open(self)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return "", fmt.Errorf("could not replace %s (is it running?): %w", dst, unwrapPath(err))
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return "", err
	}
	return dst, out.Close()
}

func installMenu() error {
	exe, err := installCopy()
	if err != nil {
		return err
	}
	// Replaces an older install, also the flyout menu
	if err := uninstallMenu(); err != nil {
		return err
	}
	for _, v := range verbs {
		key := menuKey + "." + v.name
		// Player: show for any selection, also mixed types and more than 15 items;
		// Explorer still starts one process per item
		if err := setValues(key, map[string]string{"MUIVerb": menuPrefix + v.label, "MultiSelectModel": "Player"}); err != nil {
			return err
		}
		if err := setValues(key+`\command`, map[string]string{"": fmt.Sprintf(`"%s" %s "%%1"`, exe, v.name)}); err != nil {
			return err
		}
	}
	return nil
}

func uninstallMenu() error {
	for _, key := range menuKeys() {
		k, _ := syscall.UTF16PtrFromString(key)
		r, _, _ := regDeleteTreeW.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(k)))
		if r != 0 && r != errorFileNotFound {
			return fmt.Errorf("registry %s: %w", key, syscall.Errno(r))
		}
	}
	return nil
}
