package brand

import (
	bytes "bytes"
	base64 "encoding/base64"
	binary "encoding/binary"
	fmt "fmt"
	image "image"
	color "image/color"
	png "image/png"
	strings "strings"

	xdraw "golang.org/x/image/draw"
	vector "golang.org/x/image/vector"
)

// The icon is drawn in a 1000-unit square, then scaled to each size, so the
// SVG and the PNGs come from the same shapes.
const canvas = 1000

// step is one piece of a path: M, L, Q or C, with its points.
type step struct {
	op     byte
	points []float32
}

type path []step

// quarter is how far a quarter circle's cubic handles reach, for a radius of 1.
const quarter = 0.5523

// The four card colors, as in static/css/table.css, clockwise from the top
// left, then the disc and the U on it.
var tilePaints = [4]string{ "#cf3341" , "#f2b61d" , "#1d8a54" , "#2767cc" }

const (
	discPaint   = "#fffaf0"
	letterPaint = "#23283a"
)

// layer is one shape of the icon and its color.
type layer struct {
	paint string
	shape path
}

// layers is the icon, bottom first: four color tiles, a pale disc and a U.
// rounded false leaves the corners square, for the home-screen icon, which
// the phone rounds itself.
func layers( rounded bool ) ( result []layer ) {
	for index , paint := range tilePaints {
		result = append( result , layer{ paint , tile( index , rounded ) } )
	}
	result = append( result , layer{ discPaint , disc( 500 , 500 , 320 ) } , layer{ letterPaint , letterU() } )
	return
}

// tile is one quarter of the square, turned clockwise from the top left, with
// its outer corner rounded.
func tile( turns int , rounded bool ) ( result path ) {
	const half = canvas / 2
	const radius = 230
	const handle = radius * ( 1 - quarter )
	result = path{
		{ 'M' , []float32{ half , half } } , { 'L' , []float32{ 0 , half } },
		{ 'L' , []float32{ 0 , 0 } } , { 'L' , []float32{ half , 0 } },
	}
	if rounded {
		result = path{
			{ 'M' , []float32{ half , half } } , { 'L' , []float32{ 0 , half } },
			{ 'L' , []float32{ 0 , radius } },
			{ 'C' , []float32{ 0 , handle , handle , 0 , radius , 0 } },
			{ 'L' , []float32{ half , 0 } },
		}
	}
	for _ , piece := range result {
		for at := 0 ; at < len( piece.points ) ; at += 2 {
			for turn := 0 ; turn < turns ; turn++ {
				piece.points[ at ] , piece.points[ at + 1 ] = canvas - piece.points[ at + 1 ] , piece.points[ at ]
			}
		}
	}
	return
}

func disc( x float32 , y float32 , r float32 ) ( result path ) {
	h := r * quarter
	result = path{
		{ 'M' , []float32{ x , y - r } },
		{ 'C' , []float32{ x + h , y - r , x + r , y - h , x + r , y } },
		{ 'C' , []float32{ x + r , y + h , x + h , y + r , x , y + r } },
		{ 'C' , []float32{ x - h , y + r , x - r , y + h , x - r , y } },
		{ 'C' , []float32{ x - r , y - h , x - h , y - r , x , y - r } },
	}
	return
}

// letterU is a U with round ends, drawn as its outline: down the outside,
// around the bowl, and back along the inside.
func letterU() ( result path ) {
	const (
		x , top , bowl = 500 , 355 , 545 // center, where the arms end, the bowl's center
		outer , inner  = 150 , 50
		end            = ( outer - inner ) / 2 // the radius of a round end
		o , i , e      = outer * quarter , inner * quarter , end * quarter
	)
	result = path{
		{ 'M' , []float32{ x - outer , top } },
		{ 'L' , []float32{ x - outer , bowl } },
		{ 'C' , []float32{ x - outer , bowl + o , x - o , bowl + outer , x , bowl + outer } },
		{ 'C' , []float32{ x + o , bowl + outer , x + outer , bowl + o , x + outer , bowl } },
		{ 'L' , []float32{ x + outer , top } },
		{ 'C' , []float32{ x + outer , top - e , x + inner + end + e , top - end , x + inner + end , top - end } },
		{ 'C' , []float32{ x + inner + end - e , top - end , x + inner , top - e , x + inner , top } },
		{ 'L' , []float32{ x + inner , bowl } },
		{ 'C' , []float32{ x + inner , bowl + i , x + i , bowl + inner , x , bowl + inner } },
		{ 'C' , []float32{ x - i , bowl + inner , x - inner , bowl + i , x - inner , bowl } },
		{ 'L' , []float32{ x - inner , top } },
		{ 'C' , []float32{ x - inner , top - e , x - inner - end + e , top - end , x - inner - end , top - end } },
		{ 'C' , []float32{ x - inner - end - e , top - end , x - outer , top - e , x - outer , top } },
	}
	return
}

