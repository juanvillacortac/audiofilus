package engine

import "math"

// Quitar la voz (karaoke) con el "Center Cut" de Moitah (el de los plugins
// de karaoke de VirtualDub y foobar2000), en frecuencia. En casi todas las
// mezclas la voz principal va al centro: igual en los dos canales. Se pasa
// el estéreo a frecuencia (STFT de 2048 puntos) y, en cada banda de cada ventana, se calcula la parte que tienen
// en común los dos canales, en fase: con S = L+R y D = L-R,
//
//	C = S · (1 - |D|/|S|) / 2   (0 si |D| ≥ |S|)
//
// Si L y R son iguales, C es todo (se va); si solo suena un lado, o están en
// contrafase, C es 0 (se queda); un instrumento medio ladeado pierde solo lo
// que tenía en el centro. Se resta C de los dos canales. Así se van la voz y
// lo demás que va al centro, banda por banda, sin tocar lo que está a los
// lados, y nunca sube el nivel de ninguna banda.
//
// El método anterior (restar del centro su banda de la voz pasada por un paso
// alto y un paso bajo) desfasaba cerca de los cortes: allí la resta subía el
// nivel hasta 3 dB (saturaba) y dejaba media voz.
//
// Por debajo de vocalLowHz no se quita nada: el bajo y el bombo van al centro
// y no son voz. Con una canción en mono se va todo lo demás: es lo esperable.
// Las voces grabadas con eco estéreo dejan su eco.
//
// Retrasa el sonido una ventana (43 ms a 48 kHz). Cuesta dos FFT de 2048
// puntos cada 1024 muestras: las ventanas se pisan a la mitad (con tres
// cuartos costaba el doble, y en la consola a 480 MHz era un tercio de un
// núcleo).

// vocalLevels es cuánto del centro se quita.
var vocalLevels = map[string]float32{
	"light": 0.7, // la voz queda de guía, unos 10 dB más baja
	"full":  1,
}

// VocalLevels son los niveles en el orden en que se ofrecen ("" apagado).
var VocalLevels = []string{"", "light", "full"}

// Por debajo de vocalLowHz el centro se queda (bajo y bombo); por encima de
// vocalHighHz también (platillos), donde la voz ya no tiene nada.
const (
	vocalLowHz  = 120
	vocalHighHz = 14000
)

// vocals es el filtro en marcha.
type vocals struct {
	on     bool
	amount float32
	level  string
	rateAt int

	n, hop   int
	lo, hi   int       // las bandas (índices de la FFT) donde se quita el centro
	win      []float32 // raíz de Hann: al analizar y al sintetizar
	f        cfft
	re, im   []float32 // la ventana en frecuencia: L en la parte real, R en la imaginaria
	inL, inR []float32 // la última ventana de entrada
	acc      []float32 // la salida que se va sumando (estéreo intercalado, n muestras)
	out      []float32 // la que ya está lista para salir (estéreo, hop muestras)
	fill     int       // muestras de este salto ya leídas
}

// set ajusta el filtro al nivel y la frecuencia de salida. Cambiar solo
// cuánto se quita no vacía nada; encenderlo o cambiar de frecuencia, sí (hay
// una ventana de silencio al empezar).
func (v *vocals) set(level string, rate int) {
	amount, ok := vocalLevels[level]
	wasOn, sameRate := v.on, v.rateAt == rate
	v.on, v.amount, v.level, v.rateAt = ok, amount, level, rate
	if !ok || wasOn && sameRate {
		return
	}
	n := 2048
	if rate < 32000 {
		n = 1024
	}
	v.n, v.hop, v.fill = n, n/2, 0
	v.lo = int(math.Ceil(vocalLowHz * float64(n) / float64(rate)))
	v.hi = min(n/2, int(vocalHighHz*float64(n)/float64(rate)))
	v.win = make([]float32, n)
	for i := range v.win {
		// Hann periódica: con saltos de n/2 la suma de sus cuadrados (raíz
		// al analizar por raíz al sintetizar) es 1 en todas partes.
		v.win[i] = float32(math.Sqrt(0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n))))
	}
	v.f = newCFFT(n)
	v.re, v.im = make([]float32, n), make([]float32, n)
	v.inL, v.inR = make([]float32, n), make([]float32, n)
	v.acc, v.out = make([]float32, 2*n), make([]float32, 2*v.hop)
}

