// Every 5 minutes, check the services; tell me once when any is not ok.
name:  "services-down"
title: "A service is down"
start: every: "5m"
steps: [
	{call: "service.list", as: "services"},
	{call: "list.where", with: {in: "$services.checks", field: "status", op: "!=", value: "ok"}, as: "down"},
	{if: {value: "$down.items", op: "notEmpty"}, once: "$down.items", then: [
		{call: "notice.tell", with: title: "A service is down"},
	]},
]
