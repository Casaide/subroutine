package routine

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

// A collection is made in one go from where it is kept: a name, what it holds, and a place
// an adapter offers. It then works like one written by hand.
func TestMakeCollection(t *testing.T) {
	c := catalog(t)
	keeps := c.Keeps()
	if len(keeps) != 1 || keeps[0].ID != "list" || keeps[0].Title != "A list in Notes" || keeps[0].Adapter != "helm" {
		t.Fatalf("keeps = %+v", keeps)
	}
	r, err := c.MakeCollection(Made{Title: "Watch list", On: "media"}, "list", "Ana")
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "watch-list" || r.Place != "collection" || r.On != "media" || r.Item != "media" {
		t.Fatalf("made %+v", r)
	}
	f := &fake{results: map[string]any{"task.list": map[string]any{"tasks": []any{
		map[string]any{"id": "Ana/Watch list:1", "title": "Dune", "attrs": map[string]any{"media": "8f3a"}},
		map[string]any{"id": "Ana/Watch list:2", "title": "a note"},
	}}}}
	ids, err := r.Ids(context.Background(), nil, f)
	if err != nil || !reflect.DeepEqual(ids, []string{"8f3a"}) {
		t.Fatalf("ids %v %v", ids, err)
	}
	film := map[string]any{"id": "8f3a", "title": "Dune"}
	if err := r.Add(context.Background(), film, f); err != nil {
		t.Fatal(err)
	}
	if err := r.Remove(context.Background(), film, f); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"task.list map[lists:[Ana/Watch list]]",
		"task.create map[attrs:map[media:8f3a] list:Ana/Watch list title:Dune]",
		"task.list map[lists:[Ana/Watch list]]",
		"task.complete map[id:Ana/Watch list:1]",
	}
	if !reflect.DeepEqual(f.calls, want) {
		t.Errorf("calls:\n%s", strings.Join(f.calls, "\n"))
	}
	src, _ := r.Bytes()
	if !strings.Contains(string(src), `place: "collection"`) || !strings.Contains(string(src), "made in Helm") {
		t.Errorf("source:\n%s", src)
	}
}

func TestMakeCollectionRefuses(t *testing.T) {
	c := catalog(t)
	for name, try := range map[string]func() error{
		"no name": func() error { _, err := c.MakeCollection(Made{On: "media"}, "list", "Ana"); return err },
		"no kind": func() error { _, err := c.MakeCollection(Made{Title: "Watch list"}, "list", "Ana"); return err },
		"no such place": func() error {
			_, err := c.MakeCollection(Made{Title: "Watch list", On: "media"}, "shelf", "Ana")
			return err
		},
		"no person": func() error {
			_, err := c.MakeCollection(Made{Title: "Watch list", On: "media"}, "list", "")
			return err
		},
	} {
		if try() == nil {
			t.Errorf("%s: made", name)
		}
	}
}
