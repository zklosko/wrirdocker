package main

import "wrir-recorder/cmd"

func main() {
	if err := cmd.Execute(); err != nil {
		panic(err)
	}
}
