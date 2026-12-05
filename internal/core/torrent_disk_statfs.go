package core

import "syscall"

// statfsDiskSpace returns the space available to GoonHub (not root) and the size of the
// filesystem holding path (one statfs call, no file is read).
func statfsDiskSpace(path string) (free, total int64, err error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), int64(st.Blocks) * int64(st.Bsize), nil
}
