package compose

import (
	"reflect"
	"testing"

	"github.com/casaide/subroutine/routine"
)

func ent(fields map[string]routine.Field) routine.Entity {
	return routine.Entity{Label: "${name}", Fields: fields}
}

// What a step gives is drawn by what it is: a list with a signal as a plot, with a percent as
// meters, with a state as a board; a series as a trace, a number as a readout, one thing as
// its fields, anything else as a tree. Each also offers the views that fit it too.
func TestPicture(t *testing.T) {
	devs := map[string]any{"devices": []any{
		map[string]any{"name": "Watch", "rssi": -48.0, "address": "a1"},
		map[string]any{"name": "Car", "rssi": -66.0, "address": "b2"},
		map[string]any{"name": "Tile", "rssi": -78.0, "address": "c3"},
	}}
	signal := ent(map[string]routine.Field{"rssi": {Kind: "signal", Name: "signal", Unit: "dBm"}})
	p := PictureOf(devs, "devices", signal)
	if p.Kind != "plot" || p.Field != "rssi" || len(p.Marks) != 3 || p.Marks[0].Label != "Watch" || p.Marks[1].Value != -66 {
		t.Fatalf("scan: %+v", p)
	}
	if !reflect.DeepEqual(p.Views, []string{"plot", "bars", "table", "raw"}) {
		t.Errorf("scan views: %v", p.Views)
	}

	vols := []any{map[string]any{"label": "Films", "percent": 94.0}, map[string]any{"label": "System", "percent": 41.0}}
	m := PictureOf(map[string]any{"items": vols}, "items", routine.Entity{Label: "label", Fields: map[string]routine.Field{"percent": {Kind: "percent"}}})
	if m.Kind != "meters" || m.Marks[0].Label != "Films" || m.Marks[0].Value != 94 {
		t.Errorf("meters: %+v", m)
	}

	checks := []any{map[string]any{"name": "Samba", "status": "crit"}, map[string]any{"name": "Netdata", "status": "ok"}}
	b := PictureOf(checks, "", routine.Entity{Label: "name", Fields: map[string]routine.Field{"status": {Kind: "state", Good: "ok"}}})
	if b.Kind != "board" || b.Marks[0].State != "crit" || b.Marks[1].State != "ok" {
		t.Errorf("board: %+v", b)
	}

	if r := PictureOf(3.0, "", routine.Entity{}); r.Kind != "readout" || r.Number == nil || *r.Number != 3 {
		t.Errorf("readout: %+v", r)
	}
	if r := PictureOf(map[string]any{"value": 7.0}, "", routine.Entity{}); r.Kind != "readout" || *r.Number != 7 {
		t.Errorf("a count's value: %+v", r)
	}
	if s := PictureOf([]any{1.0, 3.0, 2.0}, "", routine.Entity{}); s.Kind != "trace" || len(s.Series) != 3 {
		t.Errorf("trace: %+v", s)
	}
	f := PictureOf(map[string]any{"title": "Arrival", "year": 2016.0}, "", routine.Entity{})
	if f.Kind != "fields" || len(f.Fields) != 2 || f.Fields[0] != [2]string{"title", "Arrival"} {
		t.Errorf("fields: %+v", f)
	}
	if l := PictureOf([]any{map[string]any{"x": 1.0}}, "", routine.Entity{}); l.Kind != "table" {
		t.Errorf("a plain list: %+v", l)
	}
	if n := PictureOf(nil, "", routine.Entity{}); n.Kind != "" {
		t.Errorf("nothing: %+v", n)
	}
	if raw := PictureOf(devs, "devices", signal).As("raw"); raw.Kind != "raw" || raw.Raw == "" {
		t.Errorf("raw: %+v", raw)
	}
}

// Exploring what a step gives offers the next steps: narrow to the strong ones, strongest
// first, how many, act when one appears; on a picked item, only that one or each of them.
func TestOffers(t *testing.T) {
	cat := catalog(t)
	var d Draft
	d, _ = d.Insert("0", Step{"call": "volume.list", "as": "volumes"})
	vols := map[string]any{"volumes": []any{
		map[string]any{"label": "Films", "percent": 94.0}, map[string]any{"label": "System", "percent": 41.0},
	}}
	p := PictureOf(vols, "volumes", routine.Entity{Label: "label", Fields: map[string]routine.Field{"percent": {Kind: "percent"}}})
	offers := d.Offers(cat, "0", p, -1)
	var got []string
	for _, o := range offers {
		got = append(got, o.Label+" → "+o.Key)
	}
	want := []string{"Over 90% → list.where", "Highest first → list.sort", "How many → list.count", "When one appears → flow.if", "When one stays 2 checks → flow.if", "One at random → rand.pick"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("offers: %q", got)
	}
	if w := offers[0].Step; w["call"] != "list.where" || w["as"] != "over" ||
		!reflect.DeepEqual(w["with"], map[string]any{"in": "$volumes.volumes", "field": "percent", "op": ">", "value": 90.0}) {
		t.Errorf("where: %v", w)
	}
	if i := offers[3].Step; i["once"] != "$volumes.volumes" || i["if"].(map[string]any)["op"] != "notEmpty" {
		t.Errorf("when one appears: %v", i)
	}
	picked := d.Offers(cat, "0", p, 0)
	if picked[0].Label != "Only Films" || picked[0].Step["with"].(map[string]any)["value"] != "Films" || picked[1].Key != "flow.each" {
		t.Errorf("picked: %+v", picked[:2])
	}
}
