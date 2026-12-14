//go:build windows

package envx

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// SyncUserPath 把 EchoServer 的目录写进用户级 PATH。
func SyncUserPath(runtimeRoot string, entries []string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("打开用户环境变量失败：%w", err)
	}
	defer key.Close()

	orig, typ, err := key.GetStringValue("Path")
	if err != nil && err != registry.ErrNotExist {
		return err
	}
	if err == registry.ErrNotExist {
		typ = registry.SZ
	}

	parts := strings.Split(orig, ";")
	kept := make([]string, 0, len(parts)+len(entries))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || withinDir(p, runtimeRoot) {
			continue
		}
		kept = append(kept, p)
	}
	for _, e := range entries {
		if !containsFold(kept, e) {
			kept = append(kept, e)
		}
	}
	updated := strings.Join(kept, ";")
	if updated == orig {
		return nil
	}

	if typ == registry.EXPAND_SZ {
		err = key.SetExpandStringValue("Path", updated)
	} else {
		err = key.SetStringValue("Path", updated)
	}
	if err != nil {
		return fmt.Errorf("写入用户 PATH 失败：%w", err)
	}
	broadcastEnvChange()
	return nil
}

// withinDir 判断 path 是否位于 dir 之内（大小写不敏感）。
func withinDir(path, dir string) bool {
	p := strings.ToLower(filepath.Clean(path))
	d := strings.ToLower(filepath.Clean(dir))
	return p == d || strings.HasPrefix(p, d+string(os.PathSeparator))
}

func containsFold(list []string, want string) bool {
	for _, s := range list {
		if strings.EqualFold(s, want) {
			return true
		}
	}
	return false
}

// broadcastEnvChange 通知资源管理器环境变量已更新，新开的终端会读到新值。
func broadcastEnvChange() {
	const (
		hwndBroadcast   = 0xffff
		wmSettingChange = 0x001a
		smtoAbortIfHung = 0x0002
	)
	user32 := windows.NewLazySystemDLL("user32.dll")
	proc := user32.NewProc("SendMessageTimeoutW")
	name, _ := windows.UTF16PtrFromString("Environment")
	var result uintptr
	proc.Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(name)), smtoAbortIfHung, 3000, uintptr(unsafe.Pointer(&result)))
}
