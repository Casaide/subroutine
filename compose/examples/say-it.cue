// Say something; Helm keeps it as a notice.
name:  "say-it"
title: "Note by voice"
steps: [
	{call: "speech.listen", as: "heard"},
	{call: "notice.tell", with: title: "${heard.utterance.text}"},
]
