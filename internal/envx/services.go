package envx

import (
	"path/filepath"
	"strconv"
	"strings"
)

// Kind 区分服务的运行方式。
type Kind int

const (
	// KindServer 是需要常驻进程的服务（PHP-CGI、MySQL、Redis、Nginx）。
	KindServer Kind = iota
	// KindRuntime 是只提供命令行工具的运行时（Node.js、Go、Python）。
	KindRuntime
)

// Service 描述一个被 EchoServer 管理的软件。
type Service struct {
	ID          string
	Name        string
	Kind        Kind
	DefaultPort int
	// BinDir 是相对版本目录的可执行文件目录，MySQL 为 bin，其余为空。
	BinDir string
	// ExeName 是启动或检测用的可执行文件名。
	ExeName string
}

// Launch 是拼装命令行参数所需的上下文。
type Launch struct {
	InstallDir string
	ConfigDir  string
	DataDir    string
	Port       int
}

// Services 返回全部受管服务。
func Services() []Service {
	return []Service{
		{ID: "php", Name: "PHP", Kind: KindServer, DefaultPort: 9000, ExeName: "php-cgi.exe"},
		{ID: "mysql", Name: "MySQL", Kind: KindServer, DefaultPort: 3306, BinDir: "bin", ExeName: "mysqld.exe"},
		{ID: "redis", Name: "Redis", Kind: KindServer, DefaultPort: 6379, ExeName: "redis-server.exe"},
		{ID: "nodejs", Name: "Node.js", Kind: KindRuntime, ExeName: "node.exe"},
		{ID: "go", Name: "Go", Kind: KindRuntime, BinDir: "bin", ExeName: "go.exe"},
		{ID: "python", Name: "Python", Kind: KindRuntime, ExeName: "python.exe"},
		{ID: "nginx", Name: "Nginx", Kind: KindServer, DefaultPort: 80, ExeName: "nginx.exe"},
	}
}

// LookupService 按 ID 查找服务。
func LookupService(id string) (Service, bool) {
	for _, s := range Services() {
		if s.ID == id {
			return s, true
		}
	}
	return Service{}, false
}

// Binary 返回某个版本的可执行文件完整路径。
func (s Service) Binary(installDir string) string {
	p := installDir
	if s.BinDir != "" {
		p = filepath.Join(p, s.BinDir)
	}
	return filepath.Join(p, s.ExeName)
}

// Command 返回启动服务的可执行文件与参数。
func (s Service) Command(l Launch) (exe string, args []string) {
	exe = s.Binary(l.InstallDir)
	cfg := func(name string) string { return filepath.ToSlash(filepath.Join(l.ConfigDir, name)) }

	switch s.ID {
	case "php":
		// php-cgi 以 FastCGI 方式监听，交给 Nginx 转发。
		return exe, []string{"-c", cfg("php.ini"), "-b", "127.0.0.1:" + strconv.Itoa(l.Port)}
	case "mysql":
		// --console 让错误输出到标准输出，方便写进日志。
		return exe, []string{"--defaults-file=" + cfg("my.ini"), "--console"}
	case "redis":
		return exe, []string{cfg("redis.conf")}
	case "nginx":
		// -p 指定 prefix，-c 指定配置文件；两者都用绝对路径。
		return exe, []string{"-p", filepath.ToSlash(l.InstallDir) + "/", "-c", cfg("nginx.conf")}
	}
	return exe, nil
}

// StopCommand 返回平稳停止服务的命令，没有时返回空。
func (s Service) StopCommand(l Launch) (exe string, args []string) {
	if s.ID != "nginx" {
		return "", nil
	}
	exe = s.Binary(l.InstallDir)
	return exe, []string{"-p", filepath.ToSlash(l.InstallDir) + "/", "-c", filepath.ToSlash(filepath.Join(l.ConfigDir, "nginx.conf")), "-s", "stop"}
}

// ConfigFiles 返回该服务需要维护的配置文件（相对配置目录）。
func (s Service) ConfigFiles() []string {
	switch s.ID {
	case "php":
		return []string{"php.ini"}
	case "mysql":
		return []string{"my.ini"}
	case "redis":
		return []string{"redis.conf"}
	case "nginx":
		return []string{"nginx.conf"}
	}
	return nil
}

// trimVersion 把 "v22.12.0" 归一化为 "22.12.0"，便于比较和展示。
func trimVersion(v string) string { return strings.TrimPrefix(v, "v") }
