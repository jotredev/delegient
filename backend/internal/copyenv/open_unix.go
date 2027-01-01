//go:build unix

package copyenv

import "syscall"

// openNonBlocking keeps a file swapped for a pipe from blocking the open.
const openNonBlocking = syscall.O_NONBLOCK
