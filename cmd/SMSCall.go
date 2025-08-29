package main

import (
	"SMSCall/web"
)

func main() {
	app := web.NewApp()
	_ = app.Init()
	app.Run()
}
