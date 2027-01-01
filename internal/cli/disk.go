package cli

import (
	"fmt"
	"io/fs"
	"path/filepath"
)

// humanSizeKiB formats a KiB count the way the legacy awk helper did.
func humanSizeKiB(kib int64) string {
	switch {
	case kib >= 1048576:
		return fmt.Sprintf("%.1fG", float64(kib)/1048576)
	case kib >= 1024:
		return fmt.Sprintf("%.1fM", float64(kib)/1024)
	case kib >= 1:
		return fmt.Sprintf("%dK", kib)
	default:
		return "0"
	}
}

// dirSizeKiB sums regular file sizes under root, in KiB.
func dirSizeKiB(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		total += info.Size() / 1024
		return nil
	})
	return total
}
