package appui

import (
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"echoserver/internal/appui/icons"
	"echoserver/internal/envx"
)

type optimizeField struct {
	key   string
	label string
	unit  string
	hint  string
}

type optimizePreset struct {
	name   string
	values map[string]string
}

type optimizeSpec struct {
	file    string
	fields  []optimizeField
	presets []optimizePreset
}

func optimizeSpecFor(id string) optimizeSpec {
	switch id {
	case "mysql":
		return optimizeSpec{
			file: "my.ini",
			fields: []optimizeField{
				{"max_connections", "最大连接数", "", "允许同时连接的客户端数量"},
				{"innodb_buffer_pool_size", "InnoDB 缓冲池", "MB", "建议为可用内存的 50%-70%"},
				{"key_buffer_size", "索引缓冲", "MB", "MyISAM 索引缓存"},
				{"tmp_table_size", "临时表大小", "MB", "内存临时表上限"},
				{"sort_buffer_size", "排序缓冲", "KB", "每个连接的排序缓存"},
				{"read_buffer_size", "顺序读缓冲", "KB", "每个连接的顺序读缓存"},
				{"join_buffer_size", "连接缓冲", "KB", "无索引连接使用的缓存"},
				{"table_open_cache", "表缓存", "", "同时打开的表数量"},
				{"thread_cache_size", "线程缓存", "", "可复用线程数量"},
			},
			presets: []optimizePreset{
				{"1 GB · 轻量", map[string]string{
					"max_connections": "100", "innodb_buffer_pool_size": "256M",
					"key_buffer_size": "32M", "tmp_table_size": "64M",
					"sort_buffer_size": "512K", "read_buffer_size": "512K",
					"join_buffer_size": "512K", "table_open_cache": "2000",
					"thread_cache_size": "32",
				}},
				{"2 GB · 均衡", map[string]string{
					"max_connections": "200", "innodb_buffer_pool_size": "512M",
					"key_buffer_size": "64M", "tmp_table_size": "128M",
					"sort_buffer_size": "1M", "read_buffer_size": "1M",
					"join_buffer_size": "1M", "table_open_cache": "4000",
					"thread_cache_size": "64",
				}},
				{"4 GB · 性能", map[string]string{
					"max_connections": "500", "innodb_buffer_pool_size": "1G",
					"key_buffer_size": "128M", "tmp_table_size": "256M",
					"sort_buffer_size": "2M", "read_buffer_size": "2M",
					"join_buffer_size": "2M", "table_open_cache": "8000",
					"thread_cache_size": "128",
				}},
			},
		}
	case "redis":
		return optimizeSpec{
			file: "redis.conf",
			fields: []optimizeField{
				{"maxmemory", "最大内存", "MB", "0 表示不限制；建议留出系统余量"},
				{"maxmemory-policy", "淘汰策略", "", "内存满时如何淘汰键"},
				{"maxclients", "最大连接数", "", "同时连接的客户端上限"},
				{"timeout", "空闲超时", "秒", "0 表示不主动断开"},
				{"appendonly", "AOF 持久化", "", "yes / no"},
				{"save", "RDB 快照", "", "例如 900 1；留空表示关闭"},
			},
			presets: []optimizePreset{
				{"256 MB · 轻量", map[string]string{
					"maxmemory": "256mb", "maxmemory-policy": "allkeys-lru",
					"maxclients": "10000", "timeout": "0",
				}},
				{"512 MB · 均衡", map[string]string{
					"maxmemory": "512mb", "maxmemory-policy": "allkeys-lru",
					"maxclients": "20000", "timeout": "0",
				}},
				{"1 GB · 缓存", map[string]string{
					"maxmemory": "1gb", "maxmemory-policy": "allkeys-lru",
					"maxclients": "30000", "timeout": "0",
				}},
			},
		}
	case "nginx":
		return optimizeSpec{
			file: "nginx.conf",
			fields: []optimizeField{
				{"worker_processes", "工作进程", "", "auto 或固定进程数"},
				{"worker_connections", "单进程连接数", "", "每个 worker 的连接上限"},
				{"keepalive_timeout", "长连接超时", "秒", "客户端空闲连接保持时间"},
				{"client_max_body_size", "上传大小上限", "MB", "例如 64m、128m"},
			},
			presets: []optimizePreset{
				{"轻量", map[string]string{
					"worker_processes": "1", "worker_connections": "1024",
					"keepalive_timeout": "65", "client_max_body_size": "64m",
				}},
				{"均衡", map[string]string{
					"worker_processes": "auto", "worker_connections": "2048",
					"keepalive_timeout": "65", "client_max_body_size": "128m",
				}},
				{"高并发", map[string]string{
					"worker_processes": "auto", "worker_connections": "4096",
					"keepalive_timeout": "30", "client_max_body_size": "256m",
				}},
			},
		}
	case "php":
		return optimizeSpec{
			file: "php.ini",
			fields: []optimizeField{
				{"memory_limit", "内存上限", "MB", "单个请求可用的最大内存"},
				{"upload_max_filesize", "上传文件上限", "MB", "单个上传文件大小"},
				{"post_max_size", "POST 上限", "MB", "应不小于上传文件上限"},
				{"max_execution_time", "执行超时", "秒", "脚本最长执行时间"},
				{"max_input_vars", "输入变量上限", "", "表单字段数量上限"},
				{"opcache.memory_consumption", "OPcache 内存", "MB", "编译缓存大小"},
				{"realpath_cache_size", "路径缓存", "KB", "例如 4096K"},
			},
			presets: []optimizePreset{
				{"开发", map[string]string{
					"memory_limit": "256M", "upload_max_filesize": "64M",
					"post_max_size": "64M", "max_execution_time": "120",
					"max_input_vars": "3000", "opcache.memory_consumption": "64",
					"realpath_cache_size": "4096K",
				}},
				{"均衡", map[string]string{
					"memory_limit": "512M", "upload_max_filesize": "128M",
					"post_max_size": "128M", "max_execution_time": "300",
					"max_input_vars": "5000", "opcache.memory_consumption": "128",
					"realpath_cache_size": "8192K",
				}},
				{"大上传", map[string]string{
					"memory_limit": "1G", "upload_max_filesize": "512M",
					"post_max_size": "512M", "max_execution_time": "600",
					"max_input_vars": "10000", "opcache.memory_consumption": "256",
					"realpath_cache_size": "16384K",
				}},
			},
		}
	}
	return optimizeSpec{}
}

