// Package card draws the picture that social media show with a link to a profile.
package card

import (
	"bytes"
	"cmp"
	_ "embed"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/f64"
	"golang.org/x/image/math/fixed"
)

// Card is what the picture shows. Photo may be nil, and there may be no covers.
type Card struct {
	Name, Line, Site string
	Photo            image.Image
	Covers           []image.Image // square ones
}

// Width and Height are the size social media ask for.
const (
	Width   = 1200
	Height  = 630
	quality = 84

	margin      = 64
	photoSize   = 176
	photoBorder = 6
	coverSize   = 214
	coverGap    = 18
	coverRadius = 12
	tilt        = -8 * math.Pi / 180
	logoHeight  = 30
	lineBase    = Height - margin - 22
	nameBase    = lineBase - 54
	textLeft    = margin + photoSize + 32
)

var (
	black  = color.RGBA{11, 11, 12, 255}
	white  = color.RGBA{245, 245, 247, 255}
	grey   = color.RGBA{214, 214, 219, 255}
	accent = color.RGBA{230, 25, 66, 255}

	//go:embed mark.png
	mark []byte // icons/mark.svg as a picture
	//go:embed head.ttf
	headFont []byte
	//go:embed text.ttf
	textFont []byte
)

// JPEG draws the card.
func (c Card) JPEG() ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, Width, Height))
	fill(img, img.Bounds(), black, nil)
	c.wall(img)
	shade(img)
	if err := c.photo(img); err != nil {
		return nil, err
	}
	if err := c.words(img); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err := jpeg.Encode(&b, img, &jpeg.Options{Quality: quality})
	return b.Bytes(), err
}

func fill(dst draw.Image, r image.Rectangle, c color.Color, mask image.Image) {
	draw.DrawMask(dst, r, image.NewUniform(c), image.Point{}, mask, image.Point{}, draw.Over)
}

// round is a mask with round corners and smooth edges; half the width as radius makes it a circle.
func round(w, h int, radius float64) *image.Alpha {
	m := image.NewAlpha(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			dx := math.Abs(float64(x)+.5-float64(w)/2) - float64(w)/2 + radius
			dy := math.Abs(float64(y)+.5-float64(h)/2) - float64(h)/2 + radius
			out := math.Hypot(max(dx, 0), max(dy, 0)) - radius
			m.Pix[m.PixOffset(x, y)] = uint8(255 * min(max(.5-out, 0), 1))
		}
	}
	return m
}

// shade darkens the covers towards the words, with the red glow of the app behind them.
func shade(dst *image.RGBA) {
	dark, glow := image.NewAlpha(dst.Bounds()), image.NewAlpha(dst.Bounds())
	for y := range Height {
		for x := range Width {
			fx, fy := float64(x)/Width, float64(y)/Height
			down := min(1, max(0, (fy-.12)/.62))
			dark.Pix[dark.PixOffset(x, y)] = uint8(255 * (.22 + .74*down*down*(3-2*down)))
			a := max(0, 1-math.Hypot(fx-.04, (fy-1.02)*.8)/.75)*.62 + max(0, 1-math.Hypot(fx-1, (fy-1.05)*.8)/.5)*.3
			glow.Pix[glow.PixOffset(x, y)] = uint8(255 * min(a*a*1.5, 1))
		}
	}
	fill(dst, dst.Bounds(), black, dark)
	fill(dst, dst.Bounds(), accent, glow)
}

// wall covers the picture with tilted covers.
func (c Card) wall(dst *image.RGBA) {
	if len(c.Covers) == 0 {
		return
	}
	const pitch, pad = coverSize + coverGap, 2 // an empty edge around a cover keeps it smooth when turned
	tiles := make([]*image.RGBA, len(c.Covers))
	for i, src := range c.Covers {
		tiles[i] = image.NewRGBA(image.Rect(-pad, -pad, coverSize+pad, coverSize+pad))
		draw.CatmullRom.Scale(tiles[i], image.Rect(0, 0, coverSize, coverSize), src, src.Bounds(), draw.Src, &draw.Options{DstMask: round(coverSize, coverSize, coverRadius)})
	}
	w, h := float64(dst.Bounds().Dx()), float64(dst.Bounds().Dy())
	cols, rows := int(w*1.2/pitch)+1, int(h*2/pitch)+1 // past the edges, so the tilt shows no empty corners
	left, top := (w-float64(cols*pitch))/2, (h-float64(rows*pitch))/2-pitch/4
	sin, cos := math.Sincos(tilt)
	for col := range cols {
		for row := range rows {
			x, y := left+float64(col*pitch)-w/2, top+float64(row*pitch)-h/2
			if col%2 == 1 {
				y += pitch / 2
			}
			t := tiles[(col*rows+row)%len(tiles)]
			draw.BiLinear.Transform(dst, f64.Aff3{cos, -sin, cos*x - sin*y + w/2, sin, cos, sin*x + cos*y + h/2}, t, t.Bounds(), draw.Over, nil)
		}
	}
}

