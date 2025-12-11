package config

import (
	"encoding/json"
	"fmt"
	"os"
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

// LoadConfig 从 config.json 加载配置
func LoadConfig(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取配置文件失败: %w", err)
	}

	if err := json.Unmarshal(data, &Config); err != nil {
		return fmt.Errorf("解析配置文件失败: %w", err)
	}

	return nil
}

// GetTransportConfig 获取传输配置
func GetTransportConfig() TransportConfig {
	return Config.Transport
}