func optimizeDefaultValue(service, key string) string {
	switch service {
	case "mysql":
		switch key {
		case "key_buffer_size":
			return "8M"
		case "tmp_table_size":
			return "16M"
		case "sort_buffer_size":
			return "256K"
		case "read_buffer_size":
			return "128K"
		case "join_buffer_size":
			return "256K"
		case "table_open_cache":
			return "4000"
		case "thread_cache_size":
			return "9"
		}
	case "redis":
		switch key {
		case "maxmemory":
			return "0"
		case "maxmemory-policy":
			return "noeviction"
		case "maxclients":
			return "10000"
		case "timeout":
			return "0"
		case "appendonly":
			return "no"
		case "save":
			return "900 1"
		}
	case "nginx":
		switch key {
		case "worker_processes":
			return "1"
		case "worker_connections":
			return "1024"
		case "keepalive_timeout":
			return "65"
		case "client_max_body_size":
			return "64m"
		}
	case "php":
		switch key {
		case "memory_limit":
			return "512M"
		case "upload_max_filesize":
			return "128M"
		case "post_max_size":
			return "128M"
		case "max_execution_time":
			return "120"
		case "max_input_vars":
			return "5000"
		case "opcache.memory_consumption":
			return "128"
		case "realpath_cache_size":
			return "4096K"
		}
	}
	return ""
}

