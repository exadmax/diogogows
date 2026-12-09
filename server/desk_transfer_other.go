//go:build !linux && !windows

package main

import "os"

const transferNonblock = 0

func renameNoReplace(a *os.File, from string, b *os.File, to string) error {
	return fsErr(501, "movimentação exclusiva indisponível neste sistema")
}
