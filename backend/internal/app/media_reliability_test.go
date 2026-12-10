package app

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"testing"
)

func TestMPOPrimaryLossless(t *testing.T) {
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 16, 8)), nil); err != nil {
		t.Fatal(err)
	}
	original := encoded.Bytes()
	mpo := append([]byte{}, original[:2]...)
	mpo = append(mpo, 0xff, 0xe2, 0, 8, 'M', 'P', 'F', 0, 0, 0)
	mpo = append(mpo, original[2:]...)
	mpo = append(mpo, original...)
	normalized, err := normalizeMPOPrimary(mpo)
	if err != nil || !bytes.Equal(normalized, original) {
		t.Fatalf("lossless extraction failed: %v", err)
	}
	unchanged, err := normalizeMPOPrimary(original)
	if err != nil || !bytes.Equal(unchanged, original) {
		t.Fatal("ordinary JPEG changed")
	}
	if _, err := normalizeMPOPrimary(mpo[:len(original)]); err == nil {
		t.Fatal("truncated MPO accepted")
	}
}

func TestMPORealFixture(t *testing.T) {
	path := os.Getenv("CANVAS_MPO_TEST_FILE")
	if path == "" {
		t.Skip("optional private fixture")
	}
	input, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	output, err := normalizeMPOPrimary(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(output) >= len(input) {
		t.Fatal("MPO was not extracted")
	}
	if _, err := jpeg.Decode(bytes.NewReader(output)); err != nil {
		t.Fatal(err)
	}
}

func TestVideoMetadataParsing(t *testing.T) {
	w, h, d := parseVideoMetadata([]byte(`{"streams":[{"width":1344,"height":768}],"format":{"duration":"6.584"}}`))
	if w != 1344 || h != 768 || d != 6584 {
		t.Fatalf("%d %d %d", w, h, d)
	}
	w, h, d = parseVideoMetadata([]byte(`{"streams":[{"width":1344,"height":768,"duration":"2","side_data_list":[{"rotation":-90}]}]}`))
	if w != 768 || h != 1344 || d != 2000 {
		t.Fatalf("rotation/fallback: %d %d %d", w, h, d)
	}
	for _, raw := range []string{`invalid`, `{}`, `{"streams":[]}`} {
		w, h, d = parseVideoMetadata([]byte(raw))
		if w != 0 || h != 0 || d != 0 {
			t.Fatal("invalid data accepted")
		}
	}
}

func TestVideoMetadataRealFixture(t *testing.T) {
	path := os.Getenv("CANVAS_VIDEO_TEST_FILE")
	if path == "" {
		t.Skip("optional stored video fixture")
	}
	w, h, d := probeVideoMetadata(path)
	if w != 1344 || h != 768 || d != 6584 {
		t.Fatalf("real probe: %d %d %d", w, h, d)
	}
}
