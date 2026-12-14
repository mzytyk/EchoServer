package envx

import (
	"fmt"
	"os"
	"path/filepath"
)

// linkDir 把 link 重新指向 target：先移除旧的联接，再创建新的。
func linkDir(link, target string) error {
	if err := removeDirLink(link); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return err
	}
	if err := makeDirLink(link, target); err != nil {
		return fmt.Errorf("无法把 current 指向 %s：%w", target, err)
	}
	return nil
}
