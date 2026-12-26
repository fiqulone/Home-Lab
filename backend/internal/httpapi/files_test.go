package httpapi

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

func TestPreview(t *testing.T) {
	for _, name := range []string{"x.html", "x.svg", "x.js", "x.pdf", "x.jpg", "x.mp4"} {
		if preview(name, []byte("<script>alert(1)</script>")) != "" {
			t.Fatal(name)
		}
	}
	if preview("a.txt", []byte("<script>")) != "text/plain" || preview("a.txt", []byte{0}) != "" {
		t.Fatal("text")
	}
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	if preview("a.png", b.Bytes()) != "image/png" {
		t.Fatal("image")
	}
}
