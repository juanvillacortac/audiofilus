package ui

import (
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"golang.org/x/image/vector"
)

// iconArt son los iconos, dibujados a mano ('#' encendido). Casi todos son de
// 7×7; el de GitHub (para la firma del splash) es de 15×15.
var iconArt = map[string]string{
	"play": `
.#.....
.##....
.###...
.####..
.###...
.##....
.#.....`,
	"pause": `
.##.##.
.##.##.
.##.##.
.##.##.
.##.##.
.##.##.
.##.##.`,
	"next": `
#...#..
##..#..
###.#..
#####..
###.#..
##..#..
#...#..`,
	"prev": `
..#...#
..#..##
..#.###
..#####
..#.###
..#..##
..#...#`,
	"shuffle": `
.....#.
##..###
..##.#.
...#...
..##.#.
##..###
.....#.`,
	"repeat": `
.####..
#....#.
#...###
#....#.
.#....#
###...#
.#....#`,
	"vibrate": `
#.#####.#
#.#...#.#
..#...#..
#.#...#.#
#.#####.#`,
	"speaker": `
...#..#
..##...
####.#.
####.#.
####.#.
..##...
...#..#`,
	"github": `
.....#####.....
...#########...
..###########..
.###.#####.###.
.###..###..###.
###.........###
##...........##
##...........##
##...........##
###.........###
.###.......###.
.#.###...#####.
..#......####..
...###...###...
.....##.##.....`,
	"folder": `
.......
###....
#..####
#.....#
#.....#
#######
.......`,
	"note": `
...###.
...#.#.
...#.#.
...#.#.
.###.#.
####...
.##....`,
	"search": `
.###...
#...#..
#...#..
#...#..
.###...
....##.
.....##`,
	"moon": `
..###..
.##....
##.....
##.....
##.....
.##...#
..####.`,
	"screen": `
#######
#.....#
#.###.#
#.###.#
#.....#
#######
..###..`,
	"hourglass0": `
#######
.#####.
..###..
...#...
..#.#..
.#...#.
#######`,
	"hourglass1": `
#######
.#...#.
..###..
...#...
..#.#..
.#.#.#.
#######`,
	"hourglass2": `
#######
.#...#.
..#.#..
...#...
..###..
.#####.
#######`,
	"clock": `
..###..
.#.#.#.
#..#..#
#..##.#
#.....#
.#...#.
..###..`,
	"globe": `
.#####.
#..#..#
#######
#..#..#
#######
#..#..#
.#####.`,
	"runner": `
...##..
...##..
.####..
#.##.#.
..###..
.#..#..
#....#.`,
	"duel": `
.##.##.
#######
#######
.#####.
..###..
...#...
.......`,
	"quiz": `
.#####.
##...##
.....##
...###.
...#...
.......
...#...`,
	"snake": `
.......
.####..
.#..#..
.#..###
.#....#
###.###
.......`,
	"ship": `
...#...
..###..
..#.#..
.#####.
##.#.##
#..#..#
.......`,
	"tracker": `
.#.#.#.
#######
#######
.######
#######
#######
.#.#.#.`,
	"cup": `
.......
#####..
#...###
#...#.#
#...###
.###...
#####..`,
	"sword": `
......#
.....##
....##.
#..##..
.###...
..#....
.#.#...`,
	"pad": `
.......
.#####.
#.#...#
###.#.#
#.#...#
.#####.
.......`,
	"bg": `
###....
#......
#.####.
#.#..#.
..#..#.
..####.
.......`,
	"power": `
...#...
.#.#.#.
#..#..#
#..#..#
#.....#
.#...#.
..###..`,
	"headphones": `
..###..
.#...#.
#.....#
#.....#
##...##
##...##
##...##`,
	"wifi": `
.#####.
#.....#
..###..
.#...#.
.......
...#...
.......`,
	"bluetooth": `
..#....
..##...
#.#.#..
.###...
#.#.#..
..##...
..#....`,
	"disc": `
..###..
.#####.
##...##
##.#.##
##...##
.#####.
..###..`,
	// tape es el icono del casete del reproductor (Ajustes → Casete).
	"tape": `
#########
#.......#
#.##.##.#
#.......#
#.#####.#
##.....##
#########`,
	"user": `
..###..
..###..
..###..
.......
.#####.
#######
#######`,
	"list": `
#.#####
.......
#.#####
.......
#.#####
.......
#.#####`,
	"plus": `
...#...
...#...
...#...
#######
...#...
...#...
...#...`,
	"playnext": `
#......
##.....
###.###
####...
###.###
##.....
#..####`,
	// blocks es Bloques: el pozo, con una pieza cayendo y otras apiladas.
	"blocks": `
#..##..#
#..##..#
#......#
#......#
#.##...#
#.##.###
#.######
########`,
	// visual es el visualizador: un ecualizador de cuatro barras.
	"visual": `
....#..
..#.#..
..#.#.#
#.#.#.#
#.#.#.#
#.#.#.#
#.#.#.#`,
	"gear": `
..#.#..
.#####.
##...##
.#...#.
##...##
.#####.
..#.#..`,
	"heart": `
.##.##.
#######
#######
#######
.#####.
..###..
...#...`,
	"star": `
...#...
...#...
#######
.#####.
..###..
.##.##.
.#...#.`,
	"stats": `
.....##
.....##
...####
...####
.######
.######
#######`,
	"eq": `
.#...#.
.#.#.#.
###.#.#
.#.###.
.#..#..
.#..#..
.#..#..`,
	"lyrics": `
###..#.
.....##
###..#.
.....#.
###.##.
...###.
....#..`,
	"arrow_l": `
...#
..##
.###
####
.###
..##
...#`,
	"arrow_d": `
#######
.#####.
..###..
...#...`,
	// book es el de los audiolibros (9×9): el lomo grueso, el título en la
	// tapa y el canto de las hojas abajo.
	"book": `
.#######.
##.....#.
##.###.#.
##.....#.
##.###.#.
##.....#.
########.
##.....##
.#######.`,
	// speed es el de la velocidad de los audiolibros.
	"speed": `
.......
..###..
.#...#.
#..#..#
#...#.#
#.....#
.......`,
	// palette es el de los colores de MilkDrop (del preset o del disco).
	"palette": `
.#####.
##.#.##
#######
##.####
####...
.###...
.......`,
	// Los de cada visualizador (visIcons).
	"vis_bars": `
.#...#.
.......
.#.#.#.
.#.#.#.
##.#.##
##.####
#######`,
	"vis_tunnel": `
#######
#.....#
#.###.#
#.#.#.#
#.###.#
#.....#
#######`,
	"vis_plasma": `
.##..#.
#..##.#
.##..#.
#..#..#
.#..##.
#.##..#
.#..##.`,
	"vis_waves": `
.......
.#.....
#.#...#
...#.#.
....#..
.......
.......`,
	"vis_trench": `
#.....#
##...##
##...##
###.###
##...##
##...##
#.....#`,
	"vis_lake": `
....##.
...####
...####
....##.
.......
###.###
.##.##.`,
	"vis_ridges": `
...#...
..#.#..
##...##
...#...
..#.#..
##...##
.......`,
	"vis_milk": `
.#####.
#.....#
#.###.#
#.#.#.#
#.#...#
#.#####
.......`,
	"car": `
.......
..###..
.#...#.
#######
#######
.#...#.
.......`,
	// bolt es el rayo de "cargando" junto a la batería.
	"bolt": `
..##
.##.
####
.##.
##..
#...
`,
	// gh es el gato de GitHub en pequeño, para la baldosa de Ajustes.
	"gh": `
.#...#.
.#####.
#.#.#.#
#######
.#####.
.#.#...
#..#...
`,
	"arrow_u": `
...#...
..###..
.#####.
#######`,
	"pencil": `
.....##
....###
...###.
..###..
.###...
##.....
#......`,
	"trash": `
..###..
#######
.#####.
.#.#.#.
.#.#.#.
.#.#.#.
.#####.`,
	// ytm marca los resultados de YouTube Music: un botón de play.
	"ytm": `
.#######.
###.#####
###..####
###...###
###..####
###.#####
.#######.`,
	"download": `
...#...
...#...
.#####.
..###..
...#...
#.....#
#######`,
	"check": `
.....#
....##
#..##.
####..
.##...`,
	// server es una biblioteca remota (Subsonic): un servidor de dos bandejas.
	"server": `
#######
#.#...#
#######
.......
#######
#.#...#
#######`,
	// radio es la radio por internet: un aparato con su antena y su altavoz.
	"radio": `
.....#.
....#..
#######
#.#...#
#.#.#.#
#.#...#
#######`,
	// mic son los podcasts: un micrófono.
	"mic": `
..###..
..###..
..###..
#.###.#
.#####.
...#...
.#####.`,
}

