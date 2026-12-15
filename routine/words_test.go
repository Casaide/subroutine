package routine

import (
	"reflect"
	"testing"
)

// wordsCUE declares what people call things: words on verbs and entities, and typed fields
// with the plain words for their values, so a rough sentence can be read with no Go code.
const wordsCUE = `
name:    "store"
version: "0.1.0"
entities: {
	disk: {label: "name", words: ["disk", "drive", "storage"]
		fields: {
			full: {kind: "percent", name: "full", words: ["full", "space"]}
			free: {kind: "bytes", name: "free"}
			ok:   {kind: "bool", yes: "is healthy", no: "is failing", words: ["failing", "broken"]}
		}}
}
verbs: {
	"disk.list": {title: "Disks", tier: "read", result: "disk", shape: "list", items: "disks", params: {}, words: ["df", "space"]}
}
`

func TestWords(t *testing.T) {
	c, err := NewCatalog(Facts{}, []byte(wordsCUE))
	if err != nil {
		t.Fatal(err)
	}
	vb, _ := c.Verb("disk.list")
	if !reflect.DeepEqual(vb.Words, []string{"df", "space"}) {
		t.Errorf("verb words = %v", vb.Words)
	}
	e, _ := c.Entity("disk")
	if !reflect.DeepEqual(e.Words, []string{"disk", "drive", "storage"}) {
		t.Errorf("entity words = %v", e.Words)
	}
	f := e.Fields["ok"]
	if f.Kind != "bool" || f.Yes != "is healthy" || f.No != "is failing" || len(f.Words) != 2 {
		t.Errorf("ok field = %+v", f)
	}
	if e.Fields["full"].Kind != "percent" || e.Fields["full"].Name != "full" {
		t.Errorf("full field = %+v", e.Fields["full"])
	}
}

// A field of a kind Helm doesn't know is refused when the manifest loads.
func TestFieldKindChecked(t *testing.T) {
	bad := `name: "x", version: "0.1.0", entities: d: {label: "n", fields: f: {kind: "colour"}}, verbs: {}`
	if _, err := NewCatalog(Facts{}, []byte(bad)); err == nil {
		t.Error("a field of an unknown kind loaded")
	}
}
