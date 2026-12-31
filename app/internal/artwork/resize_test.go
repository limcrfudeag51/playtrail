package artwork

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func pixel(t *testing.T, raw []byte, x, y int) color.RGBA {
	t.Helper()
	out, err := Thumbnails(raw)
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(out[64]))
	if err != nil {
		t.Fatal(err)
	}
	return color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
}

func near(a, b color.RGBA) bool {
	d := func(x, y uint8) bool { return max(x, y)-min(x, y) < 40 }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B)
}

// A logo without a background gets one it can be seen on.
func TestSeeThroughPicture(t *testing.T) {
	white, dark, red := color.RGBA{255, 255, 255, 255}, color.RGBA{24, 24, 27, 255}, color.RGBA{200, 0, 0, 255}
	for _, c := range []struct{ logo, paper color.RGBA }{{red, white}, {color.RGBA{0, 0, 0, 255}, white}, {white, dark}} {
		img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
		for y := 16; y < 48; y++ {
			for x := 16; x < 48; x++ {
				img.Set(x, y, c.logo)
			}
		}
		var b bytes.Buffer
		png.Encode(&b, img)
		if got := pixel(t, b.Bytes(), 4, 4); !near(got, c.paper) {
			t.Errorf("logo %v: background %v, want %v", c.logo, got, c.paper)
		}
		if got := pixel(t, b.Bytes(), 32, 32); !near(got, c.logo) {
			t.Errorf("logo %v became %v", c.logo, got)
		}
	}
}

type byteOrder interface {
	binary.ByteOrder
	binary.AppendByteOrder
}

// Phones save a photo as the sensor saw it, with a note on how the phone was held.
func TestPhotoIsTurnedUpright(t *testing.T) {
	red, green, blue, grey := color.RGBA{220, 0, 0, 255}, color.RGBA{0, 160, 0, 255}, color.RGBA{0, 0, 220, 255}, color.RGBA{128, 128, 128, 255}
	want := [4]color.RGBA{red, green, blue, grey} // upright: top left, top right, bottom left, bottom right
	// which of those the stored picture has in each corner, per orientation
	stored := map[int][4]int{0: {0, 1, 2, 3}, 1: {0, 1, 2, 3}, 2: {1, 0, 3, 2}, 3: {3, 2, 1, 0}, 4: {2, 3, 0, 1}, 5: {0, 2, 1, 3}, 6: {1, 3, 0, 2}, 7: {3, 1, 2, 0}, 8: {2, 0, 3, 1}}
	for o, corners := range stored {
		for _, order := range []byteOrder{binary.BigEndian, binary.LittleEndian} {
			img := image.NewRGBA(image.Rect(0, 0, 64, 64))
			for y := range 64 {
				for x := range 64 {
					img.Set(x, y, want[corners[y/32*2+x/32]])
				}
			}
			var b bytes.Buffer
			jpeg.Encode(&b, img, &jpeg.Options{Quality: 95})
			raw := b.Bytes()
			if o > 0 {
				tiff := append([]byte("MM"), order.AppendUint16(nil, 42)...)
				if order == byteOrder(binary.LittleEndian) {
					copy(tiff, "II")
				}
				tiff = order.AppendUint32(tiff, 8)
				tiff = order.AppendUint16(tiff, 1)
				tiff = order.AppendUint16(tiff, 0x0112)
				tiff = order.AppendUint16(tiff, 3)
				tiff = order.AppendUint32(tiff, 1)
				tiff = order.AppendUint16(tiff, uint16(o))
				tiff = append(tiff, 0, 0, 0, 0, 0, 0)
				exif := append([]byte("Exif\x00\x00"), tiff...)
				head := append([]byte{0xFF, 0xD8, 0xFF, 0xE1}, binary.BigEndian.AppendUint16(nil, uint16(len(exif)+2))...)
				raw = append(append(head, exif...), raw[2:]...)
			}
			for i, w := range want {
				if got := pixel(t, raw, 16+i%2*32, 16+i/2*32); !near(got, w) {
					t.Errorf("orientation %d %v: corner %d is %v, want %v", o, order, i, got, w)
				}
			}
		}
	}
	for _, bad := range [][]byte{nil, {0xFF, 0xD8, 0xFF, 0xE1, 0, 1}, append([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0, 16}, "Exif\x00\x00MM\x00*\xff\xff\xff\xff"...)} {
		if orientation(bad) != 1 {
			t.Error("damaged EXIF")
		}
	}
}

// A picture between two sizes keeps its own size: 600 pixels must not become 300.
func TestPictureKeepsItsSize(t *testing.T) {
	for side, want := range map[int]int{1400: 640, 640: 640, 600: 600, 301: 301, 300: 300, 100: 100} {
		var b bytes.Buffer
		png.Encode(&b, image.NewRGBA(image.Rect(0, 0, side, side)))
		out, err := Thumbnails(b.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		largest := 0
		for _, raw := range out {
			c, err := jpeg.DecodeConfig(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			largest = max(largest, c.Width)
		}
		if largest != want {
			t.Errorf("%d pixels: stored at most %d, want %d", side, largest, want)
		}
	}
}
