// The strong Wi-Fi networks here, strongest first.
name:  "wifi-strongest"
title: "Strongest Wi-Fi"
steps: [
	{call: "wifi.scan", as: "around"},
	{call: "list.where", with: {in: "$around.networks", field: "rssi", op: ">", value: -70}, as: "strong"},
	{call: "list.sort", with: {in: "$strong.items", field: "rssi", desc: true}, as: "strongest"},
]
