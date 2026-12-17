//go:build unix

package shares

import "syscall"

func diskUsage(dir string) (Usage, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return Usage{}, err
	}
	bs := uint64(st.Bsize)
	return usageOf(uint64(st.Blocks)*bs, uint64(st.Bavail)*bs)
}
