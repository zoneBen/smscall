package main

import (
	"SMSCall/web"
	"time"
)

func main() {

	go func() {
		web.WebRun()
	}()
	for {
		time.Sleep(5 * time.Second)
	}
}
