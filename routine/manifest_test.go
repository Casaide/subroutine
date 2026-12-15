package routine

import (
	"slices"
	"strings"
	"testing"
)

// Today's plugins print JSON manifests. JSON is CUE, so they load unchanged while each
// plugin moves to a CUE manifest with real constraints.
const nasJSON = `{"name": "nas", "version": "0.1.0", "summary": "Read-only facts from a NAS over SSH",
 "verbs": {"space": {"params": {}, "tier": "read"}}}`

const wifiCUE = `
// wifi: the radios of the device Helm runs on.
name:    "wifi"
version: "0.1.0"
verbs: scan: {
	title:  "Wi-Fi networks"
	tier:   "read"
	result: "networks"
	// Seconds to listen; longer finds more.
	params: seconds?: int & >=1 & <=30
}
`

func TestManifests(t *testing.T) {
	c, err := NewCatalog(Facts{}, helmManifest(t), []byte(nasJSON), []byte(wifiCUE))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"nas.space", "wifi.scan", "media.play"} {
		if !slices.Contains(c.Verbs(), id) {
			t.Fatalf("no %s in %v", id, c.Verbs())
		}
	}
	src := `name: "scan", title: "Scan", params: {}, steps: [{call: "wifi.scan", with: {seconds: 60}}]`
	if _, err := c.Load([]byte(src)); err == nil || !strings.Contains(err.Error(), "seconds") {
		t.Fatalf("error %v", err)
	}
}

func TestManifestRefused(t *testing.T) {
	for _, bad := range []string{
		`{"name": "Nas", "version": "0.1.0", "verbs": {}}`,
		`{"name": "nas", "version": "0.1.0", "verbs": {"space": {"tier": "maybe", "title": "S", "result": "x"}}}`,
		strings.Replace(wifiCUE, `"0.1.0"`, `"one"`, 1),
	} {
		if _, err := NewCatalog(Facts{}, []byte(bad)); err == nil {
			t.Fatalf("loaded %s", bad)
		}
	}
}
