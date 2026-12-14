package envx

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// configContext 是配置模板的占位符，路径统一用正斜杠。
type configContext struct {
	Dir     string // 版本安装目录
	Data    string // 服务数据目录
	Logs    string // 日志目录
	WWW     string // 站点根目录
	Sites   string // Nginx 虚拟主机配置目录
	Port    int
	PHPPort int
}

// renderConfig 生成某个服务的默认配置文件内容。
func renderConfig(service string, c configContext) string {
	repl := strings.NewReplacer(
		"{{DIR}}", filepath.ToSlash(c.Dir),
		"{{DATA}}", filepath.ToSlash(c.Data),
		"{{LOGS}}", filepath.ToSlash(c.Logs),
		"{{WWW}}", filepath.ToSlash(c.WWW),
		"{{SITES}}", filepath.ToSlash(c.Sites),
		"{{PORT}}", strconv.Itoa(c.Port),
		"{{PHP_PORT}}", strconv.Itoa(c.PHPPort),
	)
	switch service {
	case "php":
		return repl.Replace(phpINI)
	case "mysql":
		return repl.Replace(mysqlINI)
	case "redis":
		return repl.Replace(redisConf)
	case "nginx":
		return repl.Replace(nginxConf)
	}
	return ""
}

const phpINI = `; EchoServer 生成的 PHP 配置，切换版本时会使用各自目录下的副本
[PHP]
extension_dir = "{{DIR}}/ext"
extension=curl
extension=fileinfo
extension=gd
extension=intl
extension=mbstring
extension=exif
extension=mysqli
extension=openssl
extension=pdo_mysql
extension=pdo_sqlite
extension=sqlite3
extension=sodium
extension=zip
zend_extension="{{DIR}}/ext/php_opcache.dll"

date.timezone = Asia/Shanghai
memory_limit = 512M
upload_max_filesize = 128M
post_max_size = 128M
max_execution_time = 120
max_input_time = 60
max_input_vars = 5000
display_errors = On
log_errors = On
error_reporting = E_ALL
cgi.fix_pathinfo = 1
cgi.force_redirect = 0
upload_tmp_dir = "{{DATA}}/tmp"
sys_temp_dir = "{{DATA}}/tmp"
realpath_cache_size = 4096K
realpath_cache_ttl = 120

[Session]
session.save_path = "{{DATA}}/sessions"
session.gc_maxlifetime = 1440

[opcache]
opcache.enable = 1
opcache.enable_cli = 0
opcache.memory_consumption = 128
opcache.interned_strings_buffer = 8
opcache.max_accelerated_files = 10000
opcache.validate_timestamps = 1
opcache.revalidate_freq = 0
`

const mysqlINI = `# EchoServer 生成的 MySQL 配置
[mysqld]
basedir = {{DIR}}
datadir = {{DATA}}
port = {{PORT}}
bind-address = 127.0.0.1
character-set-server = utf8mb4
collation-server = utf8mb4_unicode_ci
default-storage-engine = INNODB
sql-mode = NO_ENGINE_SUBSTITUTION
max_connections = 200
max_allowed_packet = 64M
innodb_buffer_pool_size = 128M
mysqlx = 0
log-error = {{LOGS}}/mysql-error.log
pid-file = {{DATA}}/mysql.pid
slow_query_log = 1
slow_query_log_file = {{LOGS}}/mysql-slow.log
long_query_time = 2

[client]
port = {{PORT}}
default-character-set = utf8mb4
`

const redisConf = `# EchoServer 生成的 Redis 配置
bind 127.0.0.1
port {{PORT}}
dir {{DATA}}
dbfilename dump.rdb
save 900 1
appendonly no
loglevel notice
`

const nginxConf = `# EchoServer 生成的 Nginx 配置
worker_processes 1;
error_log {{LOGS}}/nginx-error.log warn;
pid {{DATA}}/nginx.pid;

events {
    worker_connections 1024;
}

http {
    include {{DIR}}/conf/mime.types;
    default_type application/octet-stream;
    sendfile on;
    keepalive_timeout 65;
    client_max_body_size 64m;

    # 界面「站点」里新建的虚拟主机，配置在 server/nginx
    include "{{SITES}}/*.conf";

    server {
        listen {{PORT}};
        server_name localhost;
        root {{WWW}};
        index index.php index.html;

        location / {
            try_files $uri $uri/ /index.php?$query_string;
        }

        # 交给 PHP-CGI（FastCGI）处理
        location ~ \.php$ {
            fastcgi_pass 127.0.0.1:{{PHP_PORT}};
            fastcgi_index index.php;
            fastcgi_param SCRIPT_FILENAME $document_root$fastcgi_script_name;
            include {{DIR}}/conf/fastcgi_params;
        }
    }
}
`

const demoIndexPHP = `<?php
// EchoServer 默认站点，可自行替换为项目代码
echo "<h1>EchoServer 已就绪</h1>";
echo "<p>PHP 版本：" . PHP_VERSION . "</p>";
echo "<p>Nginx 端口：" . ($_SERVER['SERVER_PORT'] ?? '-') . "</p>";
phpinfo();
`

// ensureConfig 在配置缺失时写入默认配置，已有配置永不覆盖。
func (e *Engine) ensureConfig(svc Service, version string) error {
	dir := e.L.ConfigDir(svc.ID, version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	ctx := e.configContext(svc.ID, version)
	for _, name := range svc.ConfigFiles() {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			continue
		}
		if err := os.WriteFile(path, []byte(renderConfig(svc.ID, ctx)), 0o644); err != nil {
			return err
		}
	}
	// PHP 需要可写的 session 与上传临时目录。
	if svc.ID == "php" {
		for _, name := range []string{"sessions", "tmp"} {
			_ = os.MkdirAll(filepath.Join(e.L.DataDir("php"), name), 0o755)
		}
	}
	return nil
}

// configContext 按当前设置拼出占位符取值。
func (e *Engine) configContext(service, version string) configContext {
	return configContext{
		Dir:     e.L.InstallDir(service, version),
		Data:    e.L.DataDir(service),
		Logs:    e.L.LogDir(),
		WWW:     e.L.WebDir(),
		Sites:   e.L.VhostDir(),
		Port:    e.Port(service),
		PHPPort: e.Port("php"),
	}
}

// EnsureWebRoot 创建默认站点目录与示例首页。
func (e *Engine) EnsureWebRoot() error {
	www := e.L.WebDir()
	if err := os.MkdirAll(www, 0o755); err != nil {
		return err
	}
	index := filepath.Join(www, "index.php")
	if _, err := os.Stat(index); err == nil {
		return nil
	}
	if err := os.WriteFile(index, []byte(demoIndexPHP), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(www, "index.html"), []byte("<!doctype html><meta charset=\"utf-8\"><title>EchoServer</title><h1>EchoServer 已就绪</h1>"), 0o644)
}
