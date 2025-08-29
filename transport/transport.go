package transport

import (
	"io"
	"time"
)

// Transport defines the interface for any communication medium
type Transport interface {
	io.ReadWriteCloser
	// SetReadTimeout sets the read timeout
	SetReadTimeout(timeout time.Duration) error
	// Flush clears input buffer (optional, for serial)
	Flush() error
}
