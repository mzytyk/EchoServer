package envx

import (
	"errors"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"sync"
	"time"
)

// Status 是一个服务的运行状态快照。
type Status struct {
	Running   bool
	PID       int
	Since     time.Time
	Port      int
	Listening bool
	Err       string
}

// Procs 负责启动、停止并跟踪服务进程。
type Procs struct {
	mu   sync.Mutex
	runs map[string]*procRun
	logs *Logs
	last map[string]cpuPoint // 上次采样，用于算 CPU 占用百分比
}

// Sample 是一次运行期采样的结果。
type Sample struct {
	CPU   float32 // 占单核百分比，0~100
	MemMB float32 // 工作集内存
}

type cpuPoint struct {
	secs float64
	at   time.Time
}

type procRun struct {
	cmd      *exec.Cmd
	pid      int
	since    time.Time
	stopping bool
	errMsg   string
	exited   chan struct{}
}

// NewProcs 创建进程管理器。
func NewProcs(logs *Logs) *Procs {
	return &Procs{runs: map[string]*procRun{}, logs: logs, last: map[string]cpuPoint{}}
}

// Sample 读取某个服务进程的 CPU 与内存；未运行时返回 false。
func (p *Procs) Sample(id string) (Sample, bool) {
	p.mu.Lock()
	r, ok := p.runs[id]
	p.mu.Unlock()
	if !ok {
		return Sample{}, false
	}

	secs, mem, ok := sampleProcessTree(r.pid)
	if !ok {
		return Sample{}, false
	}
	now := time.Now()

	p.mu.Lock()
	defer p.mu.Unlock()
	s := Sample{MemMB: mem}
	if prev, seen := p.last[id]; seen {
		if dt := now.Sub(prev.at).Seconds(); dt > 0.2 {
			s.CPU = float32((secs - prev.secs) / dt * 100)
			if s.CPU < 0 {
				s.CPU = 0
			}
			if s.CPU > 100 {
				s.CPU = 100
			}
		}
	}
	p.last[id] = cpuPoint{secs: secs, at: now}
	return s, true
}

// Start 启动一个服务进程，输出实时写入日志。
func (p *Procs) Start(id, exe string, args []string, dir string) error {
	p.mu.Lock()
	if r, ok := p.runs[id]; ok && r != nil {
		p.mu.Unlock()
		return fmt.Errorf("进程已在运行（PID %d）", r.pid)
	}
	p.mu.Unlock()

	cmd := exec.Command(exe, args...)
	cmd.Dir = dir
	hideWindow(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}

	r := &procRun{cmd: cmd, pid: cmd.Process.Pid, since: time.Now(), exited: make(chan struct{})}
	p.mu.Lock()
	p.runs[id] = r
	p.mu.Unlock()

	go scanLines(stdout, func(line string) { p.logs.Add(id, line) })
	go scanLines(stderr, func(line string) { p.logs.Add(id, line) })
	go func() {
		err := cmd.Wait()
		p.mu.Lock()
		if p.runs[id] == r {
			delete(p.runs, id)
			delete(p.last, id)
		}
		if !r.stopping {
			msg := "进程已退出"
			if err != nil {
				msg = "进程异常退出：" + err.Error()
			}
			r.errMsg = msg
			p.logs.Add(id, msg)
		}
		p.mu.Unlock()
		close(r.exited)
	}()
	p.logs.Add(id, "已启动："+exe)
	return nil
}

// Stop 结束服务进程，先请求平稳退出，再强制结束进程树。
func (p *Procs) Stop(id string, graceful *exec.Cmd) error {
	p.mu.Lock()
	r, ok := p.runs[id]
	if ok {
		r.stopping = true
	}
	p.mu.Unlock()
	if !ok {
		return errors.New("服务未在运行")
	}

	if graceful != nil {
		hideWindow(graceful)
		_ = graceful.Run()
	}
	select {
	case <-r.exited:
		p.logs.Add(id, "已停止")
		return nil
	case <-time.After(1500 * time.Millisecond):
	}

	if err := killTree(r.pid); err != nil {
		// 进程可能恰好在超时后、调用 killTree 前自行退出。
		select {
		case <-r.exited:
			p.logs.Add(id, "已停止")
			return nil
		default:
			return err
		}
	}
	select {
	case <-r.exited:
	case <-time.After(5 * time.Second):
		return fmt.Errorf("无法结束进程 %d", r.pid)
	}
	p.logs.Add(id, "已强制停止")
	return nil
}

// Status 返回服务当前的进程状态。
func (p *Procs) Status(id string, port int) Status {
	p.mu.Lock()
	r, ok := p.runs[id]
	var st Status
	if ok {
		st = Status{Running: true, PID: r.pid, Since: r.since, Err: r.errMsg}
	}
	p.mu.Unlock()

	st.Port = port
	if port > 0 {
		st.Listening = PortOpen(port)
	}
	return st
}

// PortOpen 探测本机端口是否可连接。
func PortOpen(port int) bool {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 300*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}
