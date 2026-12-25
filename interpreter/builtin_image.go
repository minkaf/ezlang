package interpreter

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// Image is a picture: a grid of pixels. It's shared like a list, and the
// image_ verbs change it in place (design.md §10). NRGBA keeps colors as
// they're written (not premultiplied by their alpha), so a pixel that's set
// is read back the same.
type Image struct {
	pixels *image.NRGBA
}

func (*Image) TypeName() string { return "image" }

func (img *Image) width() int  { return img.pixels.Bounds().Dx() }
func (img *Image) height() int { return img.pixels.Bounds().Dy() }

// The image_ family: pictures (design.md §10). Only Go's standard library.
func imageBuiltins() []*Builtin {
	imageParam := Param{Name: "image", Doc: "the image"}
	xParam := Param{Name: "x", Doc: "how far from the left, starting at 0"}
	yParam := Param{Name: "y", Doc: "how far from the top, starting at 0"}
	colorParam := Param{Name: "color", Doc: `a color: a name like "red", or hex like "#ff8800"`}

	return []*Builtin{
		{
			Name: "image_new",
			Doc:  "Makes a new image, all one color.",
			Params: []Param{
				{Name: "width", Doc: "how many pixels across"},
				{Name: "height", Doc: "how many pixels down"},
				{Name: "color", Doc: "the color it starts with", Default: String{Text: "white"}},
			},
			Example: "canvas = image_new(80, 40, color = \"black\")\ncmd_print image_size(canvas)",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				width, err := imageDimension("image_new", "width", args[0])
				if err != nil {
					return nil, err
				}
				height, err := imageDimension("image_new", "height", args[1])
				if err != nil {
					return nil, err
				}
				fill, err := imageColor("image_new", "color", args[2])
				if err != nil {
					return nil, err
				}
				pixels := image.NewNRGBA(image.Rect(0, 0, width, height))
				draw.Draw(pixels, pixels.Bounds(), image.NewUniform(fill), image.Point{}, draw.Src)
				return &Image{pixels: pixels}, nil
			},
		},
		{
			Name:    "image_load",
			CanFail: true,
			Doc:     "Loads a picture from a file: PNG, JPEG or GIF (its first frame).",
			Params:  []Param{{Name: "path", Doc: "the picture's file"}},
			Example: "picture = attempt image_load(\"cat.png\") else image_new(10, 10)\ncmd_print image_size(picture)",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				path, err := asText("image_load", "path", args[0])
				if err != nil {
					return nil, err
				}
				file, err := os.Open(path)
				if err != nil {
					return nil, fileProblem(err, path)
				}
				defer func() { _ = file.Close() }()
				decoded, _, err := image.Decode(file)
				if err != nil {
					return nil, failed("%q isn't a picture ezlang can read (PNG, JPEG and GIF work)", path)
				}
				pixels := image.NewNRGBA(image.Rect(0, 0, decoded.Bounds().Dx(), decoded.Bounds().Dy()))
				draw.Draw(pixels, pixels.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
				return &Image{pixels: pixels}, nil
			},
		},
		{
			Name:    "image_save",
			CanFail: true,
			Doc:     "Saves an image in a file. The file's name says how: .png, .jpg (or .jpeg), or .gif.",
			Params: []Param{
				imageParam,
				{Name: "path", Doc: "the file to save it in"},
				{Name: "quality", Doc: "for .jpg: from 1 (small, rough) to 100 (big, sharp)", Default: Number{Int: 90}},
			},
			Example: "canvas = image_new(4, 4, color = \"red\")\nattempt image_save canvas, \"red.png\" else null\nattempt file_delete \"red.png\" else null",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				img, err := asImage("image_save", args[0])
				if err != nil {
					return nil, err
				}
				path, err := asText("image_save", "path", args[1])
				if err != nil {
					return nil, err
				}
				quality, err := asWhole("image_save", "quality", args[2])
				if err != nil {
					return nil, err
				}
				if quality < 1 || quality > 100 {
					return nil, fmt.Errorf("image_save: quality is from 1 to 100, but got %d", quality)
				}
				kind := strings.ToLower(filepath.Ext(path))
				if kind != ".png" && kind != ".jpg" && kind != ".jpeg" && kind != ".gif" {
					return nil, fmt.Errorf("image_save can save .png, .jpg and .gif files, but %q is none of these", path)
				}
				file, err := os.Create(path)
				if err != nil {
					return nil, fileProblem(err, path)
				}
				switch kind {
				case ".png":
					err = png.Encode(file, img.pixels)
				case ".gif":
					err = gif.Encode(file, img.pixels, nil)
				default:
					err = jpeg.Encode(file, img.pixels, &jpeg.Options{Quality: int(quality)})
				}
				if closeErr := file.Close(); err == nil {
					err = closeErr
				}
				if err != nil {
					return nil, failed("couldn't save %q: %v", path, err)
				}
				return Null{}, nil
			},
		},
		{
			Name:    "image_size",
			Doc:     "How big an image is: size.width and size.height, in pixels.",
			Params:  []Param{imageParam},
			Example: "size = image_size(image_new(80, 40))\ncmd_print \"${size.width} by ${size.height}\"",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				img, err := asImage("image_size", args[0])
				if err != nil {
					return nil, err
				}
				return &Data{Group: in.sizeGroup, Values: []Value{Number{Int: int64(img.width())}, Number{Int: int64(img.height())}}}, nil
			},
		},
		{
			Name:    "image_get_pixel",
			Doc:     "The color of one pixel, as hex text: \"#ff8800\" (or \"#ff880080\" if it's not fully opaque).",
			Params:  []Param{imageParam, xParam, yParam},
			Example: "canvas = image_new(10, 10, color = \"blue\")\ncmd_print image_get_pixel(canvas, x = 0, y = 0)",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				img, x, y, err := imageAndPosition("image_get_pixel", args)
				if err != nil {
					return nil, err
				}
				c := img.pixels.NRGBAAt(x, y)
				hex := fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
				if c.A != 255 {
					hex += fmt.Sprintf("%02x", c.A)
				}
				return String{Text: hex}, nil
			},
		},
		{
			Name:    "image_set_pixel",
			Doc:     "Changes the color of one pixel.",
			Params:  []Param{imageParam, xParam, yParam, colorParam},
			Example: "canvas = image_new(10, 10)\nimage_set_pixel canvas, x = 3, y = 4, color = \"red\"\ncmd_print image_get_pixel(canvas, x = 3, y = 4)",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				img, x, y, err := imageAndPosition("image_set_pixel", args)
				if err != nil {
					return nil, err
				}
				c, err := imageColor("image_set_pixel", "color", args[3])
				if err != nil {
					return nil, err
				}
				img.pixels.SetNRGBA(x, y, c)
				return Null{}, nil
			},
		},
		{
			Name: "image_resize",
			Doc: "Makes the image bigger or smaller. Give the width, the height, or both; " +
				"with only one, the other follows, so the picture keeps its shape. " +
				"smooth = false keeps pixel art sharp.",
			Params: []Param{
				imageParam,
				{Name: "width", Doc: "the new width in pixels", Default: Null{}},
				{Name: "height", Doc: "the new height in pixels", Default: Null{}},
				{Name: "smooth", Doc: "true blends pixels (for photos); false copies the nearest one (for pixel art)", Default: Boolean{Value: true}},
			},
			Example: "canvas = image_new(100, 50)\nimage_resize canvas, width = 20\ncmd_print image_size(canvas)\n" +
				"sprite = image_new(8, 8)\nimage_resize sprite, width = 64, smooth = false",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				img, err := asImage("image_resize", args[0])
				if err != nil {
					return nil, err
				}
				_, noWidth := args[1].(Null)
				_, noHeight := args[2].(Null)
				if noWidth && noHeight {
					return nil, fmt.Errorf("image_resize needs a width, a height, or both")
				}
				width, height := 0, 0
				if !noWidth {
					if width, err = imageDimension("image_resize", "width", args[1]); err != nil {
						return nil, err
					}
				}
				if !noHeight {
					if height, err = imageDimension("image_resize", "height", args[2]); err != nil {
						return nil, err
					}
				}
				if noHeight {
					height = max(1, int(math.Round(float64(width)*float64(img.height())/float64(img.width()))))
				}
				if noWidth {
					width = max(1, int(math.Round(float64(height)*float64(img.width())/float64(img.height()))))
				}
				smooth, isBoolean := args[3].(Boolean)
				if !isBoolean {
					return nil, wrongType("image_resize", "smooth", "true or false", args[3])
				}
				if smooth.Value {
					img.pixels = resized(img.pixels, width, height)
				} else {
					img.pixels = resizedSharp(img.pixels, width, height)
				}
				return Null{}, nil
			},
		},
		{
			Name: "image_crop",
			Doc:  "Cuts the image down to a rectangle of it.",
			Params: []Param{
				imageParam, xParam, yParam,
				{Name: "width", Doc: "how wide the part to keep is"},
				{Name: "height", Doc: "how high the part to keep is"},
			},
			Example: "canvas = image_new(100, 50)\nimage_crop canvas, x = 10, y = 10, width = 30, height = 20\ncmd_print image_size(canvas)",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				img, area, err := imageAndRectangle("image_crop", args)
				if err != nil {
					return nil, err
				}
				cropped := image.NewNRGBA(image.Rect(0, 0, area.Dx(), area.Dy()))
				draw.Draw(cropped, cropped.Bounds(), img.pixels, area.Min, draw.Src)
				img.pixels = cropped
				return Null{}, nil
			},
		},
		{
			Name: "image_rotate",
			Doc:  "Turns the image clockwise, by 90, 180 or 270 degrees.",
			Params: []Param{
				imageParam,
				{Name: "degrees", Doc: "how far to turn: 90, 180 or 270 (negative turns the other way)", Default: Number{Int: 90}},
			},
			Example: "canvas = image_new(100, 50)\nimage_rotate canvas, 90\ncmd_print image_size(canvas)",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				img, err := asImage("image_rotate", args[0])
				if err != nil {
					return nil, err
				}
				degrees, err := asWhole("image_rotate", "degrees", args[1])
				if err != nil {
					return nil, err
				}
				if degrees%90 != 0 {
					return nil, fmt.Errorf("image_rotate turns by 90, 180 or 270 degrees, but got %d", degrees)
				}
				for range ((degrees/90)%4 + 4) % 4 {
					img.pixels = turnedClockwise(img.pixels)
				}
				return Null{}, nil
			},
		},
		{
			Name: "image_flip",
			Doc:  "Mirrors the image: \"horizontal\" swaps left and right, \"vertical\" swaps top and bottom.",
			Params: []Param{
				imageParam,
				{Name: "direction", Doc: "\"horizontal\" or \"vertical\"", Default: String{Text: "horizontal"}},
			},
			Example: "canvas = image_new(10, 10)\nimage_flip canvas, \"vertical\"",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				img, err := asImage("image_flip", args[0])
				if err != nil {
					return nil, err
				}
				direction, err := asText("image_flip", "direction", args[1])
				if err != nil {
					return nil, err
				}
				if direction != "horizontal" && direction != "vertical" {
					return nil, fmt.Errorf("image_flip: the direction is \"horizontal\" or \"vertical\", but got %q", direction)
				}
				w, h := img.width(), img.height()
				flipped := image.NewNRGBA(image.Rect(0, 0, w, h))
				for y := range h {
					for x := range w {
						if direction == "horizontal" {
							flipped.SetNRGBA(w-1-x, y, img.pixels.NRGBAAt(x, y))
						} else {
							flipped.SetNRGBA(x, h-1-y, img.pixels.NRGBAAt(x, y))
						}
					}
				}
				img.pixels = flipped
				return Null{}, nil
			},
		},
		{
			Name:    "image_grayscale",
			Aliases: []string{"image_greyscale"},
			Doc:     "Turns the image into shades of gray.",
			Params:  []Param{imageParam},
			Example: "canvas = image_new(10, 10, color = \"red\")\nimage_grayscale canvas\ncmd_print image_get_pixel(canvas, x = 0, y = 0)",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				img, err := asImage("image_grayscale", args[0])
				if err != nil {
					return nil, err
				}
				for y := range img.height() {
					for x := range img.width() {
						c := img.pixels.NRGBAAt(x, y)
						// How bright each color looks to people: green the most, blue the least.
						gray := uint8(math.Round(0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)))
						img.pixels.SetNRGBA(x, y, color.NRGBA{R: gray, G: gray, B: gray, A: c.A})
					}
				}
				return Null{}, nil
			},
		},
		{
			Name:    "image_fill",
			Doc:     "Paints the whole image one color.",
			Params:  []Param{imageParam, colorParam},
			Example: "canvas = image_new(10, 10)\nimage_fill canvas, \"#336699\"",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				img, err := asImage("image_fill", args[0])
				if err != nil {
					return nil, err
				}
				c, err := imageColor("image_fill", "color", args[1])
				if err != nil {
					return nil, err
				}
				draw.Draw(img.pixels, img.pixels.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
				return Null{}, nil
			},
		},
		{
			Name: "image_draw_rectangle",
			Doc:  "Draws a rectangle: filled in, or (filled = false) only its outline.",
			Params: []Param{
				imageParam, xParam, yParam,
				{Name: "width", Doc: "how wide"},
				{Name: "height", Doc: "how high"},
				colorParam,
				{Name: "filled", Doc: "false for only the outline", Default: Boolean{Value: true}},
			},
			Example: "canvas = image_new(40, 20)\nimage_draw_rectangle canvas, x = 5, y = 5, width = 10, height = 6, color = \"green\"",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				img, area, err := imageAndRectangle("image_draw_rectangle", args)
				if err != nil {
					return nil, err
				}
				c, err := imageColor("image_draw_rectangle", "color", args[5])
				if err != nil {
					return nil, err
				}
				filled, isBoolean := args[6].(Boolean)
				if !isBoolean {
					return nil, wrongType("image_draw_rectangle", "filled", "true or false", args[6])
				}
				paint := image.NewUniform(c)
				if filled.Value {
					draw.Draw(img.pixels, area, paint, image.Point{}, draw.Over)
					return Null{}, nil
				}
				for _, side := range []image.Rectangle{
					image.Rect(area.Min.X, area.Min.Y, area.Max.X, area.Min.Y+1), // top
					image.Rect(area.Min.X, area.Max.Y-1, area.Max.X, area.Max.Y), // bottom
					image.Rect(area.Min.X, area.Min.Y, area.Min.X+1, area.Max.Y), // left
					image.Rect(area.Max.X-1, area.Min.Y, area.Max.X, area.Max.Y), // right
				} {
					draw.Draw(img.pixels, side, paint, image.Point{}, draw.Over)
				}
				return Null{}, nil
			},
		},
		{
			Name: "image_draw_line",
			Doc:  "Draws a straight line from one point to another, both ends included.",
			Params: []Param{
				imageParam,
				{Name: "x1", Aliases: []string{"from_x"}, Doc: "where it starts, from the left"},
				{Name: "y1", Aliases: []string{"from_y"}, Doc: "where it starts, from the top"},
				{Name: "x2", Aliases: []string{"to_x"}, Doc: "where it ends, from the left"},
				{Name: "y2", Aliases: []string{"to_y"}, Doc: "where it ends, from the top"},
				colorParam,
				{Name: "thickness", Doc: "how thick, in pixels", Default: Number{Int: 1}},
			},
			Example: "canvas = image_new(40, 20)\nimage_draw_line canvas, from_x = 0, from_y = 0, to_x = 39, to_y = 19, color = \"red\"",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				img, err := asImage("image_draw_line", args[0])
				if err != nil {
					return nil, err
				}
				var ends [4]int
				for i, name := range []string{"from_x (or x1)", "from_y (or y1)", "to_x (or x2)", "to_y (or y2)"} {
					n, err := asWhole("image_draw_line", name, args[1+i])
					if err != nil {
						return nil, err
					}
					if n < -1_000_000 || n > 1_000_000 {
						return nil, fmt.Errorf("image_draw_line needs %s from -1000000 to 1000000, but got %d", name, n)
					}
					ends[i] = int(n)
				}
				c, err := imageColor("image_draw_line", "color", args[5])
				if err != nil {
					return nil, err
				}
				thickness, err := asWhole("image_draw_line", "thickness", args[6])
				if err != nil {
					return nil, err
				}
				if thickness < 1 || thickness > 1000 {
					return nil, fmt.Errorf("image_draw_line needs a thickness from 1 to 1000, but got %d", thickness)
				}
				// Bresenham's line: step along the longer direction one pixel
				// at a time, and move along the other when the error adds up.
				// A thick line is a square of that size at every point.
				x, y, toX, toY := ends[0], ends[1], ends[2], ends[3]
				dx, dy := abs(toX-x), -abs(toY-y)
				stepX, stepY := 1, 1
				if x > toX {
					stepX = -1
				}
				if y > toY {
					stepY = -1
				}
				half := int(thickness-1) / 2
				paint := image.NewUniform(c)
				for errSum := dx + dy; ; {
					dot := image.Rect(x-half, y-half, x-half+int(thickness), y-half+int(thickness))
					draw.Draw(img.pixels, dot, paint, image.Point{}, draw.Over)
					if x == toX && y == toY {
						break
					}
					e2 := 2 * errSum
					if e2 >= dy {
						errSum += dy
						x += stepX
					}
					if e2 <= dx {
						errSum += dx
						y += stepY
					}
				}
				return Null{}, nil
			},
		},
		{
			Name: "image_draw_circle",
			Doc:  "Draws a circle around a center point: filled in, or (filled = false) only its outline.",
			Params: []Param{
				imageParam,
				{Name: "x", Aliases: []string{"center_x"}, Doc: "the center, from the left"},
				{Name: "y", Aliases: []string{"center_y"}, Doc: "the center, from the top"},
				{Name: "radius", Doc: "how far the edge is from the center, in pixels"},
				colorParam,
				{Name: "filled", Doc: "false for only the outline", Default: Boolean{Value: true}},
			},
			Example: "canvas = image_new(40, 40)\nimage_draw_circle canvas, x = 20, y = 20, radius = 10, color = \"yellow\"",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				img, err := asImage("image_draw_circle", args[0])
				if err != nil {
					return nil, err
				}
				centerX, err := asWhole("image_draw_circle", "center_x (or x)", args[1])
				if err != nil {
					return nil, err
				}
				centerY, err := asWhole("image_draw_circle", "center_y (or y)", args[2])
				if err != nil {
					return nil, err
				}
				radius, err := asWhole("image_draw_circle", "radius", args[3])
				if err != nil {
					return nil, err
				}
				if radius < 0 || radius > 50000 {
					return nil, fmt.Errorf("image_draw_circle needs a radius from 0 to 50000, but got %d", radius)
				}
				c, err := imageColor("image_draw_circle", "color", args[4])
				if err != nil {
					return nil, err
				}
				filled, isBoolean := args[5].(Boolean)
				if !isBoolean {
					return nil, wrongType("image_draw_circle", "filled", "true or false", args[5])
				}
				// Every pixel whose middle is within the radius (plus half a
				// pixel, so the edge looks round) is in the circle. The
				// outline is the pixels of the circle with a neighbour outside it.
				r := float64(radius) + 0.5
				inside := func(dx, dy int) bool {
					return float64(dx*dx+dy*dy) <= r*r
				}
				// Only the part inside the image is looked at, so a huge circle
				// on a small image is still quick.
				cx, cy, rr := int(centerX), int(centerY), int(radius)
				bounds := img.pixels.Rect
				for dy := max(-rr, bounds.Min.Y-cy); dy <= min(rr, bounds.Max.Y-1-cy); dy++ {
					for dx := max(-rr, bounds.Min.X-cx); dx <= min(rr, bounds.Max.X-1-cx); dx++ {
						if !inside(dx, dy) {
							continue
						}
						edge := !inside(dx+1, dy) || !inside(dx-1, dy) || !inside(dx, dy+1) || !inside(dx, dy-1)
						if (filled.Value || edge) && image.Pt(cx+dx, cy+dy).In(img.pixels.Rect) {
							img.pixels.SetNRGBA(cx+dx, cy+dy, c)
						}
					}
				}
				return Null{}, nil
			},
		},
		{
			Name: "image_paste",
			Doc:  "Puts another image on top of this one, with its top left corner at x, y. See-through parts stay see-through.",
			Params: []Param{
				imageParam,
				{Name: "other", Doc: "the image to put on top"},
				{Name: "x", Doc: "where its left edge goes", Default: Number{Int: 0}},
				{Name: "y", Doc: "where its top edge goes", Default: Number{Int: 0}},
			},
			Example: "canvas = image_new(40, 20)\nstamp = image_new(5, 5, color = \"red\")\nimage_paste canvas, stamp, x = 2, y = 3",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				img, err := asImage("image_paste", args[0])
				if err != nil {
					return nil, err
				}
				other, err := asImage("image_paste", args[1])
				if err != nil {
					return nil, err
				}
				x, err := asWhole("image_paste", "x", args[2])
				if err != nil {
					return nil, err
				}
				y, err := asWhole("image_paste", "y", args[3])
				if err != nil {
					return nil, err
				}
				at := image.Rect(int(x), int(y), int(x)+other.width(), int(y)+other.height())
				draw.Draw(img.pixels, at, other.pixels, image.Point{}, draw.Over)
				return Null{}, nil
			},
		},
		{
			Name: "image_show",
			Doc: "Draws the image in the terminal, two pixels per character, shrunk to fit. " +
				"It needs a terminal with colors (in a file, it only says it can't).",
			Params: []Param{
				imageParam,
				{Name: "width", Doc: "how many characters wide (if left out: the image's width, at most the terminal's)", Default: Null{}},
			},
			Example: "canvas = image_new(20, 10, color = \"orange\")\nimage_show canvas",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				img, err := asImage("image_show", args[0])
				if err != nil {
					return nil, err
				}
				if !in.Terminal || in.NoColor {
					fmt.Fprintf(in.out, "(an image of %d by %d pixels: image_show draws it only in a terminal with colors)\n", img.width(), img.height())
					return Null{}, nil
				}
				width := img.width()
				if _, given := args[1].(Null); !given {
					if width, err = imageDimension("image_show", "width", args[1]); err != nil {
						return nil, err
					}
				}
				if in.TerminalSize != nil {
					if columns, _, ok := in.TerminalSize(); ok {
						width = min(width, columns)
					}
				}
				height := max(2, int(math.Round(float64(width)*float64(img.height())/float64(img.width()))))
				small := resized(img.pixels, width, height+height%2)
				for y := 0; y < small.Bounds().Dy(); y += 2 {
					var line strings.Builder
					for x := range width {
						top, bottom := small.NRGBAAt(x, y), small.NRGBAAt(x, y+1)
						line.WriteString(in.colorCode(rgb{int(top.R), int(top.G), int(top.B)}, false))
						line.WriteString(in.colorCode(rgb{int(bottom.R), int(bottom.G), int(bottom.B)}, true))
						line.WriteString("▀") // the top half is one pixel, the background the other
					}
					fmt.Fprintln(in.out, line.String()+resetStyle)
				}
				return Null{}, nil
			},
		},
	}
}

