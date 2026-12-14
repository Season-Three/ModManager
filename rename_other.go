//go:build !windows

package main

import (
	"errors"
	"os"
)

// Both names are in the same folder. Creating the link fails if the target
// already exists, even if another process created it after preflight.
func renameNoReplace(from, to string) error {
	if err := os.Link(from, to); err != nil {
		return err
	}
	if err := os.Remove(from); err != nil {
		return errors.Join(err, os.Remove(to))
	}
	return nil
}
