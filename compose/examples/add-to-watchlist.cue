// A press on every film's card: puts the film on your watch list.
name:  "add-to-watchlist"
title: "Add to watch list"
on:    "media"
item:  "film"
steps: [
	{call: "task.create", with: {list: "Watchlist", title: "${film.name}"}},
]