func asImage(builtin string, value Value) (*Image, error) {
	if img, isImage := value.(*Image); isImage {
		return img, nil
	}
	return nil, wrongType(builtin, "image", "an image (from image_new or image_load)", value)
}

// imageDimension checks a width or height: a whole number from 1 to 50000.
func imageDimension(builtin, param string, value Value) (int, error) {
	n, err := asWhole(builtin, param, value)
	if err != nil {
		return 0, err
	}
	if n < 1 || n > 50000 {
		return 0, fmt.Errorf("%s: the %s must be from 1 to 50000 pixels, but got %d", builtin, param, n)
	}
	return int(n), nil
}

func imageColor(builtin, param string, value Value) (color.NRGBA, error) {
	c, err := parseColor(builtin, param, value)
	if err != nil {
		return color.NRGBA{}, err
	}
	return color.NRGBA{R: uint8(c.r), G: uint8(c.g), B: uint8(c.b), A: 255}, nil
}

// imageAndPosition reads the image, x and y of a pixel builtin, and checks
// the pixel is in the image.
func imageAndPosition(builtin string, args []Value) (*Image, int, int, error) {
	img, err := asImage(builtin, args[0])
	if err != nil {
		return nil, 0, 0, err
	}
	x, err := asWhole(builtin, "x", args[1])
	if err != nil {
		return nil, 0, 0, err
	}
	y, err := asWhole(builtin, "y", args[2])
	if err != nil {
		return nil, 0, 0, err
	}
	if x < 0 || y < 0 || x >= int64(img.width()) || y >= int64(img.height()) {
		return nil, 0, 0, fmt.Errorf("%s: the pixel x = %d, y = %d isn't in the image (it's %d by %d, so x goes from 0 to %d, y from 0 to %d)",
			builtin, x, y, img.width(), img.height(), img.width()-1, img.height()-1)
	}
	return img, int(x), int(y), nil
}

