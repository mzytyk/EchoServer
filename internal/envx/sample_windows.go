//go:build windows

package envx

import (
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 用 kernel32 和 psapi 读取进程的 CPU 时间与工作集内存。
var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	psapi                  = syscall.NewLazyDLL("psapi.dll")
	procOpenProcess        = kernel32.NewProc("OpenProcess")
	procGetProcessTimes    = kernel32.NewProc("GetProcessTimes")
	procCloseHandle        = kernel32.NewProc("CloseHandle")
	procGetProcessMemory   = psapi.NewProc("GetProcessMemoryInfo")
	processQueryLimitedInf = uintptr(0x1000)
)

type winFiletime struct {
	Low  uint32
	High uint32
}

func (f winFiletime) ticks() float64 {
	return float64(uint64(f.High)<<32|uint64(f.Low)) / 1e7 // 100ns → 秒
}

type processMemoryCounters struct {
	CB                    uint32
	PageFaultCount        uint32
	PeakWorkingSetSize    uintptr
	WorkingSetSize        uintptr
	QuotaPeakPagedPool    uintptr
	QuotaPagedPool        uintptr
	QuotaPeakNonPagedPool uintptr
	QuotaNonPagedPool     uintptr
	PagefileUsage         uintptr
	PeakPagefileUsage     uintptr
}

// sampleProcessTree 返回进程本身及全部后代的累计 CPU 秒数和工作集。
func sampleProcessTree(root int) (cpuSeconds float64, memMB float32, ok bool) {
	children, names := processTable()
	rootName := names[uint32(root)]
	seen := map[uint32]bool{}
	queue := []uint32{uint32(root)}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		if seen[pid] {
			continue
		}
		seen[pid] = true
		for _, child := range children[pid] {
			// 只累计与根进程同名的子进程，跳过控制台宿主等辅助进程。
			if rootName != "" && !strings.EqualFold(names[child], rootName) {
				continue
			}
			queue = append(queue, child)
		}

		cpu, mem, sampled := sampleSingleProcess(int(pid))
		if !sampled {
			continue
		}
		cpuSeconds += cpu
		memMB += mem
		ok = true
	}
	return cpuSeconds, memMB, ok
}

func processTable() (children map[uint32][]uint32, names map[uint32]string) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, nil
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snap, &entry); err != nil {
		return nil, nil
	}
	children = map[uint32][]uint32{}
	names = map[uint32]string{}
	for {
		children[entry.ParentProcessID] = append(children[entry.ParentProcessID], entry.ProcessID)
		names[entry.ProcessID] = windows.UTF16ToString(entry.ExeFile[:])
		if err := windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return children, names
}

// sampleSingleProcess 返回单个进程的累计 CPU 秒数和当前工作集（MB）。
func sampleSingleProcess(pid int) (cpuSeconds float64, memMB float32, ok bool) {
	h, _, _ := procOpenProcess.Call(processQueryLimitedInf, 0, uintptr(uint32(pid)))
	if h == 0 {
		return 0, 0, false
	}
	defer procCloseHandle.Call(h)

	var creation, exit, kernel, user winFiletime
	if r, _, _ := procGetProcessTimes.Call(h, uintptr(unsafe.Pointer(&creation)),
		uintptr(unsafe.Pointer(&exit)), uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user))); r == 0 {
		return 0, 0, false
	}

	var pmc processMemoryCounters
	pmc.CB = uint32(unsafe.Sizeof(pmc))
	if r, _, _ := procGetProcessMemory.Call(h, uintptr(unsafe.Pointer(&pmc)),
		unsafe.Sizeof(pmc)); r == 0 {
		return 0, 0, false
	}

	return kernel.ticks() + user.ticks(), float32(pmc.WorkingSetSize) / (1 << 20), true
}
