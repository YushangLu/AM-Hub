package player

import (
	"math"
	"testing"
)

func TestListeningCurve(t *testing.T) {
	if volumeGain(0) != 0 || volumeGain(1) != 1 || volumeGain(.01) > .001 || volumeGain(.06) > .007 || volumeGain(.5) > .25 {
		t.Fatal("extremes")
	}
	prev := 0.
	for i := 1; i <= 1000; i++ {
		v := float64(i) / 1000
		gain := volumeGain(v)
		if gain <= prev || gain > v {
			t.Fatal("non-monotone", i)
		}
		prev = gain
	}
	for _, v := range []float64{.01, .06, .2, .5, .8, 1} {
		t.Logf("slider %.0f%% : %.2f dB", 100*v, 20*math.Log10(volumeGain(v)))
	}
}
