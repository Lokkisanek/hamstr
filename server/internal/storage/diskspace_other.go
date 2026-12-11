//go:build !unix

package storage

// diskSpace is not implemented on this platform; the server runs on Linux
// and macOS.
func diskSpace(string) (free, total uint64, err error) {
	return 0, 0, nil
}
