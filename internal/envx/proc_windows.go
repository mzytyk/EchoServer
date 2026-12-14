//go:build windows

package envx

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// createNoWindow 让子进程不弹出控制台窗口。
const createNoWindow = 0x08000000

// hideWindow 隐藏控制台窗口，服务的输出通过管道进入日志。
func hideWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}

// killTree 结束进程及其子进程（MySQL、Nginx 都会有子进程）。
func killTree(pid int) error {
	cmd := exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F")
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("结束进程失败：%s", strings.TrimSpace(string(out)))
	}
	return nil
}

// makeDirLink 用目录联接（junction）指向目标版本。
func makeDirLink(link, target string) error {
	cmd := exec.Command("cmd", "/c", "mklink", "/J", link, target)
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v：%s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// removeDirLink 只删除目录联接本身，绝不递归删除目标目录。
func removeDirLink(link string) error {
	if _, err := os.Lstat(link); err != nil {
		return nil
	}
	cmd := exec.Command("cmd", "/c", "rmdir", link)
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("移除目录联接失败：%s", strings.TrimSpace(string(out)))
	}
	return nil
}
