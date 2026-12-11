package main

import "log"

func main() {
	server := NewServer()
	if err := server.Init(); err != nil {
		log.Fatal(err)
	}
	if err := server.Run(); err != nil {
		log.Fatal(err)
	}
}
