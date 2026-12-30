package osutil

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"runtime"
	"sync"
)

// Args returns the command-line arguments with platform-specific launcher details removed.
func Args() []string {
	return args()
}

// Executable returns the path of the current executable, accounting for platform-specific launchers.
func Executable() (string, error) {
	return executable()
}

var ExecutableSHA256 = sync.OnceValue(func() string {
	path := "/proc/self/exe"
	if runtime.GOOS != "linux" {
		var err error
		path, err = Executable()
		if err != nil {
			return ""
		}
	}
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return ""
	}
	return hex.EncodeToString(hash.Sum(nil))
})
