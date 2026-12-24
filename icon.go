package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"strconv"
)

// The numbers of the tray icon, seven rows of five dots each.
var digits = map[rune][7]string{
	'0': {" ### ", "#   #", "#   #", "#   #", "#   #", "#   #", " ### "}, '1': {"  #  ", " ##  ", "  #  ", "  #  ", "  #  ", "  #  ", " ### "},
	'2': {" ### ", "#   #", "    #", "  ## ", " #   ", "#    ", "#####"}, '3': {" ### ", "#   #", "    #", "  ## ", "    #", "#   #", " ### "},
	'4': {"   # ", "  ## ", " # # ", "#  # ", "#####", "   # ", "   # "}, '5': {"#####", "#    ", "#### ", "    #", "    #", "#   #", " ### "},
	'6': {" ### ", "#    ", "#    ", "#### ", "#   #", "#   #", " ### "}, '7': {"#####", "    #", "   # ", "  #  ", "  #  ", "  #  ", "  #  "},
	'8': {" ### ", "#   #", "#   #", " ### ", "#   #", "#   #", " ### "}, '9': {" ### ", "#   #", "#   #", " ####", "    #", "    #", " ### "},
}

// drawIcon is the Windows icon as a PNG: the pulse, or how many sessions need the person.
func drawIcon(count int) []byte {
	const side = 32
	picture := image.NewNRGBA(image.Rect(0, 0, side, side))
	paint := func(ink color.NRGBA, cover func(x, y float64) float64) { // cover says how much of a dot is inside the shape
		for i := range side * side {
			x, y := i%side, i/side
			share := math.Min(1, math.Max(0, cover(float64(x)+.5, float64(y)+.5)))
			under := picture.NRGBAAt(x, y)
			below := float64(under.A) / 255 * (1 - share)
			mix := func(a, b uint8) uint8 {
				if share+below == 0 {
					return 0
				}
				return uint8((float64(a)*share + float64(b)*below) / (share + below))
			}
			picture.SetNRGBA(x, y, color.NRGBA{mix(ink.R, under.R), mix(ink.G, under.G), mix(ink.B, under.B), uint8((share + below) * 255)})
		}
	}
	round := func(radius float64) func(x, y float64) float64 {
		return func(x, y float64) float64 {
			dx, dy := math.Max(0, math.Abs(x-side/2)-(side/2-radius)), math.Max(0, math.Abs(y-side/2)-(side/2-radius))
			return radius - math.Hypot(dx, dy) + .5
		}
	}
	if count == 0 {
		paint(color.NRGBA{18, 121, 90, 255}, round(10))
		line := [][2]float64{{7, 16}, {11, 16}, {14, 9}, {18, 23}, {21, 16}, {25, 16}}
		paint(color.NRGBA{255, 255, 255, 255}, func(x, y float64) float64 {
			near := math.Inf(1)
			for i := range len(line) - 1 {
				ax, ay, bx, by := line[i][0], line[i][1], line[i+1][0], line[i+1][1]
				t := math.Min(1, math.Max(0, ((x-ax)*(bx-ax)+(y-ay)*(by-ay))/((bx-ax)*(bx-ax)+(by-ay)*(by-ay))))
				near = math.Min(near, math.Hypot(x-ax-t*(bx-ax), y-ay-t*(by-ay)))
			}
			return 1.7 - near
		})
	} else {
		paint(color.NRGBA{234, 179, 8, 255}, round(16))
		text, size := strconv.Itoa(min(count, 99)), 3
		if len(text) > 1 {
			size = 2
		}
		left, top := (side-(len(text)*6-1)*size)/2, (side-7*size)/2
		for i, digit := range text {
			for row, dots := range digits[digit] {
				for column, dot := range dots {
					if dot != '#' {
						continue
					}
					for d := range size * size {
						picture.SetNRGBA(left+(i*6+column)*size+d%size, top+row*size+d/size, color.NRGBA{31, 31, 30, 255})
					}
				}
			}
		}
	}
	var file bytes.Buffer
	png.Encode(&file, picture)
	return file.Bytes()
}
