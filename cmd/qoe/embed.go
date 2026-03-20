package main

import "embed"

//go:embed plans/*.json
var plansFS embed.FS