// process quita la voz de buf (estéreo intercalado). Sale lo de hace una
// ventana.
func (v *vocals) process(buf []float32) {
	if !v.on {
		return
	}
	n, hop := v.n, v.hop
	for i := 0; i+1 < len(buf); i += 2 {
		j := n - hop + v.fill
		v.inL[j], v.inR[j] = buf[i], buf[i+1]
		buf[i], buf[i+1] = v.out[2*v.fill], v.out[2*v.fill+1]
		v.fill++
		if v.fill == hop {
			v.fill = 0
			v.frame()
		}
	}
}

// frame procesa la ventana de entrada, la suma a la salida y deja listo el
// siguiente salto.
func (v *vocals) frame() {
	n, hop, re, im := v.n, v.hop, v.re, v.im
	win, inL, inR := v.win[:n], v.inL[:n], v.inR[:n]
	// Los dos canales van juntos en una FFT compleja: L en la parte real y R
	// en la imaginaria.
	for i := range n {
		re[i], im[i] = inL[i]*win[i], inR[i]*win[i]
	}
	v.f.transform(re, im, false)
	k := v.amount
	for b := v.lo; b <= v.hi; b++ {
		nb := (n - b) % n
		// L y R en la banda b, separados de la FFT conjunta.
		lr, li := 0.5*(re[b]+re[nb]), 0.5*(im[b]-im[nb])
		rr, ri := 0.5*(im[b]+im[nb]), -0.5*(re[b]-re[nb])
		sr, si, dr, di := lr+rr, li+ri, lr-rr, li-ri
		ss, dd := sr*sr+si*si, dr*dr+di*di
		if ss <= dd {
			continue // no hay nada en común en fase
		}
		a := k * (0.5 - 0.5*float32(math.Sqrt(float64(dd/ss))))
		lr, li, rr, ri = lr-a*sr, li-a*si, rr-a*sr, ri-a*si
		re[b], im[b] = lr-ri, li+rr
		if nb != b {
			re[nb], im[nb] = lr+ri, rr-li
		}
	}
	v.f.transform(re, im, true)
	// Ventana de síntesis y suma, con el 1/n de la inversa.
	scale := 1 / float32(n)
	copy(v.acc, v.acc[2*hop:])
	clear(v.acc[2*(n-hop):])
	acc := v.acc[:2*n]
	for i := range n {
		w := win[i] * scale
		acc[2*i] += re[i] * w
		acc[2*i+1] += im[i] * w
	}
	copy(v.out, v.acc[:2*hop]) // ya no le llega nada más
	copy(v.inL, v.inL[hop:])
	copy(v.inR, v.inR[hop:])
}

// cfft es una FFT compleja radix-2 de tamaño fijo, con las partes real e
// imaginaria aparte (float32), de ida y de vuelta (sin escalar). Los giros
// de cada etapa van seguidos en memoria: la etapa de tamaño s usa
// wr[s/2-1 : s-1].
type cfft struct {
	n      int
	wr, wi []float32
	rev    []int32
}

func newCFFT(n int) cfft {
	f := cfft{n: n, wr: make([]float32, n-1), wi: make([]float32, n-1), rev: make([]int32, n)}
	bits := 0
	for 1<<bits < n {
		bits++
	}
	for i := range n {
		r := 0
		for b := 0; b < bits; b++ {
			r |= (i >> b & 1) << (bits - 1 - b)
		}
		f.rev[i] = int32(r)
	}
	for size := 2; size <= n; size <<= 1 {
		half := size / 2
		for k := range half {
			a := -2 * math.Pi * float64(k) / float64(size)
			f.wr[half-1+k], f.wi[half-1+k] = float32(math.Cos(a)), float32(math.Sin(a))
		}
	}
	return f
}

// transform hace la FFT de (re, im) en su sitio; inverse la hace al revés
// (sin el 1/n).
func (f *cfft) transform(re, im []float32, inverse bool) {
	n := f.n
	re, im = re[:n], im[:n]
	for i, r := range f.rev {
		if int32(i) < r {
			re[i], re[r] = re[r], re[i]
			im[i], im[r] = im[r], im[i]
		}
	}
	sign := float32(1)
	if inverse {
		sign = -1
	}
	for size := 2; size <= n; size <<= 1 {
		half := size / 2
		wr, wi := f.wr[half-1:size-1], f.wi[half-1:size-1]
		for start := 0; start < n; start += size {
			ar, ai := re[start:start+half], im[start:start+half]
			br, bi := re[start+half:start+size], im[start+half:start+size]
			for k := range half {
				c, s := wr[k], sign*wi[k]
				tr := c*br[k] - s*bi[k]
				ti := c*bi[k] + s*br[k]
				ur, ui := ar[k], ai[k]
				ar[k], ai[k] = ur+tr, ui+ti
				br[k], bi[k] = ur-tr, ui-ti
			}
		}
	}
}
