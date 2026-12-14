package envx

import (
	"fmt"
	"net"
)

// PortConflictError 表示端口已被占用，界面据此展示占用进程。
type PortConflictError struct {
	Port    int
	Message string
}

func (e *PortConflictError) Error() string { return e.Message }

// checkServiceConflict 在启动前检查端口。
func checkServiceConflict(svc Service, port int) error {
	if port <= 0 {
		return nil
	}
	if portIsFree(port) {
		return nil
	}
	return &PortConflictError{Port: port, Message: portConflictMessage(svc, port)}
}

func portIsFree(port int) bool {
	// 分别检查 0.0.0.0、127.0.0.1 和 [::]，避免漏掉只绑在其中一个地址上的占用。
	attempts := []struct {
		network string
		address string
	}{
		{"tcp4", fmt.Sprintf("0.0.0.0:%d", port)},
		{"tcp4", fmt.Sprintf("127.0.0.1:%d", port)},
		{"tcp6", fmt.Sprintf("[::]:%d", port)},
	}
	for _, attempt := range attempts {
		ln, err := net.Listen(attempt.network, attempt.address)
		if err != nil {
			if isAddrInUse(err) {
				return false
			}
			// 系统没有启用 IPv6 等情况不代表端口被占用，继续检查其他地址。
			continue
		}
		if err := ln.Close(); err != nil {
			return false
		}
	}
	return true
}
