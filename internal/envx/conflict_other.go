//go:build !windows

package envx

import (
	"errors"
	"fmt"
	"syscall"
)

func isAddrInUse(err error) bool {
	return errors.Is(err, syscall.EADDRINUSE)
}

func portConflictMessage(svc Service, port int) string {
	return fmt.Sprintf("端口 %d 已被其他程序占用。请先停止占用它的程序，或在“设置”里给 EchoServer 换一个端口。", port)
}