var icons = map[string]*ebiten.Image{}

// icon rasteriza el contorno del arte de la rejilla como geometría vectorial
// con 4x de sobremuestreo. La silueta y el tamaño lógico no cambian: solo se
// suaviza el borde exterior, evitando el aspecto de bitmap escalado.
func icon(name string) *ebiten.Image {
	if img, ok := icons[name]; ok {
		return img
	}
	rows := strings.Split(strings.TrimSpace(iconArt[name]), "\n")
	w, h := len(strings.TrimSpace(rows[0])), len(rows)
	const sample = 4
	ras := vector.NewRasterizer(w*sample, h*sample)
	for y, row := range rows {
		for x, c := range strings.TrimSpace(row) {
			if c != '#' {
				continue
			}
			x0, y0 := float32(x*sample), float32(y*sample)
			x1, y1 := x0+sample, y0+sample
			ras.MoveTo(x0, y0)
			ras.LineTo(x1, y0)
			ras.LineTo(x1, y1)
			ras.LineTo(x0, y1)
			ras.ClosePath()
		}
	}
	mask := image.NewAlpha(image.Rect(0, 0, w*sample, h*sample))
	ras.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	e := ebiten.NewImageFromImage(mask)
	icons[name] = e
	return e
}

// drawIcon conserva la caja original de cada icono y reduce el contorno
// vectorial sobremuestreado con filtrado lineal.
func drawIcon(dst *ebiten.Image, name string, x, y int, c color.Color) {
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(0.25, 0.25)
	op.GeoM.Translate(float64(x), float64(y))
	op.Filter = ebiten.FilterLinear
	op.ColorScale.ScaleWithColor(c)
	dst.DrawImage(icon(name), op)
}

