package raw

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// lockFile is the file in a crawl directory that the crawl lock uses.
const lockFile = ".lock"

// lockCrawl locks the directory of a crawl with flock. A crawler holds a
// shared lock from OpenCrawl to Close. The compaction takes an exclusive lock
// and rewrites only a crawl that it got: a crawl that a crawler holds open is
// never rewritten, however long it has been idle. The lock works between
// containers that share the directory.
func lockCrawl(dir string, exclusive, wait bool) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(dir, lockFile), os.O_CREATE|os.O_RDWR, 0o640)
	if err != nil {
		return nil, err
	}
	how := syscall.LOCK_SH
	if exclusive {
		how = syscall.LOCK_EX
	}
	if !wait {
		how |= syscall.LOCK_NB
	}
	if err := syscall.Flock(int(f.Fd()), how); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// errLocked reports that another process holds the lock of a crawl.
func errLocked(err error) bool {
	return errors.Is(err, syscall.EWOULDBLOCK)
}
