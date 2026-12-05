package branding

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

func encodePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		img.Set(x, 0, color.NRGBA{R: 200, A: 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestProcessScalesDownAndReencodes(t *testing.T) {
	cases := []struct{ w, h, wantW, wantH int }{
		{1200, 400, 300, 100}, // width-bound
		{400, 400, 120, 120},  // height-bound
		{100, 50, 100, 50},    // small logos are never scaled up
	}
	for _, c := range cases {
		out, w, h, err := Process(encodePNG(t, c.w, c.h))
		if err != nil || w != c.wantW || h != c.wantH {
			t.Fatalf("%dx%d -> %dx%d %v", c.w, c.h, w, h, err)
		}
		decoded, format, err := image.Decode(bytes.NewReader(out))
		if err != nil || format != "png" || decoded.Bounds().Dx() != c.wantW {
			t.Fatalf("output is not the scaled PNG: %s %v", format, err)
		}
	}
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 600, 240)), nil); err != nil {
		t.Fatal(err)
	}
	if _, w, h, err := Process(jpg.Bytes()); err != nil || w != 300 || h != 120 {
		t.Fatalf("jpeg: %dx%d %v", w, h, err)
	}
}

func TestProcessRejectsUnsafeInput(t *testing.T) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	gif := []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;")
	huge := bytes.Repeat([]byte{0}, MaxUploadBytes+1)
	for name, data := range map[string][]byte{"empty": nil, "svg": svg, "gif": gif, "too large": huge, "truncated": encodePNG(t, 50, 50)[:40]} {
		if _, _, _, err := Process(data); err != ErrInvalidImage {
			t.Errorf("%s accepted: %v", name, err)
		}
	}
	// A tiny file that claims enormous dimensions is rejected before decoding.
	bomb := encodePNG(t, 1, 1)
	ihdr := bytes.Index(bomb, []byte("IHDR"))
	copy(bomb[ihdr+4:], []byte{0, 0, 0x4e, 0x20, 0, 0, 0x4e, 0x20}) // 20000x20000
	if _, _, _, err := Process(bomb); err != ErrInvalidImage {
		t.Fatalf("decompression bomb accepted: %v", err)
	}
}

func TestKeyIsContentAddressed(t *testing.T) {
	a := Key("b4e3c702-c7fa-595f-a950-3a764254372b", []byte("one"))
	if !strings.HasPrefix(a, "logos/b4e3c702-c7fa-595f-a950-3a764254372b/") || !strings.HasSuffix(a, ".png") || len(a) != len("logos/b4e3c702-c7fa-595f-a950-3a764254372b/")+64+4 {
		t.Fatalf("key: %s", a)
	}
	if a == Key("b4e3c702-c7fa-595f-a950-3a764254372b", []byte("two")) || a != Key("b4e3c702-c7fa-595f-a950-3a764254372b", []byte("one")) {
		t.Fatal("key must depend only on content")
	}
}
