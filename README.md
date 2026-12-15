# Subroutine

Subroutine is a small language for making things happen in the real world: scan the Wi-Fi, play a film on the telly, tell someone a disk is filling up. You build a routine out of smaller routines, the smallest ones come from plugins, and the same routine can be a row of key presses on a phone, one line in a terminal, or a file.

```
$ sub run 'roll = rand.int from: 1 to: 6 > num.mul a: 10 b: $roll.value'
{"value":30}
```

It's part of [Boldly](https://github.com/casaide/boldly), where we're poking at what using a computer could look like if everything you can do was a button you could see, and any row of buttons could be saved as a new button. Subroutine is the bit underneath that makes "a row of buttons" a real program you can check, run and test. It doesn't need Boldly, though; it's a Go module and a CLI that work on their own.

Status: experimental. The syntax and the plugin protocol will still change, so don't build anything precious on it yet.

## What we're trying to do

Most automation tools give you either a toy (if this then that) or a programming language with a UI painted over it. We want one thing that's both: simple enough that you build it by pressing keys on a phone with your thumb, and a proper language underneath, with recursion, loops, types and tests, so nothing you build hits a ceiling.

A few rules came out of that:

- **Every routine is built on lower ones.** A station on screen is a stack of routines, they're stacks of smaller routines, and at the bottom are a plugin's verbs. Nothing skips a level, so you can always open something up and see what it's made of.
- **Everything is a plugin.** `list.where`, `rand.int` and `media.play` all arrive the same way, as a plugin with a manifest, and adding a plugin adds keys to the keyboard.
- **One syntax.** What the composer shows, what `sub` prints and what you type are the same line; CUE is just how it's stored.
- **Effects are only plugin verbs**, and each one says whether it reads or acts. That's what makes routines safe to try ("what would this do?") and possible to rehearse against fakes.
- **Errors are for people.** Mistakes come back like a good compiler's, with where it is, what's wrong, and a fix you can press.

## Try it

```
go install github.com/casaide/subroutine/cmd/sub@latest
```

One-liners chain verbs with `>`, and `name =` keeps a result for later steps:

```
$ sub run 'list.count in: [3, 1, 2]'
{"count":3}
```

A routine in a file is the same thing with a name. Here's factorial, because every language has to do factorial:

```cue
name:  "fact"
title: "Factorial"
params: n: number
steps: [
	{if: {value: "$n", op: "<=", than: 1}, then: [{give: 1}]},
	{call: "num.sub", with: {a: "$n", b: 1}, as: "m"},
	{run: "fact", with: n: "$m.value", as: "r"},
	{call: "num.mul", with: {a: "$n", b: "$r"}, as: "out"},
	{give: "$out.value"},
]
```

```
$ sub say fact.cue
title "Factorial" › takes n › flow.if $n <= 1 { flow.give 1 } › m = num.sub a: $n b: 1 › r = my.fact n: $m.value › out = num.mul a: $n b: $r › flow.give $out.value

$ sub run -arg n=6 fact.cue
720
```

`sub say` prints the line the composer shows, and each `›` part is one key press. The routine you saved is now `my.fact`, a key like any other, which is the whole point.

## A plugin is a few lines of anything

A plugin is an executable. Asked for `manifest` it prints what it offers, in CUE; otherwise it reads one call as JSON and writes the answer as JSON. This is a whole, working plugin in shell:

```sh
#!/bin/sh
if [ "$1" = manifest ]; then
  cat <<'CUE'
name: "weather", version: "0.1.0"
verbs: "weather.now": {title: "Weather now", tier: "read", params: city: string}
CUE
  exit 0
fi
city=$(jq -r .params.city)
echo "{\"city\": \"$city\", \"celsius\": 21, \"sky\": \"clear\"}"
```

Drop it in a folder and its verb is part of the language, checked like the built-in ones:

```
$ sub run -plugins ./plugins 'w = weather.now city: "Lisbon" > text.has a: $w.sky b: "clear"'
{"value":true}

$ sub run -plugins ./plugins 'weather.now town: "Lisbon"'
error[unknown-param]: weather.now has no param `town`
 --> inline
  |
1 | weather.now town: "Lisbon"
  |             ^^^^^^^^^^^^^ not one of its params
  |
  = note: weather.now takes: city (text)
```