// d is the path as an SVG path's d attribute.
func ( shape path ) d() ( result string ) {
	var builder strings.Builder
	for index , piece := range shape {
		if piece.op == 'M' && index > 0 { builder.WriteString( "Z" ) }
		builder.WriteByte( piece.op )
		for point , value := range piece.points {
			if point > 0 { builder.WriteByte( ' ' ) }
			fmt.Fprintf( &builder , "%.1f" , value )
		}
	}
	builder.WriteString( "Z" )
	result = builder.String()
	return
}

// fill rasterizes the path onto picture in one color, scaled from the canvas.
func ( shape path ) fill( picture *image.RGBA , paint color.Color ) {
	size := picture.Bounds().Dx()
	scale := float32( size ) / canvas
	rasterizer := vector.NewRasterizer( size , size )
	for index , piece := range shape {
		p := make( []float32 , len( piece.points ) )
		for at , value := range piece.points { p[ at ] = value * scale }
		switch piece.op {
		case 'M':
			if index > 0 { rasterizer.ClosePath() }
			rasterizer.MoveTo( p[ 0 ] , p[ 1 ] )
		case 'L':
			rasterizer.LineTo( p[ 0 ] , p[ 1 ] )
		case 'Q':
			rasterizer.QuadTo( p[ 0 ] , p[ 1 ] , p[ 2 ] , p[ 3 ] )
		case 'C':
			rasterizer.CubeTo( p[ 0 ] , p[ 1 ] , p[ 2 ] , p[ 3 ] , p[ 4 ] , p[ 5 ] )
		}
	}
	rasterizer.ClosePath()
	rasterizer.DrawOp = xdraw.Over
	rasterizer.Draw( picture , picture.Bounds() , image.NewUniform( paint ) , image.Point{} )
}

func paintOf( hex string ) ( result color.RGBA ) {
	channels := rgb( hex )
	result = color.RGBA{ uint8( channels[ 0 ] ) , uint8( channels[ 1 ] ) , uint8( channels[ 2 ] ) , 255 }
	return
}

// SVG is the icon as an SVG document.
func SVG() ( result []byte ) {
	var builder strings.Builder
	fmt.Fprintf( &builder , `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d">` , canvas , canvas )
	for _ , each := range layers( true ) {
		fmt.Fprintf( &builder , `<path fill="%s" d="%s"/>` , each.paint , each.shape.d() )
	}
	builder.WriteString( "</svg>\n" )
	result = []byte( builder.String() )
	return
}

// Picture is the icon at size pixels square. rounded false fills the whole
// square, for the home-screen icon.
func Picture( size int , rounded bool ) ( result *image.RGBA ) {
	result = image.NewRGBA( image.Rect( 0 , 0 , size , size ) )
	for _ , each := range layers( rounded ) { each.shape.fill( result , paintOf( each.paint ) ) }
	return
}

// Scaled is a square picture (an app's own static/icon.png) at size pixels.
func Scaled( source image.Image , size int ) ( result *image.RGBA ) {
	result = image.NewRGBA( image.Rect( 0 , 0 , size , size ) )
	xdraw.CatmullRom.Scale( result , result.Bounds() , source , source.Bounds() , xdraw.Over , nil )
	return
}

// PNG encodes a picture.
func PNG( picture image.Image ) ( result []byte ) {
	var buffer bytes.Buffer
	png.Encode( &buffer , picture )
	result = buffer.Bytes()
	return
}

// WrapPNG is an SVG that only shows a PNG: what /icon.svg answers for an app
// with its own static/icon.png, so every page can link the one name.
func WrapPNG( encoded []byte ) ( result []byte ) {
	result = []byte( fmt.Sprintf( `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512">` +
		`<image width="512" height="512" href="data:image/png;base64,%s"/></svg>` + "\n",
		base64.StdEncoding.EncodeToString( encoded ) ) )
	return
}

// ICO packs PNGs into a .ico, which every browser reads: one entry per
// picture, each stored as the PNG it already is.
func ICO( pictures []image.Image ) ( result []byte ) {
	encoded := make( [][]byte , len( pictures ) )
	for index , picture := range pictures { encoded[ index ] = PNG( picture ) }
	var buffer bytes.Buffer
	binary.Write( &buffer , binary.LittleEndian , [3]uint16{ 0 , 1 , uint16( len( pictures ) ) } )
	offset := 6 + 16 * len( pictures )
	for index , picture := range pictures {
		side := picture.Bounds().Dx()
		if side >= 256 { side = 0 }
		buffer.Write( []byte{ byte( side ) , byte( side ) , 0 , 0 } )
		binary.Write( &buffer , binary.LittleEndian , [2]uint16{ 1 , 32 } )
		binary.Write( &buffer , binary.LittleEndian , [2]uint32{ uint32( len( encoded[ index ] ) ) , uint32( offset ) } )
		offset += len( encoded[ index ] )
	}
	for _ , data := range encoded { buffer.Write( data ) }
	result = buffer.Bytes()
	return
}
