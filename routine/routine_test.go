package routine

import (
	"os"
	"strings"
	"testing"
)

func catalog(t *testing.T) *Catalog {
	t.Helper()
	c, err := NewCatalog(Facts{Lists: map[string][]Choice{"device.list": {{Value: "lounge-tv", Live: true}, {Value: "bedroom", Live: true}}}}, helmManifest(t))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// helmManifest is the built-in verbs the tests use.
func helmManifest(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/helm.cue")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func driveCheck(t *testing.T) []byte {
	t.Helper()
	src, err := os.ReadFile("testdata/drive-check.cue")
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func TestLoadValid(t *testing.T) {
	r, err := catalog(t).Load(driveCheck(t))
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "drive-check" || r.Title != "Drive check" {
		t.Fatalf("got %q %q", r.Name, r.Title)
	}
}

// refused loads the drive check with one edit and wants the load refused with an error
// that mentions want.
func refused(t *testing.T, old, new, want string) {
	t.Helper()
	src := string(driveCheck(t))
	if !strings.Contains(src, old) {
		t.Fatalf("drive-check.cue has no %q", old)
	}
	_, err := catalog(t).Load([]byte(strings.Replace(src, old, new, 1)))
	if err == nil {
		t.Fatalf("%q -> %q: loaded", old, new)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("%q -> %q: error %q does not mention %q", old, new, err, want)
	}
}

func TestRefuseBadShape(t *testing.T) {
	refused(t, `op: ">="`, `op: "about"`, "op")
}

func TestRefuseUnknownVerb(t *testing.T) {
	refused(t, `"volume.list"`, `"volume.burn"`, "volume.burn")
}

func TestRefuseUnknownParam(t *testing.T) {
	refused(t, `list: "House"`, `shelf: "House"`, "shelf")
}

func TestRefuseMissingParam(t *testing.T) {
	refused(t, `title: "Free space on ${vol.label}", `, ``, "title")
}

func TestRefuseRefOutOfScope(t *testing.T) {
	refused(t, `"$vol.percent"`, `"$film.percent"`, "film")
	refused(t, `${vol.label}`, `${disk.label}`, "disk")
}

func TestRefuseLiteralOutsideConstraint(t *testing.T) {
	refused(t, `{call: "volume.list", as: "vols"},`,
		`{call: "media.latest", with: {limit: 99}},
	{call: "volume.list", as: "vols"},`, "limit")
}

func TestRefuseUnknownDevice(t *testing.T) {
	refused(t, `{call: "volume.list", as: "vols"},`,
		`{call: "media.play", with: {id: "f1", device: "kitchen"}},
	{call: "volume.list", as: "vols"},`, "device")
}

func TestKnownDeviceLoads(t *testing.T) {
	src := strings.Replace(string(driveCheck(t)), `{call: "volume.list", as: "vols"},`,
		`{call: "media.play", with: {id: "f1", device: "bedroom"}},
	{call: "volume.list", as: "vols"},`, 1)
	if _, err := catalog(t).Load([]byte(src)); err != nil {
		t.Fatal(err)
	}
}

func TestRefuseParamDefaultOutsideConstraint(t *testing.T) {
	refused(t, `| *90`, `| *120`, "threshold")
}

// empty.go must name another button of the same routine.
func TestEmptyGoNamesAButton(t *testing.T) {
	cat := catalog(t)
	if _, err := cat.Load([]byte(`name: "x", title: "X", steps: [{call: "volume.list", title: "A", as: "a", empty: {say: "None", go: "nope"}}]`)); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("err = %v", err)
	}
	r, err := cat.Load([]byte(`name: "x", title: "X", steps: [{call: "volume.list", title: "A", as: "a", empty: {say: "None", go: "b"}}, {call: "volume.list", title: "B", as: "b"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if b := r.Buttons()[0]; b.Empty != "None" || b.EmptyGo != "b" {
		t.Errorf("button = %+v", b)
	}
}
