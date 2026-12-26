// Copyright (C) by Ubaldo Porcheddu <ubaldo@eja.it>

package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/eja/tai"
)

func main() {
	apiURL := flag.String("api-url", "http://127.0.0.1:9931/v1/chat/completions", "API url")
	apiKey := flag.String("api-key", "", "API key")
	apiModel := flag.String("api-model", "", "Model name")
	dir := flag.String("dir", "", "Base directory for files and chats (defaults to current directory)")

	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "%s %s\n\nUsage:\n", tai.Name, tai.Version)
		flag.PrintDefaults()
	}
	flag.Parse()

	err := tai.Run(tai.Config{
		APIURL:     *apiURL,
		APIKey:     *apiKey,
		Model:      *apiModel,
		DefaultDir: *dir,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
