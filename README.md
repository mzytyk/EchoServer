# EchoServer

![EchoServer 概览](docs/preview.png)

使用 Go 和 [VivaUI](https://github.com/vivaui/viva) 开发的 Windows 本地集成环境管理器。原生窗口，管理 **PHP、MySQL、Redis、Nginx**，以及 **Node.js、Go、Python**：在线查版本、安装、切换、启停、改配置、看日志、建本地站点。

仓库：https://github.com/mzytyk/EchoServer

## 功能

### 概览

顶部四格统计：运行中、站点、CPU、内存。下方每个服务一张卡片，显示该服务自己的 CPU 和内存趋势。
CPU 固定 0–100%，内存以 128MB 为基准自动扩展。数据每 2 秒采样一次，保留约 3 分钟。

### 版本

每个服务有独立的版本页：已安装版本可切换、改配置、卸载；右侧按需拉取可安装列表。
版本标记（LTS / 稳定版 / 安全维护 / 主线）显示在版本号下方。
下载优先走 GitHub 镜像，Node.js 官方包失败时回退 npmmirror。

### 状态与设置

常驻服务显示运行状态、启动时间、运行时长、PID、端口、CPU、内存和当前版本。
Node.js、Go、Python 显示版本、可执行文件和 PATH 是否就绪。状态每 2 秒刷新。

MySQL、Redis、Nginx、PHP 的设置页提供预设方案和常用参数。选择方案会填好推荐值，也可以逐项修改。
保存只改对应的键，配置文件里的注释和其他内容保留。正在运行的服务可以保存并重启。日志放在最后。

### 站点

一个域名对应一个 Nginx `server` 块，写入 `server/nginx/<域名>.conf`。

- **网站目录**：项目代码所在目录，留空时为 `www/<域名>`。
- **运行目录**：相对网站目录的子目录，默认 `public`；填 `.` 表示网站目录本身。
- **Rewrite**：写进 `server` 块，用于 ThinkPHP 等需要自定义重写的项目。

Nginx 的文档根是「网站目录 / 运行目录」。

### 配置、日志与 HOST

每个版本使用自己安装目录里的配置文件，切换版本互不覆盖。配置可直接编辑、保存、重载。
运行日志写入 `logs/<服务>.log`，可在服务页查看。
HOST 页编辑系统 hosts，保存前留 `.echoserver.bak` 备份。写系统 hosts 需要管理员身份。

### PATH

每个服务单独决定是否写入当前用户 PATH，只加入 `env/<服务>` 和它的 `bin` 目录。

## 安装

从 Releases 下载 `EchoServer-<版本>-windows-amd64-setup.exe`。
卸载只删除程序，不删除用户数据。

安装包没有代码签名，首次运行会看到 SmartScreen 提示。

## 快速开始

1. 打开 **PHP**，安装一个版本。第一个安装的版本会成为当前版本。
2. 打开 **MySQL**，安装并启动。首次启动会初始化数据目录，`root` 密码为空。
   **Redis** 安装并启动后默认无密码，只监听 `127.0.0.1`。
3. 打开 **Nginx**，安装并启动。默认监听 `80`，默认站点在 `www/`。
4. 打开 **站点**，新建域名，选择 PHP 版本，填写网站目录和运行目录。
5. 在 **HOST** 里把域名指向 `127.0.0.1`，用浏览器访问。

如果 `3306`、`9000` 或 `80` 已被占用，启动前会提示占用进程和路径。先停掉占用的程序，或在 **设置** 里改端口。

## 从源码运行

需要 Go 1.27.3 或更新版本，Windows 10 / 11 x64。打安装包时还需要 NSIS。

```powershell
go run .
```

`viva` 命令随 `go.mod` 固定版本，通过 `go tool viva` 调用，无需单独安装：

```powershell
go tool viva dev .            # 热重载运行
go tool viva vet ./...        # 检查页面写法
go generate ./...             # 修改 internal\appui\icons\svg 后重新生成图标
```

打安装包：

```powershell
winget install -e --id NSIS.NSIS
go tool viva package --target windows --arch amd64 --format nsis
```

安装包输出为 `build\dist\EchoServer-<版本>-windows-amd64-setup.exe`。版本和安装范围写在 `viva.toml`。

## 目录

程序：

```text
%LOCALAPPDATA%\Programs\EchoServer\
├── EchoServer.exe
└── Uninstall.exe
```

数据：

```text
%LOCALAPPDATA%\EchoServer\
├── app\                 已安装的版本，一个版本一个目录
├── env\                 当前版本的目录联接，可加入 PATH
├── data\                数据库、缓存、PHP 会话，各版本共用
├── server\nginx\        每个站点一个配置
├── logs\                运行日志
├── downloads\           安装包缓存
├── www\                 站点代码
├── icons\               任务栏图标缓存
└── settings.json        端口、当前版本、主题、站点
```

`env\<服务>` 指向 `app\<服务>-<版本>`。新安装启动后只有 `www` 和 `settings.json`，安装软件或保存站点时才创建其余目录。

## PHP 与 MySQL

**PHP** 的 `php.ini` 在该版本的安装目录里。默认启用常用扩展，时区 `Asia/Shanghai`，上传和 POST 上限 128M。会话和上传临时文件放在 `data/php/`。

**MySQL** 的 `my.ini` 在该版本的安装目录里。数据目录为空时会初始化，生成空密码的 `root@localhost`。默认只监听 `127.0.0.1`，字符集 `utf8mb4`。各版本共用 `data/mysql`。

## 版本来源

| 服务 | 来源 |
| --- | --- |
| PHP | windows.php.net |
| MySQL | GitHub mysql/mysql-server，安装包来自 cdn.mysql.com |
| Redis | GitHub redis-windows/redis-windows |
| Nginx | nginx.org/download |
| Node.js | nodejs.org，失败时用 npmmirror |
| Go | golang.google.cn，超时后用 go.dev |
| Python | python.org 的 Windows embed 包 |
