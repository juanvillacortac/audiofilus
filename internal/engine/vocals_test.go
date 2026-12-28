package engine

import (
	"math"
	"math/rand/v2"
	"testing"
)

// runVocals pasa por el filtro un segundo y medio de l y r (funciones del
// número de muestra) y devuelve el último medio segundo de cada canal (ya
// sin el arranque ni la ventana de retraso).
func runVocals(level string, l, r func(i int) float32) (outL, outR []float64) {
	const rate = 48000
	var v vocals
	v.set(level, rate)
	n := rate * 3 / 2
	buf := make([]float32, 2*n)
	for i := range n {
		buf[2*i], buf[2*i+1] = l(i), r(i)
	}
	for i := 0; i < len(buf); i += 1000 { // en trozos, como en el motor
		v.process(buf[i:min(len(buf), i+1000)])
	}
	for i := rate; i < n; i++ {
		outL, outR = append(outL, float64(buf[2*i])), append(outR, float64(buf[2*i+1]))
	}
	return outL, outR
}

// tone es la amplitud de la frecuencia f en x (a 48 kHz), por Goertzel.
func tone(x []float64, f float64) float64 {
	w := 2 * math.Pi * f / 48000
	c := 2 * math.Cos(w)
	var s1, s2 float64
	for _, v := range x {
		s1, s2 = v+c*s1-s2, s1
	}
	re, im := s1-s2*math.Cos(w), s2*math.Sin(w)
	return 2 * math.Hypot(re, im) / float64(len(x))
}

func vsine(f, amp float64) func(int) float32 {
	return func(i int) float32 { return float32(amp * math.Sin(2*math.Pi*f*float64(i)/48000)) }
}

func silence(int) float32 { return 0 }

func vrms(x []float64) float64 {
	var s float64
	for _, v := range x {
		s += v * v
	}
	return math.Sqrt(s / float64(len(x)))
}

// TestVocalsCenter comprueba que lo que va al centro se va en toda la banda
// de la voz (también lejos de 1 kHz, donde el método de antes dejaba media
// voz y saturaba), y que con "light" queda de guía.
func TestVocalsCenter(t *testing.T) {
	for _, f := range []float64{200, 440, 1000, 3000, 8000} {
		l, r := runVocals("full", vsine(f, 0.8), vsine(f, 0.8))
		if a, b := tone(l, f), tone(r, f); a > 0.02 || b > 0.02 {
			t.Errorf("centered %v Hz with full: L %.3f R %.3f, want < 0.02", f, a, b)
		}
	}
	l, _ := runVocals("light", vsine(1000, 0.8), vsine(1000, 0.8))
	if a := tone(l, 1000); a < 0.15 || a > 0.35 {
		t.Errorf("centered 1 kHz with light: %.3f, want about 0.24", a)
	}
}

// TestVocalsKeeps comprueba lo que se queda: el bajo del centro, un
// instrumento a un lado, y uno a un lado mientras la voz suena al centro.
func TestVocalsKeeps(t *testing.T) {
	l, _ := runVocals("full", vsine(60, 0.8), vsine(60, 0.8))
	if a := tone(l, 60); a < 0.75 {
		t.Errorf("centered 60 Hz bass: %.3f, want kept (0.8)", a)
	}
	l, r := runVocals("full", vsine(1000, 0.8), silence)
	if a, b := tone(l, 1000), tone(r, 1000); a < 0.75 || b > 0.02 {
		t.Errorf("left-only 1 kHz: L %.3f R %.3f, want 0.8 and 0", a, b)
	}
	guitar, voice := vsine(440, 0.5), vsine(1500, 0.5)
	mix := func(i int) float32 { return guitar(i) + voice(i) }
	l, r = runVocals("full", mix, voice)
	if a := tone(l, 440); a < 0.45 {
		t.Errorf("left guitar under a centered voice: %.3f, want kept (0.5)", a)
	}
	if a, b := tone(l, 1500), tone(r, 1500); a > 0.03 || b > 0.03 {
		t.Errorf("centered voice with a left guitar: L %.3f R %.3f, want gone", a, b)
	}
}

// TestVocalsNoGain comprueba que nunca sube el nivel: con ruido estéreo (lo
// que más se parece a una mezcla, sin nada exacto al centro) sale lo mismo o
// menos, y apagado no cambia nada.
func TestVocalsNoGain(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	noise := make([]float32, 48000*3)
	for i := range noise {
		noise[i] = float32(rng.Float64()*0.8 - 0.4)
	}
	inL := func(i int) float32 { return noise[2*i] }
	inR := func(i int) float32 { return 0.5*noise[2*i] + 0.5*noise[2*i+1] } // medio correlado
	l, r := runVocals("full", inL, inR)
	var wantL, wantR []float64
	for i := 48000; i < 72000; i++ {
		wantL, wantR = append(wantL, float64(inL(i))), append(wantR, float64(inR(i)))
	}
	if vrms(l) > vrms(wantL)*1.01 || vrms(r) > vrms(wantR)*1.01 {
		t.Errorf("louder than the input: L %.3f > %.3f or R %.3f > %.3f", vrms(l), vrms(wantL), vrms(r), vrms(wantR))
	}
	l, _ = runVocals("", vsine(1000, 0.8), vsine(1000, 0.8))
	if a := tone(l, 1000); math.Abs(a-0.8) > 0.001 {
		t.Errorf("off changed the signal: %.3f", a)
	}
}

// BenchmarkVocals mide un segundo a 48 kHz.
func BenchmarkVocals(b *testing.B) {
	var v vocals
	v.set("full", 48000)
	buf := stereoSine(1000, 48000, 48000)
	for b.Loop() {
		v.process(buf)
	}
}
