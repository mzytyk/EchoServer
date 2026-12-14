package envx

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// hostsFile 是系统 hosts 文件路径；测试里可以替换成临时文件。
var hostsFile = defaultHostsFile()

func defaultHostsFile() string {
	if runtime.GOOS == "windows" {
		root := os.Getenv("SystemRoot")
		if root == "" {
			root = `C:\Windows`
		}
		return filepath.Join(root, "System32", "drivers", "etc", "hosts")
	}
	return "/etc/hosts"
}

// HostsPath 返回当前使用的 hosts 文件路径。
func HostsPath() string { return hostsFile }

// ReadHosts 读取 hosts 文件的全部文本。
func ReadHosts() (string, error) {
	data, err := os.ReadFile(hostsFile)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// SaveHosts 先写临时文件再原子替换；替换前尽力保留一份 .echoserver.bak。
func SaveHosts(text string) error {
	dir := filepath.Dir(hostsFile)
	// 备份失败不阻塞保存：目录可能同样不可写，真正的问题会在替换时暴露。
	if old, err := os.ReadFile(hostsFile); err == nil {
		_ = os.WriteFile(hostsFile+".echoserver.bak", old, 0o644)
	}

	tmp, err := os.CreateTemp(dir, ".echoserver-hosts-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)

	if _, err := tmp.WriteString(text); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, 0o644); err != nil {
		return err
	}
	if err := os.Rename(name, hostsFile); err != nil {
		return fmt.Errorf("替换 hosts 失败：%w", err)
	}
	return nil
}

// SaveHostsElevated 通过 UAC 提权写入 hosts，仅在直接保存因权限失败时调用。
func SaveHostsElevated(text string) error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("当前系统不支持自动提权")
	}
	tmp, err := os.CreateTemp("", "echoserver-hosts-*.txt")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(text); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	script := filepath.Join(os.TempDir(), fmt.Sprintf("echoserver-hosts-%d.ps1", os.Getpid()))
	defer os.Remove(script)
	body := fmt.Sprintf("Copy-Item -LiteralPath '%s' -Destination '%s.echoserver.bak' -Force -ErrorAction SilentlyContinue\r\nCopy-Item -LiteralPath '%s' -Destination '%s' -Force\r\n",
		psQuote(hostsFile), psQuote(hostsFile), psQuote(tmpName), psQuote(hostsFile))
	// 带 BOM，确保 Windows PowerShell 5.1 也能正确读取中文路径。
	if err := os.WriteFile(script, []byte("\ufeff"+body), 0o600); err != nil {
		return err
	}

	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		fmt.Sprintf("Start-Process -FilePath 'powershell.exe' -Verb RunAs -Wait -WindowStyle Hidden -ArgumentList '-NoProfile','-ExecutionPolicy','Bypass','-File','%s'",
			psQuote(script)))
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("管理员写入失败：%s", msg)
	}
	got, err := os.ReadFile(hostsFile)
	if err != nil {
		return err
	}
	if string(got) != text {
		return fmt.Errorf("管理员写入后校验不一致")
	}
	return nil
}

// psQuote 把路径转成 PowerShell 单引号字符串。
func psQuote(s string) string { return strings.ReplaceAll(s, "'", "''") }
