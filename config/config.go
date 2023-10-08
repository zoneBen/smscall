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
