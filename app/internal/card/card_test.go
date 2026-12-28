package card

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"strings"
	"testing"
	"time"
)

func plain(c color.Color, n int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	fill(img, img.Bounds(), c, nil)
	return img
}

func TestJPEG(t *testing.T) {
	blue := plain(color.RGBA{0, 0, 255, 255}, 300)
	for name, c := range map[string]Card{
		"full":  {Name: "Åke Example", Line: "12 345 plays since 2005", Site: "music.example.com", Photo: blue, Covers: []image.Image{blue, plain(white, 300)}},
		"empty": {Site: "music.example.com"},
		"long":  {Name: strings.Repeat("Проверка ", 20), Line: strings.Repeat("plays ", 50), Site: strings.Repeat("x", 30)},
	} {
		start := time.Now()
		raw, err := c.JPEG()
		if err != nil {
			t.Fatal(name, err)
		}
		img, err := jpeg.Decode(bytes.NewReader(raw))
		if err != nil || img.Bounds() != image.Rect(0, 0, Width, Height) {
			t.Fatal(name, err, img.Bounds())
		}
		t.Log(name, len(raw)/1024, "KB", time.Since(start))
		if dir := os.Getenv("CARD_OUT"); dir != "" {
			os.WriteFile(dir+"/card-"+name+".jpg", raw, 0o644)
		}
		mid := margin + photoSize/2
		r, _, b, _ := img.At(mid, Height-margin-30).RGBA()
		if photo := b > 2*r; photo != (c.Photo != nil) {
			t.Errorf("%s: photo in its place: %v", name, photo)
		}
	}
}
