// Command battery is a Subroutine plugin written in Go: how full the batteries Linux
// knows about are. Build it into a plugins folder:
//
//	go build -o ~/.local/share/subroutine/plugins/battery ./examples/go/battery
//
// A machine with no battery (or no /sys, like a Mac) says it's away rather than failing.
package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/casaide/subroutine/plugin"
)

const manifest = `name: "battery", version: "0.1.0"
entities: battery: {label: "name", fields: percent: {kind: "percent", name: "full"}}
verbs: "battery.list": {title: "Batteries", tier: "read", result: "battery", shape: "list", items: "batteries", params: {}}
`

// root is where Linux lists power supplies; a test can point it elsewhere.
var root = envOr("BATTERY_ROOT", "/sys/class/power_supply")

func list(context.Context, json.RawMessage) (any, error) {
	dirs, _ := filepath.Glob(filepath.Join(root, "BAT*"))
	if len(dirs) == 0 {
		return nil, plugin.Away("no battery here")
	}
	batteries := []map[string]any{}
	for _, d := range dirs {
		pct, err := strconv.Atoi(read(d, "capacity"))
		if err != nil {
			continue
		}
		batteries = append(batteries, map[string]any{"id": filepath.Base(d), "name": filepath.Base(d), "percent": pct, "charging": read(d, "status") == "Charging"})
	}
	return map[string]any{"batteries": batteries}, nil
}

func read(dir, name string) string {
	b, _ := os.ReadFile(filepath.Join(dir, name))
	return strings.TrimSpace(string(b))
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	f := plugin.New([]byte(manifest), map[string]plugin.Verb{"battery.list": list})
	os.Exit(plugin.Run(f, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
