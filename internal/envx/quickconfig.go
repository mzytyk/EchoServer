package envx

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ConfigValues 读取配置文件里若干键的当前值，用于服务页的快捷设置。
func (e *Engine) ConfigValues(service, version, name string, keys []string) (map[string]string, error) {
	text, err := e.configText(service, version, name)
	if err != nil {
		return nil, err
	}
	wanted := make(map[string]bool, len(keys))
	for _, key := range keys {
		wanted[key] = true
	}
	out := make(map[string]string, len(keys))
	for _, line := range strings.Split(text, "\n") {
		key, value, ok := parseConfigLine(service, line)
		if !ok || !wanted[key] {
			continue
		}
		if service == "redis" && key == "save" && value == `""` {
			value = ""
		}
		if _, seen := out[key]; !seen {
			out[key] = value
		}
	}
	return out, nil
}

// SaveConfigValues 只改写指定键，保留配置文件的注释、顺序和其他内容。
func (e *Engine) SaveConfigValues(service, version, name string, values map[string]string) error {
	text, err := e.configText(service, version, name)
	if err != nil {
		return err
	}
	crlf := strings.Contains(text, "\r\n")
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")

	for key, value := range values {
		value = strings.TrimSpace(value)
		if key == "" || strings.ContainsAny(value, "\r\n") {
			continue
		}
		// Redis 的 save 留空表示关闭 RDB 快照，写入 save ""。
		if value == "" {
			if service == "redis" && key == "save" {
				value = `""`
			} else {
				continue
			}
		}
		found := false
		for i, line := range lines {
			gotKey, _, ok := parseConfigLine(service, line)
			if !ok || gotKey != key {
				continue
			}
			lines[i] = formatConfigLine(service, line, key, value)
			found = true
			break
		}
		if !found {
			lines = insertConfigLine(service, lines, key, value)
		}
	}

	out := strings.Join(lines, "\n")
	if crlf {
		out = strings.ReplaceAll(out, "\n", "\r\n")
	}
	path := filepath.Join(e.L.ConfigDir(service, version), name)
	return os.WriteFile(path, []byte(out), 0o644)
}

func (e *Engine) configText(service, version, name string) (string, error) {
	svc, ok := LookupService(service)
	if !ok {
		return "", fmt.Errorf("未知服务 %s", service)
	}
	if err := e.ensureConfig(svc, version); err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join(e.L.ConfigDir(service, version), name))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// parseConfigLine 解析 MySQL/PHP 的 key = value、Redis 的 key value 与 Nginx 的 key value;。
func parseConfigLine(service, line string) (key, value string, ok bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") ||
		strings.HasPrefix(trimmed, ";") || strings.HasPrefix(trimmed, "[") ||
		strings.ContainsAny(trimmed, "{}") {
		return "", "", false
	}
	switch service {
	case "redis":
		fields := strings.Fields(trimmed)
		if len(fields) < 2 {
			return "", "", false
		}
		return fields[0], strings.Join(fields[1:], " "), true
	case "nginx":
		if !strings.HasSuffix(trimmed, ";") {
			return "", "", false
		}
		fields := strings.Fields(strings.TrimSuffix(trimmed, ";"))
		if len(fields) < 2 {
			return "", "", false
		}
		return fields[0], strings.Join(fields[1:], " "), true
	default:
		idx := strings.Index(trimmed, "=")
		if idx <= 0 {
			return "", "", false
		}
		return strings.TrimSpace(trimmed[:idx]), strings.TrimSpace(trimmed[idx+1:]), true
	}
}

func formatConfigLine(service, original, key, value string) string {
	indent := original[:len(original)-len(strings.TrimLeft(original, " \t"))]
	switch service {
	case "redis":
		return indent + key + " " + value
	case "nginx":
		return indent + key + " " + value + ";"
	default:
		return indent + key + " = " + value
	}
}

func insertConfigLine(service string, lines []string, key, value string) []string {
	newLine := formatConfigLine(service, "", key, value)
	section := ""
	switch service {
	case "mysql":
		section = "[mysqld]"
	case "php":
		if strings.HasPrefix(key, "opcache.") {
			section = "[opcache]"
		} else {
			section = "[PHP]"
		}
	}
	if section != "" {
		if updated, ok := insertAfterHeader(lines, section, newLine); ok {
			return updated
		}
	}
	if service == "nginx" {
		block := ""
		switch key {
		case "worker_processes":
		case "worker_connections":
			block = "events {"
		default:
			block = "http {"
		}
		if block != "" {
			if updated, ok := insertAfterHeader(lines, block, "    "+newLine); ok {
				return updated
			}
		}
	}
	// 找不到所属块时只追加到文件末尾，不擅自改其他块。
	return append(lines, newLine)
}

func insertAfterHeader(lines []string, header, newLine string) ([]string, bool) {
	for i, line := range lines {
		if strings.TrimSpace(line) != header {
			continue
		}
		lines = append(lines, "")
		copy(lines[i+2:], lines[i+1:])
		lines[i+1] = newLine
		return lines, true
	}
	return lines, false
}
