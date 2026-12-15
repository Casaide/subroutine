// Every 5 minutes, check the services; one down for 2 checks in a row is restarted, and I am told.
name:  "fail-over"
title: "Restart a service that stays down"
start: every: "5m"
steps: [
	{call: "service.list", as: "services"},
	{call: "list.where", with: {in: "$services.checks", field: "status", op: "!=", value: "ok"}, as: "down"},
	{if: {value: "$down.items", op: "notEmpty"}, for: 2, once: "$down.items", then: [
		{each: "$down.items", as: "svc", do: [
			{call: "service.restart", with: name: "$svc.name"},
		]},
		{call: "notice.tell", with: {title: "Restarted a service that stayed down", open: "/services"}},
	]},
]
