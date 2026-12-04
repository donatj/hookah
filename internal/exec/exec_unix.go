//go:build unix

package exec

import "os"

// isExecFile reports whether a regular file has an execute permission bit.
// Stat follows symlinks using the operating system's path resolution.
func isExecFile(path string) (bool, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	return fi.Mode().IsRegular() && fi.Mode()&0o111 != 0, nil
}
