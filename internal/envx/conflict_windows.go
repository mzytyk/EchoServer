//go:build windows

package envx

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

type portOwner struct {
	PID  int
	Name string
	Path string
}

type systemService struct {
	Name        string
	DisplayName string
	State       uint32
	PID         uint32
}

func isAddrInUse(err error) bool {
	return errors.Is(err, windows.WSAEADDRINUSE)
}

func portConflictMessage(svc Service, port int) string {
	owners := portOwners(port)
	services := systemServices()

	var b strings.Builder
	fmt.Fprintf(&b, "端口 %d 已被其他程序占用。", port)

	shown := map[string]bool{}
	if len(owners) == 0 {
		b.WriteString("\n暂时无法读取占用进程，可能被系统保留，或需要管理员权限。")
	}
	for i, owner := range owners {
		if i >= 3 {
			fmt.Fprintf(&b, "\n另有 %d 个进程占用该端口。", len(owners)-i)
			break
		}
		fmt.Fprintf(&b, "\n占用进程：%s（PID %d）", owner.Name, owner.PID)
		if owner.Path != "" {
			fmt.Fprintf(&b, "\n程序路径：%s", owner.Path)
		}
		if svcNames := servicesForPID(services, uint32(owner.PID)); len(svcNames) > 0 {
			for _, name := range svcNames {
				shown[name] = true
			}
			fmt.Fprintf(&b, "\n系统服务：%s", strings.Join(svcNames, "、"))
		}
		if product := productFromPath(owner.Path); product != "" {
			fmt.Fprintf(&b, "\n占用者看起来来自 %s，是其自带的 %s。", product, svc.Name)
		}
	}

	related := relatedSystemServices(svc.ID, services)
	var extra []string
	for _, s := range related {
		if shown[s.label] {
			continue
		}
		extra = append(extra, s.label)
	}
	if len(extra) > 0 {
		if len(extra) > 4 {
			extra = append(extra[:4], "…")
		}
		fmt.Fprintf(&b, "\n系统里还检测到相关服务：%s。", strings.Join(extra, "、"))
	} else if len(related) == 0 {
		fmt.Fprintf(&b, "\n系统服务：没有发现与 %s 相关的 Windows 服务。", svc.Name)
	}

	if len(owners) > 0 && len(related) == 0 && productFromPath(owners[0].Path) == "" {
		switch svc.ID {
		case "mysql":
			b.WriteString("\n这类进程通常来自另一个 MySQL 安装（FlyEnv、XAMPP、Laragon 或 phpStudy）。")
		case "redis":
			b.WriteString("\n这类进程通常来自另一个 Redis 安装或系统缓存服务。")
		case "nginx":
			b.WriteString("\n这类进程通常来自另一个 Nginx 安装（FlyEnv、Laragon 或 XAMPP）。")
		case "php":
			b.WriteString("\n这类进程通常来自另一个 PHP 安装的 php-cgi。")
		}
	}

	b.WriteString("\n请先停止占用端口的程序或系统服务，或在“设置”里给 EchoServer 换一个端口。")
	return b.String()
}

// portOwners 用系统自带的 netstat 读取监听该端口的 PID，再补上进程名和路径。
func portOwners(port int) []portOwner {
	cmd := exec.Command("netstat.exe", "-ano")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	seen := map[int]bool{}
	var owners []portOwner
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.EqualFold(fields[0], "TCP") ||
			!strings.EqualFold(fields[3], "LISTENING") {
			continue
		}
		idx := strings.LastIndex(fields[1], ":")
		if idx < 0 {
			continue
		}
		p, err := strconv.Atoi(fields[1][idx+1:])
		if err != nil || p != port {
			continue
		}
		pid, err := strconv.Atoi(fields[4])
		if err != nil || pid <= 0 || seen[pid] {
			continue
		}
		seen[pid] = true
		name, path := processInfo(pid)
		owners = append(owners, portOwner{PID: pid, Name: name, Path: path})
	}
	return owners
}

