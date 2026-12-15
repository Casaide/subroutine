// Hold a tag to the phone: Helm tells you what it is.
name:  "tag-tell"
title: "What tag is this?"
steps: [
	{call: "nfc.read", as: "tag"},
	{call: "notice.tell", with: {title: "Tag ${tag.tag.id}", text: "${tag.tag.tech}"}},
]
