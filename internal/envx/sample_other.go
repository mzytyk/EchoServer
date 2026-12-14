//go:build !windows

package envx

// sampleProcessTree 在非 Windows 平台上不做采样，曲线保持为零。
func sampleProcessTree(pid int) (cpuSeconds float64, memMB float32, ok bool) {
	return 0, 0, false
}
