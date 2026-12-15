// Every 5 minutes, look for the car's Bluetooth; tell me once when it is near.
name:  "car-near"
title: "Car is near"
start: every: "5m"
steps: [
	{call: "bluetooth.scan", as: "around"},
	{call: "list.where", with: {in: "$around.devices", field: "name", op: "=", value: "Car"}, as: "car"},
	{if: {value: "$car.items", op: "notEmpty"}, once: "$car.items", then: [
		{call: "notice.tell", with: title: "The car is near"},
	]},
]
