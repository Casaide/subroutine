package compose

import (
	"embed"
	"path"
	"slices"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

//go:embed examples/*.cue
var exampleFiles embed.FS

// Example is a routine to start from, to see how one is made: a file in examples/.
type Example struct {
	Name, Title string
	About       string // its first comment line: what it does
	Source      []byte
}

// Examples are the composer's examples, by name. Which can run here is for the caller to
// say (a catalog without wifi.scan can't load the Wi-Fi one).
func Examples() []Example {
	names, _ := exampleFiles.ReadDir("examples")
	var out []Example
	for _, f := range names {
		src, err := exampleFiles.ReadFile(path.Join("examples", f.Name()))
		if err != nil {
			continue
		}
		d, err := FromSource(src)
		if err != nil {
			continue
		}
		about, _, _ := strings.Cut(string(src), "\n")
		out = append(out, Example{Name: strings.TrimSuffix(f.Name(), ".cue"), Title: d.Title,
			About: strings.TrimSpace(strings.TrimPrefix(about, "//")), Source: src})
	}
	slices.SortFunc(out, func(a, b Example) int { return strings.Compare(a.Title, b.Title) })
	return out
}

// FromSource is a routine file as a draft: its title, how it starts and its steps.
func FromSource(src []byte) (Draft, error) {
	v := cuecontext.New().CompileBytes(src)
	if err := v.Err(); err != nil {
		return Draft{}, err
	}
	var f struct {
		Title string         `json:"title"`
		Start map[string]any `json:"start"`
		Steps []any          `json:"steps"`
		On    string         `json:"on"`
		Item  string         `json:"item"`
	}
	if err := v.Decode(&f); err != nil {
		return Draft{}, err
	}
	d := Draft{Title: f.Title, Steps: f.Steps, On: f.On, Item: f.Item}
	d.Every, _ = f.Start["every"].(string)
	d.At, _ = f.Start["at"].(string)
	d.Days, _ = f.Start["days"].(string)
	when, _ := f.Start["when"].(map[string]any)
	d.When, _ = when["event"].(string)
	d.As, _ = when["as"].(string)
	if it, err := v.LookupPath(cue.ParsePath("params")).Fields(cue.Optional(true)); err == nil {
		for it.Next() {
			d.Params = append(d.Params, it.Selector().Unquoted())
		}
	}
	return d, nil
}
