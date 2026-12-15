// One Bluetooth device nearby, picked at random: a value for the next step.
name:  "random-device"
title: "Random device"
steps: [
	{call: "bluetooth.scan", as: "around"},
	{call: "rand.pick", with: in: "$around.devices", as: "one"},
	{give: "$one.value"},
]