func (c Card) photo(dst *image.RGBA) error {
	const ring = photoSize + 2*photoBorder
	at := image.Rect(0, 0, ring, ring).Add(image.Pt(margin-photoBorder, Height-margin-photoSize-photoBorder))
	fill(dst, at, white, round(ring, ring, ring/2))
	at = at.Inset(photoBorder)
	mask := round(photoSize, photoSize, photoSize/2)
	if c.Photo != nil {
		img := image.NewRGBA(image.Rect(0, 0, photoSize, photoSize))
		draw.CatmullRom.Scale(img, img.Bounds(), c.Photo, c.Photo.Bounds(), draw.Src, nil)
		draw.DrawMask(dst, at, img, image.Point{}, mask, image.Point{}, draw.Over)
		return nil
	}
	fill(dst, at, accent, mask)
	first := string([]rune(cmp.Or(c.Name, "P"))[:1])
	face, err := faceFor(first, photoSize*.5)
	if err != nil {
		return err
	}
	b, _ := font.BoundString(face, first)
	write(dst, face, white, at.Min.X+(photoSize-(b.Max.X-b.Min.X).Round())/2-b.Min.X.Round(), at.Min.Y+(photoSize-(b.Max.Y-b.Min.Y).Round())/2-b.Min.Y.Round(), first)
	return nil
}

func (c Card) words(dst *image.RGBA) error {
	small, err := faceFor(c.Site, 28)
	if err != nil {
		return err
	}
	x := Width - margin - font.MeasureString(small, c.Site).Round()
	write(dst, small, white, x, lineBase, c.Site)
	logo, err := png.Decode(bytes.NewReader(mark))
	if err != nil {
		return err
	}
	w := logoHeight * logo.Bounds().Dx() / logo.Bounds().Dy()
	x -= w + 14
	draw.CatmullRom.Scale(dst, image.Rect(0, 0, w, logoHeight).Add(image.Pt(x, lineBase-10-logoHeight/2)), logo, logo.Bounds(), draw.Over, nil)
	if small, err = faceFor(c.Line, 28); err != nil {
		return err
	}
	write(dst, small, grey, textLeft, lineBase, fit(small, c.Line, x-textLeft-32))
	size := 92.0
	for {
		face, err := faceFor(c.Name, size)
		if err != nil {
			return err
		}
		if size -= 4; size > 40 && font.MeasureString(face, c.Name).Round() > Width-margin-textLeft {
			continue
		}
		write(dst, face, white, textLeft, nameBase, fit(face, c.Name, Width-margin-textLeft))
		return nil
	}
}

// faceFor is the headline font from 40 pixels up, unless it lacks a letter of the text.
// ponytail: letters neither font has (Chinese, Japanese, emoji) come out as boxes; add a font for them when someone needs it.
func faceFor(text string, size float64) (font.Face, error) {
	for _, raw := range [][]byte{headFont, textFont} {
		f, err := opentype.Parse(raw)
		if err != nil {
			return nil, err
		}
		face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72})
		if err != nil {
			return nil, err
		}
		if last := &raw[0] == &textFont[0]; last || size >= 40 && has(face, text) {
			return face, nil
		}
	}
	return nil, nil // not reached: the last font always does
}

func has(face font.Face, text string) bool {
	for _, r := range text {
		if _, ok := face.GlyphAdvance(r); !ok {
			return false
		}
	}
	return true
}

func fit(face font.Face, text string, width int) string {
	r := []rune(text)
	for n := len(r); n > 0; n-- {
		cut := string(r[:n])
		if n < len(r) {
			cut += "…"
		}
		if font.MeasureString(face, cut).Round() <= width {
			return cut
		}
	}
	return ""
}

func write(dst draw.Image, face font.Face, c color.Color, x, y int, text string) {
	d := font.Drawer{Dst: dst, Src: image.NewUniform(c), Face: face, Dot: fixed.P(x, y)}
	d.DrawString(text)
}
