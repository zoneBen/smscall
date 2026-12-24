package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

type SerialConf struct {
	Controller string // 地址
	BaudRate   int
	TimeOut    int
	DataBits   int
	StopBits   int
	Parity     string
}

type WebConfig struct {
	Port int
}

type Args struct {
	Serial SerialConf
	Web    WebConfig
}

var ARGS Args

type TransportConfig struct {
	Type string `json:"type"`

	// Serial
	SerialName      string `json:"serial_name"`
	SerialBaud      int    `json:"serial_baud"`
	SerialDataBits  byte   `json:"serial_data_bits"`
	SerialStopBits  int    `json:"serial_stop_bits"`
	SerialParity    string `json:"serial_parity"` // N/E/O
	SerialTimeoutMs int    `json:"serial_timeout_ms"`

	// TCP
	TCPAddress   string `json:"tcp_address"`
	TCPTimeoutMs int    `json:"tcp_timeout_ms"`
}

// AppConfig 应用配置
type AppConfig struct {
	Transport TransportConfig `json:"transport"`
}

var Config AppConfig

// mu 保护 Config 与 configPath 的并发读写
var mu sync.RWMutex

// configPath 配置文件的默认路径，由启动参数设置
var configPath = "config.json"

// DefaultConfig 返回默认配置
func DefaultConfig() AppConfig {
	return AppConfig{
		Transport: TransportConfig{
			Type:            "tcp",
			SerialName:      "COM4",
			SerialBaud:      115200,
			SerialDataBits:  8,
			SerialStopBits:  1,
			SerialParity:    "N",
			SerialTimeoutMs: 3000,
			TCPAddress:      "cloud.mrcong.cn:30109",
			TCPTimeoutMs:    500,
		},
	}
}

// SetPath 设置配置文件路径
func SetPath(path string) {
	if path != "" {
		mu.Lock()
		configPath = path
		mu.Unlock()
	}
}

// Path 获取当前配置文件路径
func Path() string {
	mu.RLock()
	defer mu.RUnlock()
	return configPath
}

// EnsureDefault 配置文件不存在时生成默认配置
func EnsureDefault() error {
	path := Path()
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("检查配置文件失败: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}

	cfg := DefaultConfig()
	data, err := json.MarshalIndent(cfg, "", "    ")
	if err != nil {
		return fmt.Errorf("序列化默认配置失败: %w", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0640); err != nil {
		return fmt.Errorf("写入默认配置失败: %w", err)
	}
	mu.Lock()
	Config = cfg
	mu.Unlock()
	return nil
}

// Load 使用当前配置路径加载配置，不存在时自动生成默认配置
func Load() error {
	if err := EnsureDefault(); err != nil {
		return err
	}
	return LoadConfig(configPath)
}

// LoadConfig 从指定路径加载配置
func LoadConfig(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取配置文件失败: %w", err)
	}

	var cfg AppConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("解析配置文件失败: %w", err)
	}
	mu.Lock()
	Config = cfg
	mu.Unlock()
	return nil
}

// Save 将当前配置写回配置文件
func Save() error {
	mu.RLock()
	data, err := json.MarshalIndent(Config, "", "    ")
	path := configPath
	mu.RUnlock()
	if err != nil {
		return fmt.Errorf("序列化配置失败: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0640); err != nil {
		return fmt.Errorf("写入配置文件失败: %w", err)
	}
	return nil
}

// UpdateSerial 更新串口传输配置并保存到配置文件
func UpdateSerial(name string, baud, dataBits, stopBits int, parity string) error {
	mu.Lock()
	Config.Transport.SerialName = name
	Config.Transport.SerialBaud = baud
	Config.Transport.SerialDataBits = byte(dataBits)
	Config.Transport.SerialStopBits = stopBits
	Config.Transport.SerialParity = parity
	mu.Unlock()
	return Save()
}

// GetTransportConfig 获取传输配置
func GetTransportConfig() TransportConfig {
	mu.RLock()
	defer mu.RUnlock()
	return Config.Transport
}
