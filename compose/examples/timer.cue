// Wait five minutes, then buzz and tell me.
name:  "timer"
title: "Five-minute timer"
steps: [
	{call: "time.wait", with: for: "5m"},
	{call: "phone.vibrate", with: ms: 800},
	{call: "notice.tell", with: title: "Time's up"},
]
