//go:build unix

package deps

import "os"

func isElevated() bool {
	return os.Geteuid() == 0
}
