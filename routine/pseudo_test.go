package routine

import "testing"

// Every routine reads as one line of pseudo-code: each step a part, category.name and its
// values, joined by ›; blocks in braces.
func TestPseudo(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{watchSrc, `time.every 15m › volume.list › flow.each $vols.volumes as vol { flow.if $vol.percent > 90 once $vol.label { task.create "Free space on ${vol.label}" House } }`},
		{`name: "x", title: "X", steps: [{call: "volume.list", as: "v"}, {set: "n", to: "$v.volumes"}, {stop: true}]`,
			`volume.list › var.set n $v.volumes › flow.stop`},
		{`name: "x", title: "X", steps: [{repeat: [{call: "volume.list", as: "v"}], until: {value: "$v.full", op: "==", than: true}}, {give: "$v"}]`,
			`flow.repeat { volume.list } until $v.full == true › flow.give $v`},
		{`name: "x", title: "X", steps: [{try: [{call: "volume.list"}], catch: [{call: "task.create", with: {title: "$error", list: "House"}}]}]`,
			`flow.try { volume.list } catch { task.create $error House }`},
		{`name: "x", title: "X", steps: [{call: "volume.list", as: "v"}, {if: {value: "$v.volumes", op: "empty"}, then: [{stop: true}], else: [{call: "volume.list"}]}]`,
			`volume.list › flow.if $v.volumes empty { flow.stop } else { volume.list }`},
	} {
		if got := load(t, c.src).Pseudo(); got != c.want {
			t.Errorf("got  %s\nwant %s", got, c.want)
		}
	}
}