// rect rellena un rectángulo sin suavizado.
func rect(dst *ebiten.Image, x, y, w, h int, c color.Color) {
	if w <= 0 || h <= 0 {
		return
	}
	// Un píxel blanco estirado y teñido: lo mismo que vector.FillRect para
	// un rectángulo de píxeles enteros, pero mucho más barato (en el
	// perfil del modo juego, los rectángulos se llevaban un 5 % de la CPU).
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(float64(w), float64(h))
	op.GeoM.Translate(float64(x), float64(y))
	op.ColorScale.ScaleWithColor(c)
	dst.DrawImage(whitePixel(), op)
}

// whitePx es un píxel blanco (el centro de una imagen de 3×3, para que el
// filtrado no tome los bordes).
var whitePx *ebiten.Image

func whitePixel() *ebiten.Image {
	if whitePx == nil {
		img := ebiten.NewImage(3, 3)
		img.Fill(color.White)
		whitePx = img.SubImage(image.Rect(1, 1, 2, 2)).(*ebiten.Image)
	}
	return whitePx
}

// frame dibuja el contorno de un rectángulo de un píxel.
func frame(dst *ebiten.Image, x, y, w, h int, c color.Color) {
	rect(dst, x, y, w, 1, c)
	rect(dst, x, y+h-1, w, 1, c)
	rect(dst, x, y, 1, h, c)
	rect(dst, x+w-1, y, 1, h, c)
}

// panel es un rectángulo con las esquinas recortadas un píxel: el "redondeo"
// del pixel art, que da el aire moderno de Songo sin perder los píxeles.
func panel(dst *ebiten.Image, x, y, w, h int, c color.Color) {
	rect(dst, x+1, y, w-2, h, c)
	rect(dst, x, y+1, 1, h-2, c)
	rect(dst, x+w-1, y+1, 1, h-2, c)
}

// marching dibuja un borde de trazos que avanzan con t (la selección).
func marching(dst *ebiten.Image, x, y, w, h int, t float64, c color.Color) {
	off := int(t*12) % 4
	n := 2*(w+h) - 4
	for i := 0; i < n; i++ {
		if (i+off)%4 >= 2 {
			continue
		}
		var px, py int
		switch {
		case i < w:
			px, py = x+i, y
		case i < w+h-1:
			px, py = x+w-1, y+i-w+1
		case i < 2*w+h-2:
			px, py = x+w-1-(i-w-h+2), y+h-1
		default:
			px, py = x, y+h-1-(i-2*w-h+3)
		}
		rect(dst, px, py, 1, 1, c)
	}
}

func sincos(a float64) (float64, float64) { return math.Sincos(a) }

// rectBatch junta muchos rectángulos en un solo DrawTriangles: cada rect()
// suelto es un dibujo para Ebitengine y el driver, y el visualizador de LEDs
// pinta cientos por fotograma (se llevaba la mitad de la CPU en la consola).
type rectBatch struct {
	v []ebiten.Vertex
	i []uint16
}

// batchWhite es la imagen blanca de la que salen los rectángulos del lote.
var batchWhite *ebiten.Image

// add añade un rectángulo de color c.
func (b *rectBatch) add(x, y, w, h int, c color.Color) {
	if w <= 0 || h <= 0 {
		return
	}
	r, g, bl, a := c.RGBA() // premultiplicado, de 0 a 0xffff
	cr, cg, cb, ca := float32(r)/0xffff, float32(g)/0xffff, float32(bl)/0xffff, float32(a)/0xffff
	n := uint16(len(b.v))
	for _, p := range [4][2]int{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}} {
		b.v = append(b.v, ebiten.Vertex{DstX: float32(p[0]), DstY: float32(p[1]), SrcX: 1, SrcY: 1, ColorR: cr, ColorG: cg, ColorB: cb, ColorA: ca})
	}
	b.i = append(b.i, n, n+1, n+2, n, n+2, n+3)
	if len(b.v) > 60000 {
		panic("rectBatch: too many rectangles") // nunca deberían ser tantos
	}
}

// draw pinta el lote en dst y lo vacía.
func (b *rectBatch) draw(dst *ebiten.Image) {
	if len(b.i) == 0 {
		return
	}
	if batchWhite == nil {
		batchWhite = newWhite()
	}
	op := &ebiten.DrawTrianglesOptions{ColorScaleMode: ebiten.ColorScaleModePremultipliedAlpha}
	dst.DrawTriangles(b.v, b.i, batchWhite, op)
	b.v, b.i = b.v[:0], b.i[:0]
}

// panel es panel() en el lote.
func (b *rectBatch) panel(x, y, w, h int, c color.Color) {
	b.add(x+1, y, w-2, h, c)
	b.add(x, y+1, 1, h-2, c)
	b.add(x+w-1, y+1, 1, h-2, c)
}
