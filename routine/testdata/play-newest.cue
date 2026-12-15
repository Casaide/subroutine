// Play the newest: saved from a chain of 2 presses.
name:  "play-newest"
title: "Play the newest"
params: device: #Device | *"lounge-tv"
steps: [
	{call: "media.latest", with: {limit: 1}, as: "new"},
	{call: "media.play", with: {device: "$device", id: "$new.media.0.id"}},
]
