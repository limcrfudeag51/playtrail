package artwork

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
)

// Sizes are the square thumbnails we store (the server picks the smallest that fits).
var Sizes = []int{64, 128, 300, 640}

// maxPixels: a small file can unpack to gigabytes of memory, so the size is checked before decoding.
const maxPixels = 25_000_000

// Readable reports whether Playtrail can use this picture.
func Readable(b []byte) bool { _, err := decode(b); return err == nil }

// decode accepts JPEG/PNG/GIF and returns the centre square crop, the right way up and without see-through parts.
func decode(b []byte) (image.Image, error) {
	if c, _, err := image.DecodeConfig(bytes.NewReader(b)); err == nil && int64(c.Width)*int64(c.Height) > maxPixels {
		return nil, errors.New("the picture is too large (at most 25 megapixels)")
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		if len(b) >= 12 && bytes.Equal(b[:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")) {
			return nil, errors.New("WebP pictures are not supported; upload JPEG, PNG or GIF")
		}
		return nil, err
	}
	r := img.Bounds()
	side := min(r.Dx(), r.Dy())
	if side < 64 {
		return nil, errors.New("the picture is too small (at least 64×64 pixels)")
	}
	x0, y0 := r.Min.X+(r.Dx()-side)/2, r.Min.Y+(r.Dy()-side)/2
	sq := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.Draw(sq, sq.Bounds(), img, image.Pt(x0, y0), draw.Src)
	if !sq.Opaque() {
		sq = onPaper(sq)
	}
	return upright(sq, orientation(b)), nil
}

// onPaper puts a see-through picture on white, or on nearly black when the picture itself is light, such as a white logo.
func onPaper(src *image.RGBA) *image.RGBA {
	var light, seen uint64
	for i := 0; i < len(src.Pix); i += 4 { // the colours are already multiplied by the alpha
		light += (299*uint64(src.Pix[i]) + 587*uint64(src.Pix[i+1]) + 114*uint64(src.Pix[i+2])) / 1000
		seen += uint64(src.Pix[i+3])
	}
	paper := color.RGBA{255, 255, 255, 255}
	if light*100 > seen*85 {
		paper = color.RGBA{24, 24, 27, 255}
	}
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), image.NewUniform(paper), image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Over)
	return dst
}

// orientation reads how a camera was held from the EXIF part of a JPEG: 1 (upright) to 8, and 1 when it does not say.
func orientation(b []byte) int {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return 1
	}
	for i := 2; i+4 <= len(b) && b[i] == 0xFF && b[i+1] != 0xDA; {
		size := int(binary.BigEndian.Uint16(b[i+2:]))
		if size < 2 || i+2+size > len(b) {
			return 1
		}
		part := b[i+4 : i+2+size]
		if t, ok := bytes.CutPrefix(part, []byte("Exif\x00\x00")); ok && b[i+1] == 0xE1 {
			return tiffOrientation(t)
		}
		i += 2 + size
	}
	return 1
}

func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.BigEndian
	if t[0] == 'I' {
		order = binary.LittleEndian
	}
	at := uint64(order.Uint32(t[4:]))
	if at+2 > uint64(len(t)) {
		return 1
	}
	n := int(order.Uint16(t[at:]))
	for e := at + 2; n > 0 && e+12 <= uint64(len(t)); n, e = n-1, e+12 {
		if order.Uint16(t[e:]) == 0x0112 {
			if o := int(order.Uint16(t[e+8:])); o >= 1 && o <= 8 {
				return o
			}
			return 1
		}
	}
	return 1
}

// upright turns and mirrors a square picture the way an EXIF orientation says.
func upright(src *image.RGBA, o int) *image.RGBA {
	if o <= 1 {
		return src
	}
	last := src.Bounds().Dx() - 1
	dst := image.NewRGBA(src.Bounds())
	for y := 0; y <= last; y++ {
		for x := 0; x <= last; x++ {
			sx, sy := x, y // where this pixel comes from
			switch o {
			case 2:
				sx = last - x
			case 3:
				sx, sy = last-x, last-y
			case 4:
				sy = last - y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, last-x
			case 7:
				sx, sy = last-y, last-x
			case 8:
				sx, sy = last-y, x
			}
			copy(dst.Pix[dst.PixOffset(x, y):][:4], src.Pix[src.PixOffset(sx, sy):][:4])
		}
	}
	return dst
}

// scale shrinks a square RGBA image with an area average (good quality, no dependencies).
func scale(src *image.RGBA, n int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, n, n))
	side := src.Bounds().Dx()
	for y := 0; y < n; y++ {
		sy0, sy1 := y*side/n, max((y+1)*side/n, y*side/n+1)
		for x := 0; x < n; x++ {
			sx0, sx1 := x*side/n, max((x+1)*side/n, x*side/n+1)
			var r, g, b, cnt int
			for sy := sy0; sy < sy1; sy++ {
				off := src.PixOffset(sx0, sy)
				for sx := sx0; sx < sx1; sx++ {
					r, g, b, cnt = r+int(src.Pix[off]), g+int(src.Pix[off+1]), b+int(src.Pix[off+2]), cnt+1
					off += 4
				}
			}
			o := dst.PixOffset(x, y)
			dst.Pix[o], dst.Pix[o+1], dst.Pix[o+2], dst.Pix[o+3] = uint8(r/cnt), uint8(g/cnt), uint8(b/cnt), 255
		}
	}
	return dst
}

// Thumbnails returns JPEG bytes per size. A source between two sizes keeps its own size under the larger one, so 600 pixels do not become 300.
func Thumbnails(raw []byte) (map[int][]byte, error) {
	sq, err := decode(raw)
	if err != nil {
		return nil, err
	}
	rgba := sq.(*image.RGBA)
	out, side, last := map[int][]byte{}, rgba.Bounds().Dx(), 0
	for _, n := range Sizes {
		if side <= last {
			break
		}
		last = n
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, scale(rgba, min(n, side)), &jpeg.Options{Quality: 82}); err != nil {
			return nil, err
		}
		out[n] = buf.Bytes()
	}
	if len(out) == 0 {
		return nil, errors.New("no size was created")
	}
	return out, nil
}
