//go:build !windows

package envx

import (
	"os"
	"os/exec"
)

// hideWindow 在其他平台上不需要处理控制台窗口。
func hideWindow(cmd *exec.Cmd) {}

// killTree 在其他平台上按 PID 结束进程。
func killTree(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Kill()
}

// makeDirLink 用符号链接实现版本切换。
func makeDirLink(link, target string) error {
	return os.Symlink(target, link)
}

// removeDirLink 删除符号链接。
func removeDirLink(link string) error {
	if _, err := os.Lstat(link); err != nil {
		return nil
	}
	return os.Remove(link)
}
