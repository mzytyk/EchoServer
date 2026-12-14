package envx

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Logs 在内存里保留每个服务最近的输出，并追加到日志文件。
type Logs struct {
	mu     sync.Mutex
	lines  map[string][]string
	limit  int
	pathFn func(service string) string
}

// NewLogs 创建日志缓冲，每个服务保留 limit 行。
func NewLogs(limit int) *Logs {
	return &Logs{
		lines:  map[string][]string{},
		limit:  limit,
		pathFn: func(service string) string { return service + ".log" },
	}
}

// SetLogPath 指定日志文件路径的生成方式。
func (l *Logs) SetLogPath(fn func(service string) string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if fn != nil {
		l.pathFn = fn
	}
}

// Add 追加一行日志。
func (l *Logs) Add(service, line string) {
	if strings.TrimSpace(line) == "" {
		return
	}
	now := time.Now()
	stamped := now.Format("15:04:05") + "  " + line

	l.mu.Lock()
	buf := append(l.lines[service], stamped)
	if len(buf) > l.limit {
		buf = append([]string(nil), buf[len(buf)-l.limit:]...)
	}
	l.lines[service] = buf
	pathFn := l.pathFn
	l.mu.Unlock()

	if pathFn == nil {
		return
	}
	path := pathFn(service)
	if dir := filepath.Dir(path); dir != "." {
		_ = os.MkdirAll(dir, 0o755)
	}
	if f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintf(f, "%s  %s\n", now.Format("2006-01-02 15:04:05"), line)
		f.Close()
	}
}

// Snapshot 返回某个服务的日志副本。
func (l *Logs) Snapshot(service string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.lines[service]...)
}

// Clear 清空内存中的日志（文件保留，便于事后排查）。
func (l *Logs) Clear(service string) {
	l.mu.Lock()
	delete(l.lines, service)
	l.mu.Unlock()
}
