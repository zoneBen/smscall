package transport

import (
	"errors"
	"log"
	"net"
	"sync"
	"time"
)

var (
	ErrNotConnected = errors.New("tcp transport: not connected")
	ErrClosed       = errors.New("tcp transport: connection closed")
	ErrReconnecting = errors.New("tcp transport: reconnecting in progress")
)

// TCPTransportConfig 配置选项
type TCPTransportConfig struct {
	Address           string        // 服务器地址
	ConnectTimeout    time.Duration // 连接超时
	ReadTimeout       time.Duration // 读取超时
	WriteTimeout      time.Duration // 写入超时
	ReconnectInterval time.Duration // 重连间隔
	MaxReconnectTries int           // 最大重连次数，0表示无限重试
	AutoReconnect     bool          // 是否启用自动重连
}

// DefaultTCPConfig 返回默认配置
func DefaultTCPConfig(address string) *TCPTransportConfig {
	return &TCPTransportConfig{
		Address:           address,
		ConnectTimeout:    10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      10 * time.Second,
		ReconnectInterval: 3 * time.Second,
		MaxReconnectTries: 10,
		AutoReconnect:     true,
	}
}

type TCPTransport struct {
	config         *TCPTransportConfig
	conn           net.Conn
	mu             sync.RWMutex
	closed         bool
	reconnecting   bool
	lastError      error
	onReconnect    func() // 重连成功回调
	reconnectCount int    // 重连次数统计
}

// NewTCPTransport 创建TCP传输（兼容旧接口）
func NewTCPTransport(address string, timeout time.Duration) (*TCPTransport, error) {
	config := DefaultTCPConfig(address)
	config.ConnectTimeout = timeout
	return NewTCPTransportWithConfig(config)
}

// NewTCPTransportWithConfig 使用配置创建TCP传输
func NewTCPTransportWithConfig(config *TCPTransportConfig) (*TCPTransport, error) {
	t := &TCPTransport{
		config: config,
	}

	if err := t.connect(); err != nil {
		return nil, err
	}

	return t, nil
}

// connect 建立连接
func (t *TCPTransport) connect() error {
	conn, err := net.DialTimeout("tcp", t.config.Address, t.config.ConnectTimeout)
	if err != nil {
		return err
	}

	t.mu.Lock()
	t.conn = conn
	t.closed = false
	t.lastError = nil
	t.mu.Unlock()

	log.Printf("[TCPTransport] Connected to %s", t.config.Address)
	return nil
}

// reconnect 重连逻辑
func (t *TCPTransport) reconnect() error {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return ErrClosed
	}
	if t.reconnecting {
		t.mu.Unlock()
		return ErrReconnecting
	}
	t.reconnecting = true
	t.mu.Unlock()

	defer func() {
		t.mu.Lock()
		t.reconnecting = false
		t.mu.Unlock()
	}()

	// 关闭旧连接
	t.mu.RLock()
	if t.conn != nil {
		_ = t.conn.Close()
	}
	t.mu.RUnlock()

	maxTries := t.config.MaxReconnectTries
	if maxTries == 0 {
		maxTries = 1<<31 - 1 // 无限重试
	}

	var lastErr error
	for i := 0; i < maxTries; i++ {
		// 检查是否已被关闭
		t.mu.RLock()
		if t.closed {
			t.mu.RUnlock()
			return ErrClosed
		}
		t.mu.RUnlock()

		log.Printf("[TCPTransport] Reconnecting to %s (attempt %d/%d)", t.config.Address, i+1, maxTries)

		if err := t.connect(); err != nil {
			lastErr = err
			log.Printf("[TCPTransport] Reconnect failed: %v", err)
			time.Sleep(t.config.ReconnectInterval)
			continue
		}

		// 更新重连计数
		t.mu.Lock()
		t.reconnectCount++
		callback := t.onReconnect
		t.mu.Unlock()

		// 触发重连回调
		if callback != nil {
			log.Printf("[TCPTransport] Executing reconnect callback")
			callback()
		}

		log.Printf("[TCPTransport] Reconnected successfully (total reconnects: %d)", t.reconnectCount)
		return nil
	}

	return lastErr
}

