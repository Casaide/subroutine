package syntax

import "testing"

// Each part of a line gets the colour of what it is, and the text is unchanged.
func TestHighlight(t *testing.T) {
	c := Colours{Verb: "<v>", Own: "<o>", Flow: "<f>", Name: "<n>", Ref: "<r>", Label: "<l>", Str: "<s>", Lit: "<#>", Punct: "<p>", Reset: "</>"}
	line := `title "Tidy" › takes over › full = my.nearly-full over: $over › flow.each $full as disk { volume.clean id: $disk.id n: 2 }`
	want := `<f>title</> <s>"Tidy"</> <p>›</> <f>takes</> <n>over</> <p>›</> <n>full</> <p>=</> <o>my.nearly-full</> <l>over:</> <r>$over</> <p>›</> <f>flow.each</> <r>$full</> <f>as</> <n>disk</> <p>{</> <v>volume.clean</> <l>id:</> <r>$disk.id</> <l>n:</> <#>2</> <p>}</>`
	if got := Highlight(line, c); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if got := Highlight(line, Colours{}); got != line {
		t.Fatalf("no colours changed the text: %s", got)
	}
}
