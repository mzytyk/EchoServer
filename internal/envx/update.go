package envx

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// AppVersion 是当前程序版本，检查更新只与它比较。
const AppVersion = "0.1.37"

// RepoURL 是项目仓库主页，用于标题栏、关于页跳转。
const RepoURL = "https://github.com/mzytyk/EchoServer"

// appLatestURL 是最新 Release 的地址，404 视为已是最新。
const appLatestURL = "https://api.github.com/repos/mzytyk/EchoServer/releases/latest"

// AppUpdate 描述一次程序更新检查的结果。
type AppUpdate struct {
	Current string
	Latest  string
	URL     string
	Found   bool // 有比当前更新的版本
}

// CheckAppUpdate 查询 EchoServer 自己的最新版本。
func CheckAppUpdate(ctx context.Context) (AppUpdate, error) {
	out := AppUpdate{Current: AppVersion}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, appLatestURL, nil)
	if err != nil {
		return out, err
	}
	req.Header.Set("User-Agent", "EchoServer/"+AppVersion)
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return out, fmt.Errorf("无法连接更新源：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		// 还没有发布过 Release，按「已是最新」处理。
		return out, nil
	}
	if resp.StatusCode != http.StatusOK {
		return out, fmt.Errorf("更新源返回 %s", resp.Status)
	}
	var rel struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return out, err
	}
	out.Latest = strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	out.URL = rel.HTMLURL
	out.Found = out.Latest != "" && CompareVersions(out.Latest, out.Current) > 0
	return out, nil
}