func (m *Model) serviceOptimizeCards(svc envx.Service) {
	spec := optimizeSpecFor(svc.ID)
	if spec.file == "" {
		return
	}
	version := m.eng.Active(svc.ID)
	if version == "" {
		m.card().Children(func() {
			m.emptyState(icons.FolderCog, "还没有可调整的运行参数", "先安装一个版本，再回到配置里调整常用参数")
			if m.button("去安装版本", icons.CloudDownload).Clicked() {
				m.svcTab = "versions"
			}
		})
		return
	}
	m.loadOptimize(svc.ID, version, spec)
	if m.optValues == nil {
		m.card().Children(func() {
			ui.Text(emptyDash(m.optErr)).FontSize(m.fs(13)).Color(m.palette.danger)
			if m.button("重新载入", icons.RefreshCw).Clicked() {
				m.reloadOptimize()
			}
		})
		return
	}

	p := m.palette
	m.card().Children(func() {
		ui.Row().FillWidth().Gap(12).Items(ui.Center).Children(func() {
			ui.Column().Grow(1).Gap(3).Children(func() {
				ui.Text("常用配置").FontSize(m.fs(14)).Bold().Color(p.text)
				ui.Text("只调整当前版本的常用参数，不需要直接修改配置文件；正在运行的服务需要重启后生效").FontSize(m.fs(12)).
					Color(p.muted)
			})
			if m.quietButton("重新载入", icons.RefreshCw).Clicked() {
				m.reloadOptimize()
			}
			if m.accentButton("保存").Clicked() {
				m.saveOptimize(svc, spec)
			}
			if m.accentButton("保存并重启").Clicked() {
				if m.saveOptimize(svc, spec) {
					m.restartService(svc.ID)
				}
			}
		})
		m.hairline()
		ui.Row().FillWidth().Items(ui.Center).Gap(10).Children(func() {
			ui.Text("推荐方案").FontSize(m.fs(12)).Color(p.muted).Width(64)
			before := m.optPreset
			ui.Select(&m.optPreset, m.optimizePresetNames(spec), nil).Width(190)
			if m.optPreset != before && m.optPreset != "自定义" {
				m.applyOptimizePreset(spec)
			}
			ui.Text("选择后会把常用参数填成一组推荐值，仍可逐项修改").
				FontSize(m.fs(12)).Color(p.faint).Grow(1)
		})
		if m.optErr != "" {
			ui.Text(m.optErr).FontSize(m.fs(12)).Color(p.danger)
		}
	})

	m.card().Children(func() {
		ui.Row().FillWidth().Items(ui.Center).Children(func() {
			ui.Text("常用参数").FontSize(m.fs(14)).Bold().Grow(1)
			ui.Text(spec.file + " · 版本 " + version).FontSize(m.fs(12)).Color(p.faint)
		})
		ui.Grid(300).Gap(10).Children(func() {
			for _, field := range spec.fields {
				item := field
				ui.Key(item.key)
				ui.Column().FillWidth().Gap(4).MinWidth(0).Children(func() {
					ui.Row().FillWidth().Items(ui.Center).Gap(6).Children(func() {
						ui.Text(item.label).FontSize(m.fs(12)).Color(p.muted)
						if item.unit != "" {
							ui.Text(item.unit).FontSize(m.fs(10)).Color(p.faint)
						}
						if m.optDefaults[item.key] {
							ui.Text("默认").FontSize(m.fs(10)).Color(p.faint)
						}
					})
					ui.TextField(m.optValues[item.key], item.label, "例如 "+item.key).
						FillWidth().Height(34).Background(p.soft).Border(0, gfx.Color{})
					ui.Text(item.hint).FontSize(m.fs(10)).Color(p.faint).MaxLines(1).Ellipsis()
				})
			}
		})
		if len(m.optDefaults) > 0 {
			ui.Text("标有“默认”的参数尚未写入当前版本配置，这里展示常用默认值；保存后会写入。").
				FontSize(m.fs(10)).Color(p.faint)
		}
	})
}

