package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

func main() {
	code := 0
	sleep := time.Duration(0)
	printEnv := false
	for i := 1; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--exit":
			if i+1 < len(os.Args) {
				code, _ = strconv.Atoi(os.Args[i+1])
				i++
			}
		case "--sleep":
			if i+1 < len(os.Args) {
				ms, _ := strconv.Atoi(os.Args[i+1])
				sleep = time.Duration(ms) * time.Millisecond
				i++
			}
		case "--env":
			printEnv = true
		case "--write":
			if i+1 < len(os.Args) {
				_ = os.WriteFile(os.Args[i+1], []byte("ok"), 0o600)
				i++
			}
		}
	}
	fmt.Printf("args:%s\n", strings.Join(os.Args[1:], "|"))
	if printEnv {
		for _, kv := range os.Environ() {
			if strings.HasPrefix(kv, "PLUGIN_") || strings.HasPrefix(kv, "JFROG_") || strings.HasPrefix(kv, "AZURE_") {
				fmt.Println(kv)
			}
		}
	}
	if wd, err := os.Getwd(); err == nil {
		fmt.Println("cwd:" + wd)
	}
	if sleep > 0 {
		time.Sleep(sleep)
	}
	os.Exit(code)
}
