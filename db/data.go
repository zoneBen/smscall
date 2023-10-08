package db

import "time"

type Setting struct {
	Name  string
	Value string
}

type Messages struct {
	CreateTime time.Time
	From       string
	To         string
	Type       string
	Content    string
	Status     string
	Remark     string
}

type Call struct {
	CreateTime time.Time
	To         string
	Content    string
	Time       int
	Status     string
	Remark     string
}

type Values struct {
	KeyName string
	Value   string
}
