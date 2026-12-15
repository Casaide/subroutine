// Every 15 minutes, check the battery; notify once when it drops under 20%.
name:  "battery-low"
title: "Battery low"
start: every: "15m"
steps: [
	{call: "battery.get", as: "b"},
	{if: {value: "$b.level", op: "<", than: 20}, once: "$b.level", then: [
		{call: "phone.notify", with: {title: "Battery low", text: "${b.level}% left"}},
	]},
]