func processInfo(pid int) (string, string) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return "PID " + strconv.Itoa(pid), ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return "PID " + strconv.Itoa(pid), ""
	}
	path := windows.UTF16ToString(buf[:size])
	name := filepath.Base(path)
	if name == "" {
		name = "PID " + strconv.Itoa(pid)
	}
	return name, path
}

func systemServices() []systemService {
	mgr, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_ENUMERATE_SERVICE)
	if err != nil {
		return nil
	}
	defer windows.CloseServiceHandle(mgr)

	var bytesNeeded, returned uint32
	var buf []byte
	for {
		var p *byte
		if len(buf) > 0 {
			p = &buf[0]
		}
		err = windows.EnumServicesStatusEx(mgr, windows.SC_ENUM_PROCESS_INFO,
			windows.SERVICE_WIN32, windows.SERVICE_STATE_ALL,
			p, uint32(len(buf)), &bytesNeeded, &returned, nil, nil)
		if err == nil {
			break
		}
		if err != syscall.ERROR_MORE_DATA || bytesNeeded <= uint32(len(buf)) {
			return nil
		}
		buf = make([]byte, bytesNeeded)
	}
	if returned == 0 {
		return nil
	}
	entries := unsafe.Slice((*windows.ENUM_SERVICE_STATUS_PROCESS)(unsafe.Pointer(&buf[0])), int(returned))
	out := make([]systemService, 0, len(entries))
	for _, entry := range entries {
		name := windows.UTF16PtrToString(entry.ServiceName)
		display := windows.UTF16PtrToString(entry.DisplayName)
		if display == "" {
			display = name
		}
		out = append(out, systemService{
			Name:        name,
			DisplayName: display,
			State:       entry.ServiceStatusProcess.CurrentState,
			PID:         entry.ServiceStatusProcess.ProcessId,
		})
	}
	return out
}

func servicesForPID(services []systemService, pid uint32) []string {
	if pid == 0 {
		return nil
	}
	var out []string
	for _, s := range services {
		if s.PID != pid {
			continue
		}
		out = append(out, s.DisplayName+"（"+serviceStateLabel(s.State)+"）")
		if len(out) >= 3 {
			break
		}
	}
	return out
}

type labeledService struct {
	label string
}

func relatedSystemServices(id string, services []systemService) []labeledService {
	var keys []string
	switch id {
	case "mysql":
		keys = []string{"mysql", "mariadb"}
	case "redis":
		keys = []string{"redis"}
	case "nginx":
		keys = []string{"nginx"}
	case "php":
		keys = []string{"php"}
	default:
		return nil
	}
	var out []labeledService
	for _, s := range services {
		text := strings.ToLower(s.Name + " " + s.DisplayName)
		match := false
		for _, key := range keys {
			if strings.Contains(text, key) {
				match = true
				break
			}
		}
		if !match {
			continue
		}
		label := s.DisplayName + "（" + serviceStateLabel(s.State) + "）"
		out = append(out, labeledService{label: label})
	}
	return out
}

func serviceStateLabel(state uint32) string {
	switch state {
	case windows.SERVICE_STOPPED:
		return "已停止"
	case windows.SERVICE_START_PENDING:
		return "正在启动"
	case windows.SERVICE_STOP_PENDING:
		return "正在停止"
	case windows.SERVICE_RUNNING:
		return "正在运行"
	case windows.SERVICE_CONTINUE_PENDING:
		return "正在恢复"
	case windows.SERVICE_PAUSE_PENDING:
		return "正在暂停"
	case windows.SERVICE_PAUSED:
		return "已暂停"
	}
	return "状态未知"
}

func productFromPath(path string) string {
	lower := strings.ToLower(path)
	switch {
	case strings.Contains(lower, "phpwebstudy"), strings.Contains(lower, "flyenv"):
		return "FlyEnv（PhpWebStudy）"
	case strings.Contains(lower, "laragon"):
		return "Laragon"
	case strings.Contains(lower, "xampp"):
		return "XAMPP"
	case strings.Contains(lower, "wamp"):
		return "WampServer"
	case strings.Contains(lower, "phpstudy"):
		return "phpStudy"
	}
	return ""
}
