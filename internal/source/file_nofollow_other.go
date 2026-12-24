//go:build !unix

package source

import "os"

func openNoFollow(path string) (*os.File, error) {
	return os.Open(path)
}
