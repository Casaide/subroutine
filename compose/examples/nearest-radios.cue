// The three nearest radios: scan, strongest first, keep three.
name:  "nearest-radios"
title: "Nearest three"
steps: [
	{call: "radio.scan", as: "around"},
	{call: "list.sort", with: {in: "$around.devices", field: "rssi", desc: true}, as: "nearest"},
	{call: "list.first", with: {in: "$nearest.items", n: 3}, as: "three"},
]
