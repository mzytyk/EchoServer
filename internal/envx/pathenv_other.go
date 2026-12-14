//go:build !windows

package envx

// SyncUserPath 在其他平台上暂不修改 PATH，交由用户自行配置 shell 环境。
func SyncUserPath(runtimeRoot string, entries []string) error { return nil }