(The weather's fake, obviously.) A plugin that exits with code 75 is saying "that system is away right now", and it gets reported as away rather than as a broken plugin. Go programs can register plugins in-process too, which is how the built-in parts work and how the phone app avoids starting processes.

## How it fits together

```mermaid
flowchart LR
  P[Plugins<br/>manifest + verbs] --> C[Catalog<br/>every verb, typed]
  R[Routines<br/>files, one-liners,<br/>composer presses] --> K
  C --> K[Check + lint<br/>verbs, params, types,<br/>names in scope]
  K --> Run[run<br/>for real]
  K --> Try[try<br/>reads real, acts described]
  K --> Reh[test<br/>rehearsed against twins]
  Reh --> E[Rules judged<br/>in evidently's language]
```

Nothing runs until the whole routine checks: every verb exists, every param is given and fits its type, and every `$name` is in scope. `sub try` then runs the reads for real and only describes the acts ("would `volume.clean {id: films}`"), so you can point a new routine at a real system without it doing anything.

## Tests are rehearsals

You can't test a routine that tidies disks by tidying your disks. So a test file gives **twins** (stand-ins for plugins, written in Subroutine itself), **situations** (states and faults such as offline, slow, erroring or the clock jumping, at a moment the seed picks) and **rules** that must hold over what happened:

```cue
rules: {
	"leaves-room": {
		title: "Never cleans a disk that has room"
		check: "never volume.cleaned {id: system}"
	}
	"stops-on-failure": {
		title: "A failed step stops the routine"
		check: """
			forall step.failed {verb: $v}:
			  expect routine.stopped {reason: _}
			"""
		situations: ["disks-away"]
	}
}
```

```
$ sub test tidy.test.cue tidy.cue
pass cleans-full: Cleans the full one
pass leaves-room: Never cleans a disk that has room
pass stops-on-failure: A failed step stops the routine
60 runs, 3 rules
```

Every situation runs with every seed (20 by default) on virtual time and seeded chance, so a failure names its seed and replays exactly. The rules are written in [evidently](https://github.com/drache93/evidently)'s check language, and a rule whose events never happened can't pass: "never cleaned the system disk" proves nothing if nothing was cleaned at all. The whole example is in [`suite/testdata`](suite/testdata).

## From Go

```go
h, err := host.New(ctx, "./plugins")              // built-in parts + plugins in a folder
r, err := h.Load(src)                             // checked against every manifest
v, err := r.Give(ctx, map[string]any{"n": 6}, h)  // run it; v is what it gives
```

A host with its own plugins implements `routine.Caller`; `routine.WithBudget` caps a run's steps, and `r.Lint()` finds likely mistakes (steps after a `give`, names never read, loops only the budget ends).

| Package | What's in it |
| --- | --- |
| `routine` | the language: catalog, check, run, lint, format |
| `syntax` | the one-line syntax, to and from CUE |
| `diag` | compiler-style diagnostics with fixes |
| `compose` | the model behind a press-by-press composer: what fits next, offers, pictures of results |
| `parts` | the built-in plugins: `num`, `text`, `list`, `map`, `time`, `rand` |
| `host` | built-ins plus executable plugins, and `try` |
| `sim`, `suite` | twins, faults, seeded worlds, rehearsals and test files |
| `cmd/sub` | the CLI: `check`, `fmt`, `say`, `run`, `try`, `test` |

## Does any of this make sense?

We don't know yet, and that's the experiment. The checker tells whoever's writing a routine exactly what's wrong and how to fix it, which suits Claude writing plugins and routines as much as a person pressing keys. What's still open is whether people who don't program will think in steps made of smaller steps, or whether that's just how programmers think.

Next up: the built-in parts move out into ordinary plugins, plugins bring their own views as well as their verbs, and the rules checker moves to evidently's Go module so there's one implementation of the rules language.

## Licence

[Apache-2.0](LICENSE).
