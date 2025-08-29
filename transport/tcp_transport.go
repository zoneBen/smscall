package transport

import (
	"net"
	"time"
)

type TCPTransport struct {
	conn net.Conn
}

func NewTCPTransport(address string, timeout time.Duration) (*TCPTransport, error) {
	conn, err := net.DialTimeout("tcp", address, timeout)
	if err != nil {
		return nil, err
	}
	return &TCPTransport{conn: conn}, nil
}

func (t *TCPTransport) Read(p []byte) (n int, err error) {
	return t.conn.Read(p)
}

func (t *TCPTransport) Write(p []byte) (n int, err error) {
	return t.conn.Write(p)
}

func (t *TCPTransport) Close() error {
	return t.conn.Close()
}

func (t *TCPTransport) SetReadTimeout(timeout time.Duration) error {
	return t.conn.SetReadDeadline(time.Now().Add(timeout))
}

func (t *TCPTransport) Flush() error {
	// No flush for TCP, but you can implement buffer drain if needed
	return nil
}
