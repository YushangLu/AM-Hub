package fairplayrip

import (
	"github.com/itouakirai/mp4ff/mp4"
	"testing"
)

func TestSeekDescription(t *testing.T) {
	tfhd := mp4.CreateTfhd(1)
	tfhd.Flags |= mp4.TfhdSampleDescriptionIndexPresentFlag
	tfhd.SampleDescriptionIndex = 2
	f := &mp4.Fragment{Moof: &mp4.MoofBox{Trafs: []*mp4.TrafBox{{Tfhd: tfhd}}}}
	size := tfhd.Size()
	normalizeDescriptions(f)
	if tfhd.SampleDescriptionIndex != 1 || size != tfhd.Size() {
		t.Fatal("invalid sample entry on seek")
	}
}
