package main

import (
	"context"
	"encoding/json"
	"log"
	"os"

	qoe "github.com/netprofile/qoe-go"
)

func main() {
	client := qoe.NewClient()

	if _, err := client.DiscoverBestServer("config/servers.json"); err != nil {
		log.Fatal(err)
	}

	results, err := client.RunQualityTest(context.Background())
	if err != nil {
		log.Fatal(err)
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.Encode(results)
}