func (m *Model) optimizePresetNames(spec optimizeSpec) []string {
	names := make([]string, 0, len(spec.presets)+1)
	names = append(names, "自定义")
	for _, preset := range spec.presets {
		names = append(names, preset.name)
	}
	return names
}

func (m *Model) loadOptimize(id, version string, spec optimizeSpec) {
	if m.optKey == id+"/"+version {
		return
	}
	m.optKey = id + "/" + version
	m.optErr = ""
	m.optPreset = "自定义"
	keys := make([]string, 0, len(spec.fields))
	for _, field := range spec.fields {
		keys = append(keys, field.key)
	}
	values, err := m.eng.ConfigValues(id, version, spec.file, keys)
	if err != nil {
		m.optValues = nil
		m.optDefaults = nil
		m.optErr = "读取配置失败：" + err.Error()
		return
	}
	m.optValues = make(map[string]*string, len(keys))
	m.optDefaults = make(map[string]bool, len(keys))
	for _, key := range keys {
		v, ok := values[key]
		if !ok || (strings.TrimSpace(v) == "" && !(id == "redis" && key == "save")) {
			v = optimizeDefaultValue(id, key)
			if v != "" {
				m.optDefaults[key] = true
			}
		}
		m.optValues[key] = &v
	}
}

func (m *Model) reloadOptimize() {
	m.optKey = ""
	m.optValues = nil
	m.optDefaults = nil
	m.optPreset = "自定义"
	m.optErr = ""
}

func (m *Model) applyOptimizePreset(spec optimizeSpec) {
	for _, preset := range spec.presets {
		if preset.name != m.optPreset {
			continue
		}
		for key, value := range preset.values {
			if m.optValues[key] != nil {
				*m.optValues[key] = value
			}
		}
		return
	}
}

func (m *Model) saveOptimize(svc envx.Service, spec optimizeSpec) bool {
	version := m.eng.Active(svc.ID)
	if version == "" || m.optValues == nil {
		m.optErr = "配置尚未载入"
		return false
	}
	values := make(map[string]string, len(m.optValues))
	for key, ptr := range m.optValues {
		if ptr != nil {
			values[key] = strings.TrimSpace(*ptr)
		}
	}
	if err := m.eng.SaveConfigValues(svc.ID, version, spec.file, values); err != nil {
		m.optErr = "保存失败：" + err.Error()
		m.toast("保存失败", err.Error(), "error")
		return false
	}
	m.optErr = ""
	m.optDefaults = map[string]bool{}
	m.toast(serviceName(svc.ID)+" 配置已保存", "重启服务后生效", "")
	return true
}

func (m *Model) runtimeQuickCard(svc envx.Service) {
	p := m.palette
	active := m.eng.Active(svc.ID)
	if active == "" {
		m.card().Children(func() {
			m.emptyState(icons.FolderCog, "还没有可设置的版本", "先安装一个版本，再配置默认版本和 PATH")
			if m.button("去安装版本", icons.CloudDownload).Clicked() {
				m.svcTab = "versions"
			}
		})
		return
	}
	versions := m.eng.InstalledVersions(svc.ID)
	m.card().Children(func() {
		m.cardTitle("默认版本", "命令行运行时没有常驻服务参数，这里管理默认版本")
		m.hairline()
		ui.Row().FillWidth().Items(ui.Center).Gap(12).Children(func() {
			ui.Text("默认版本").FontSize(m.fs(12)).Color(p.muted).Width(64)
			v := active
			ui.Select(&v, versions, nil).Width(180)
			if v != active {
				m.switchVersion(svc.ID, v)
			}
			ui.Text("切换后新终端使用新版本").FontSize(m.fs(12)).Color(p.faint).Grow(1)
		})
	})
}
