package sim

import (
	"reflect"
	"testing"
)

// Values from proof's rng.js for the same seeds: a seed gives the same choices
// in a Helm rehearsal as in a proof scenario written in JavaScript.
func TestRandMatchesProof(t *testing.T) {
	cases := []struct {
		seed    int
		floats  [3]float64
		die     int
		coin    bool
		pick    string
		shuffle []int
	}{
		{1, [3]float64{0.1507055526599288, 0.16780947800725698, 0.6835320240352303}, 6, false, "b", []int{2, 3, 1, 4, 5}},
		{7, [3]float64{0.257827443536371, 0.041824135230854154, 0.6616506434511393}, 2, false, "c", []int{1, 3, 5, 4, 2}},
		{-3, [3]float64{0.7025711636524647, 0.40208971966058016, 0.656916038133204}, 3, true, "b", []int{3, 4, 5, 1, 2}},
		{123456789, [3]float64{0.0506081769708544, 0.5246210917830467, 0.013679394498467445}, 6, false, "c", []int{3, 5, 2, 1, 4}},
	}
	for _, c := range cases {
		r := NewRand(c.seed)
		for i, want := range c.floats {
			if got := r.Float(); got != want {
				t.Errorf("seed %d float %d = %v, want %v", c.seed, i, got, want)
			}
		}
		if got := r.Int(1, 6); got != c.die {
			t.Errorf("seed %d Int = %d, want %d", c.seed, got, c.die)
		}
		if got := r.Bool(0.3); got != c.coin {
			t.Errorf("seed %d Bool = %v", c.seed, got)
		}
		if got := Pick(r, []string{"a", "b", "c"}); got != c.pick {
			t.Errorf("seed %d Pick = %s", c.seed, got)
		}
		if got := Shuffle(r, []int{1, 2, 3, 4, 5}); !reflect.DeepEqual(got, c.shuffle) {
			t.Errorf("seed %d Shuffle = %v", c.seed, got)
		}
	}
}
