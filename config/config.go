package config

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
	Type string

	// Serial
	SerialName      string
	SerialBaud      int
	SerialDataBits  byte
	SerialStopBits  int
	SerialParity    string // N/E/O
	SerialTimeoutMs int

	// TCP
	TCPAddress   string
	TCPTimeoutMs int
}
