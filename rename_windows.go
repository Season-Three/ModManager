package main

import "syscall"

// Windows' MoveFileW never replaces a destination that appeared after preflight.
// os.Rename instead requests MOVEFILE_REPLACE_EXISTING.
func renameNoReplace(from, to string) error {
	return syscall.Rename(from, to)
}
