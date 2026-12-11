//go:build unix

package storage

import "syscall"

func diskSpace(path string) (free, total uint64, err error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	bsize := uint64(st.Bsize) //nolint:unconvert // int64 on Linux, uint32 on macOS
	return st.Bavail * bsize, st.Blocks * bsize, nil
}
