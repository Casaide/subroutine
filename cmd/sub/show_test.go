package main

import (
	"strings"
	"testing"
)

// On a terminal a list of things is a table: what names them first, numbers right-aligned.
func TestShowTable(t *testing.T) {
	var b strings.Builder
	p := printer{w: &b}
	p.value("", map[string]any{"networks": []any{
		map[string]any{"rssi": -59.0, "ssid": "Casa", "current": true},
		map[string]any{"rssi": -7.0, "ssid": "B", "current": false},
	}}, 0)
	want := "networks · 2\nssid  current  rssi\nCasa  yes       -59\nB     no         -7\n"
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}

// By default a terminal gets JSON as jq prints it: indented, keys sorted.
func TestShowJSON(t *testing.T) {
	var b strings.Builder
	printer{}.json(&b, map[string]any{"count": 2.0, "items": []any{"a", true, nil}, "none": map[string]any{}}, 0)
	want := "{\n  \"count\": 2,\n  \"items\": [\n    \"a\",\n    true,\n    null\n  ],\n  \"none\": {}\n}"
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}
