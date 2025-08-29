package transport

import (
	"github.com/tarm/serial"
	"time"
)

type SerialTransport struct {
	port *serial.Port
}

func NewSerialTransport(conf SerialConfig) (*SerialTransport, error) {
	c := &serial.Config{
		Name:        conf.Name,
		Baud:        conf.Baud,
		Size:        conf.Size,
		StopBits:    serial.StopBits(conf.StopBits),
		Parity:      'N',
		ReadTimeout: time.Millisecond * time.Duration(conf.ReadTimeoutMs),
	}
	port, err := serial.OpenPort(c)
	if err != nil {
		return nil, err
	}
	return &SerialTransport{port: port}, nil
}

func (s *SerialTransport) Read(p []byte) (n int, err error) {
	return s.port.Read(p)
}

func (s *SerialTransport) Write(p []byte) (n int, err error) {
	return s.port.Write(p)
}

func (s *SerialTransport) Close() error {
	return s.port.Close()
}

func (s *SerialTransport) SetReadTimeout(timeout time.Duration) error {
	return nil
}

func (s *SerialTransport) Flush() error {
	return s.port.Flush()
}

// SerialConfig holds serial configuration
type SerialConfig struct {
	Name          string
	Baud          int
	Size          byte
	StopBits      float32
	Parity        string
	ReadTimeoutMs int
}