// imageAndRectangle reads the image, x, y, width and height of a rectangle
// builtin, and checks the rectangle is inside the image.
func imageAndRectangle(builtin string, args []Value) (*Image, image.Rectangle, error) {
	img, x, y, err := imageAndPosition(builtin, args)
	if err != nil {
		return nil, image.Rectangle{}, err
	}
	width, err := imageDimension(builtin, "width", args[3])
	if err != nil {
		return nil, image.Rectangle{}, err
	}
	height, err := imageDimension(builtin, "height", args[4])
	if err != nil {
		return nil, image.Rectangle{}, err
	}
	area := image.Rect(x, y, x+width, y+height)
	if !area.In(img.pixels.Bounds()) {
		return nil, image.Rectangle{}, fmt.Errorf("%s: the rectangle goes past the edge of the image (it's %d by %d)",
			builtin, img.width(), img.height())
	}
	return img, area, nil
}

// resized makes a resized copy. Shrinking averages the pixels each new pixel
// covers (so a photo doesn't turn into noise); growing blends the nearest
// four (bilinear).
func resized(src *image.NRGBA, width, height int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	scaleX, scaleY := float64(sw)/float64(width), float64(sh)/float64(height)

	for y := range height {
		for x := range width {
			var sum [4]float64
			count := 0.0
			if scaleX > 1 || scaleY > 1 {
				// the box of source pixels this pixel covers
				x0, x1 := int(float64(x)*scaleX), max(int(float64(x+1)*scaleX), int(float64(x)*scaleX)+1)
				y0, y1 := int(float64(y)*scaleY), max(int(float64(y+1)*scaleY), int(float64(y)*scaleY)+1)
				for sy := y0; sy < min(y1, sh); sy++ {
					for sx := x0; sx < min(x1, sw); sx++ {
						c := src.NRGBAAt(sx, sy)
						sum[0], sum[1], sum[2], sum[3] = sum[0]+float64(c.R), sum[1]+float64(c.G), sum[2]+float64(c.B), sum[3]+float64(c.A)
						count++
					}
				}
			} else {
				fx := math.Max(0, (float64(x)+0.5)*scaleX-0.5)
				fy := math.Max(0, (float64(y)+0.5)*scaleY-0.5)
				x0, y0 := int(fx), int(fy)
				x1, y1 := min(x0+1, sw-1), min(y0+1, sh-1)
				tx, ty := fx-float64(x0), fy-float64(y0)
				for _, corner := range []struct {
					x, y   int
					weight float64
				}{{x0, y0, (1 - tx) * (1 - ty)}, {x1, y0, tx * (1 - ty)}, {x0, y1, (1 - tx) * ty}, {x1, y1, tx * ty}} {
					c := src.NRGBAAt(corner.x, corner.y)
					sum[0] += float64(c.R) * corner.weight
					sum[1] += float64(c.G) * corner.weight
					sum[2] += float64(c.B) * corner.weight
					sum[3] += float64(c.A) * corner.weight
				}
				count = 1
			}
			dst.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(sum[0] / count)), G: uint8(math.Round(sum[1] / count)),
				B: uint8(math.Round(sum[2] / count)), A: uint8(math.Round(sum[3] / count)),
			})
		}
	}
	return dst
}

// turnedClockwise is the image turned a quarter turn to the right.
func turnedClockwise(src *image.NRGBA) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, h, w))
	for y := range h {
		for x := range w {
			dst.SetNRGBA(h-1-y, x, src.NRGBAAt(x, y))
		}
	}
	return dst
}

// resizedSharp makes a resized copy where every new pixel is the nearest old
// one, with no blending: pixel art stays sharp (an 8 by 8 sprite made 64 by
// 64 is made of clean 8 by 8 blocks).
func resizedSharp(src *image.NRGBA, width, height int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	for y := range height {
		sy := y * sh / height
		for x := range width {
			dst.SetNRGBA(x, y, src.NRGBAAt(x*sw/width, sy))
		}
	}
	return dst
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
