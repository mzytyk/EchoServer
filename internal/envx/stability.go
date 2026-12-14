package envx

import (
	"strconv"
	"strings"
)

// Stability 返回某个版本在界面上的维护标记："LTS"、"稳定版"、"安全维护" 等。
func Stability(id, version string) string {
	major, minor, ok := majorMinor(version)
	if !ok {
		return ""
	}
	switch id {
	case "nodejs":
		// Node.js 偶数大版本是 LTS，奇数是 Current（主线）。
		if major >= 4 {
			if major%2 == 0 {
				return "LTS"
			}
			return "主线"
		}
	case "mysql":
		switch {
		case major == 8 && minor == 4:
			return "LTS"
		case major == 8 && minor == 0:
			return "LTS·维护"
		case major >= 9:
			return "创新版"
		}
	case "redis":
		if major >= 7 && (major > 7 || minor >= 2) {
			return "稳定版"
		}
	case "nginx":
		// nginx 偶数小版本是 stable，奇数是 mainline。
		if minor%2 == 0 {
			return "稳定版"
		}
		return "主线"
	case "php":
		switch {
		case major == 8 && minor >= 3:
			return "稳定版"
		case major == 8 && minor >= 1:
			return "安全维护"
		}
	case "python":
		switch {
		case major == 3 && minor >= 13:
			return "稳定版"
		case major == 3 && minor >= 10:
			return "安全维护"
		}
	case "go":
		// Go 的每个正式版本都是稳定版，没有单独的 LTS 概念。
		if major == 1 {
			return "稳定版"
		}
	}
	return ""
}

// majorMinor 解析 "8.3.14" / "v22.12.0" 这类版本号的前两段。
func majorMinor(version string) (int, int, bool) {
	v := strings.TrimPrefix(strings.TrimSpace(version), "v")
	parts := strings.SplitN(v, ".", 3)
	if len(parts) < 2 {
		return 0, 0, false
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, false
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, false
	}
	return major, minor, true
}