// isConnectionError 判断是否是连接错误需要重连
func (t *TCPTransport) isConnectionError(err error) bool {
	if err == nil {
		return false
	}

	// 检查常见的连接错误
	if netErr, ok := err.(net.Error); ok {
		return !netErr.Timeout() // 超时不算连接错误
	}

	// EOF 或连接重置等错误
	errStr := err.Error()
	return errStr == "EOF" ||
		errStr == "use of closed network connection" ||
		errStr == "connection reset by peer" ||
		errStr == "broken pipe"
}

// Read 读取数据，支持自动重连
func (t *TCPTransport) Read(p []byte) (n int, err error) {
	t.mu.RLock()
	if t.closed {
		t.mu.RUnlock()
		return 0, ErrClosed
	}
	conn := t.conn
	t.mu.RUnlock()

	if conn == nil {
		return 0, ErrNotConnected
	}

	n, err = conn.Read(p)
	if err != nil && t.config.AutoReconnect && t.isConnectionError(err) {
		log.Printf("[TCPTransport] Read error, attempting reconnect: %v", err)
		if reconnErr := t.reconnect(); reconnErr != nil {
			return n, reconnErr
		}
		// 重连后返回原始错误，让调用方决定是否重试
		return n, err
	}

	return n, err
}

// Write 写入数据，支持自动重连
func (t *TCPTransport) Write(p []byte) (n int, err error) {
	t.mu.RLock()
	if t.closed {
		t.mu.RUnlock()
		return 0, ErrClosed
	}
	conn := t.conn
	t.mu.RUnlock()

	if conn == nil {
		return 0, ErrNotConnected
	}

	// 设置写超时
	if t.config.WriteTimeout > 0 {
		_ = conn.SetWriteDeadline(time.Now().Add(t.config.WriteTimeout))
	}

	n, err = conn.Write(p)
	if err != nil && t.config.AutoReconnect && t.isConnectionError(err) {
		log.Printf("[TCPTransport] Write error, attempting reconnect: %v", err)
		if reconnErr := t.reconnect(); reconnErr != nil {
			return n, reconnErr
		}
		// 重连成功后重试写入
		t.mu.RLock()
		conn = t.conn
		t.mu.RUnlock()
		if conn != nil {
			if t.config.WriteTimeout > 0 {
				_ = conn.SetWriteDeadline(time.Now().Add(t.config.WriteTimeout))
			}
			return conn.Write(p)
		}
	}

	return n, err
}

// Close 关闭连接
func (t *TCPTransport) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.closed {
		return nil
	}

	t.closed = true
	if t.conn != nil {
		err := t.conn.Close()
		t.conn = nil
		log.Printf("[TCPTransport] Connection closed")
		return err
	}

	return nil
}

// SetReadTimeout 设置读取超时
func (t *TCPTransport) SetReadTimeout(timeout time.Duration) error {
	t.mu.RLock()
	defer t.mu.RUnlock()

	if t.closed || t.conn == nil {
		return ErrNotConnected
	}

	return t.conn.SetReadDeadline(time.Now().Add(timeout))
}

// Flush 清空缓冲区（TCP无需特殊处理）
func (t *TCPTransport) Flush() error {
	t.mu.RLock()
	defer t.mu.RUnlock()

	if t.closed {
		return ErrClosed
	}

	return nil
}

// IsConnected 检查连接状态
func (t *TCPTransport) IsConnected() bool {
	t.mu.RLock()
	defer t.mu.RUnlock()

	return !t.closed && t.conn != nil
}

// Reconnect 手动触发重连
func (t *TCPTransport) Reconnect() error {
	return t.reconnect()
}

// GetLastError 获取最后一次错误
func (t *TCPTransport) GetLastError() error {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.lastError
}

// SetOnReconnect 设置重连成功回调
// 回调会在重连成功后、恢复正常读写前调用
// 可用于重置 bufio.Reader 等上层状态
func (t *TCPTransport) SetOnReconnect(callback func()) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.onReconnect = callback
}

// GetReconnectCount 获取重连次数
func (t *TCPTransport) GetReconnectCount() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.reconnectCount
}

// GetConn 获取底层连接（用于需要重建 reader 的场景）
// 注意：返回的连接可能因重连而变化
func (t *TCPTransport) GetConn() net.Conn {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.conn
}
