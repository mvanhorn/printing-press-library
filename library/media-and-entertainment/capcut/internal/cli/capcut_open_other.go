//go:build !unix

package cli

import "os"

func capcutOpenInput(path string) (*os.File, error) {
	return os.Open(path)
}
