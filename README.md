# qoe-go

Go library for measuring network quality. Measure download/upload bandwidth, latency, packet loss, and application performance from your Go code or the CLI.

## Install

```bash
go get github.com/netprofile/qoe-go
```

## Usage

```go
import qoe "github.com/netprofile/qoe-go"

client := qoe.NewClient()
client.DiscoverBestServer("config/servers.json")

results, err := client.RunQualityTest(context.Background())
fmt.Printf("Download: %.1f Mbps\n", results.Download.BandwidthMbps)
fmt.Printf("Upload:   %.1f Mbps\n", results.Upload.BandwidthMbps)
fmt.Printf("Latency:  %.1f ms\n",   results.Latency.IdleLatencyMs)
fmt.Printf("Score:    %.0f/100\n",  results.QualityScore)
```

## CLI

```bash
# Install the CLI
go install github.com/netprofile/qoe-go/cmd/qoe@latest

# Run tests
qoe test --mode=quality
qoe test --mode=speed
qoe test --mode=application --apps=streaming,gaming,conference

# Output formats
qoe test --mode=quality --format json
```

## Test Modes

- **quality** — Cloudflare-style: single connection, real-world performance, bufferbloat measurement
- **speed** — Ookla-style: parallel connections, peak bandwidth
- **application** — App-specific: streaming, gaming, conferencing simulations

## Server

Requires a running [netprofile/qoe](https://github.com/netprofile/qoe) server. Configure in `config/servers.json`.

## License

MIT
