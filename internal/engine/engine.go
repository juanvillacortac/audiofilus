// Package engine reproduce la cola con oto: un único player, que vive todo el
// rato, lee del engine, y el engine decodifica, remuestrea y avanza por la cola.
package engine

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"log"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/ebitengine/oto/v3"

	"github.com/juanvillacortac/audiofilus/internal/decode"
	"github.com/juanvillacortac/audiofilus/internal/library"
	"github.com/juanvillacortac/audiofilus/internal/queue"
	"github.com/juanvillacortac/audiofilus/internal/resample"
)

const bytesPerFrame = 8 // float32 estéreo

// restartThreshold: "anterior" reinicia la canción si ya sonó más que esto
// (igual que Songo).
const restartThreshold = 3 * time.Second

// Status es una foto del estado del reproductor.
type Status struct {
	State    string        `json:"state"` // playing, paused o stopped
	Track    library.Track `json:"track"`
	Position float64       `json:"position"` // segundos
	Duration float64       `json:"duration"` // segundos; 0 si no se conoce
	Index    int           `json:"index"`
	Count    int           `json:"count"`
	Shuffle  bool          `json:"shuffle"`
	Repeat   string        `json:"repeat"`
	Volume   float64       `json:"volume"`
	// Loading: la canción es remota y aún se está bajando (suena silencio).
	Loading bool `json:"loading,omitempty"`
	// DSP es la configuración del sonido; Gain, la ganancia de ReplayGain
	// que lleva la canción (dB; 0 sin etiquetas o apagado).
	DSP  DSP     `json:"dsp"`
	Gain float64 `json:"gain_db,omitempty"`
	// StopAfter: se parará al acabar esta canción.
	StopAfter bool `json:"stop_after,omitempty"`
	// Resampler es el remuestreo de la canción que suena ("linear" o
	// "quality"; vacío si no hace falta, porque ya está a la frecuencia de
	// salida). Con DSP.Resampler "auto", así se sabe cuál tocó.
	Resampler string `json:"resampler,omitempty"`
	// Speed es la velocidad de reproducción (1: normal; ver SetSpeed).
	Speed float64 `json:"speed,omitempty"`
	// QueueVersion sube con cada cambio de la cola (cargar, añadir, quitar,
	// mover, vaciar, aleatorio): quien la muestra sabe cuándo volver a
	// pedirla (MPD, su "playlist version").
	QueueVersion int `json:"queue_version"`
}

// output es lo que el engine usa del player de oto (las pruebas ponen uno
// de mentira).
type output interface {
	Play()
	Pause()
	Seek(offset int64, whence int) (int64, error)
	Volume() float64
	SetVolume(v float64)
	BufferedSize() int
}

// Engine es seguro para uso concurrente. El hilo de audio de oto llama a Read;
// los comandos llegan desde el socket de control.
type Engine struct {
	ctx    *oto.Context
	player output
	rate   int

	mu      sync.Mutex
	q       *queue.Queue
	qver    int // sube con cada cambio de la cola (Status.QueueVersion)
	src     decode.Source
	rs      *resample.Reader
	track   library.Track
	playing bool
	ended   bool // la cola se acabó; el player necesita un Seek para volver a arrancar
	pending func()
	fbuf    []float32
	boost   float32 // el refuerzo por encima del 100 % (1 = ninguno), con limitador
	limit   limiter
	// cut es lo que baja el volumen de salida por software (0 = nada, 1 =
	// silencio): hace de volumen del sistema cuando este no llega a la
	// salida, con un DAC USB por ALSA directo, donde los botones de la
	// consola mueven el control de la tarjeta interna.
	cut float32
	// El sonido (dsp.go): la configuración, el ecualizador, la ganancia de
	// ReplayGain de lo que suena y sus etiquetas (para recalcularla).
	dsp DSP
	// qualityAuto: el remuestreo "auto" es quality (el escritorio).
	qualityAuto bool
	eq          eqFilter
	gain        float32
	gainTags    library.Gain
	gainOK      bool
	// El fundido entre canciones (crossfade.go): tail es la que se va
	// apagando mientras empieza la siguiente; xfLen y xfPos, cuánto dura el
	// fundido y cuánto lleva (en cuadros de salida).
	tail   *voice
	xfLen  int
	xfPos  int
	tbuf   []float32
	xfSkip string // la siguiente que se vio que no se funde (mismo disco)
	// stopAfter: al acabar la canción que suena, parar (el temporizador
	// "al terminar esta canción").
	stopAfter bool
	meter     meter // nivel y graves de lo que suena (meter.go)
	// waiting es la canción remota que se está esperando (sin src); waitAt,
	// cuándo se preguntó por última vez si ya llegó; waitSeek, el segundo
	// en el que empezar cuando llegue (un salto pedido mientras se bajaba).
	waiting  string
	waitAt   time.Time
	waitSeek float64
	// El scratch (scratch.go): hist guarda lo último que se generó (histN
	// cuadros en total; vale desde histFrom) y scr es el scratch en curso.
	hist     []float32
	histN    int64
	histFrom int64
	scr      *scratch
	// speed es la velocidad de reproducción (1: normal) y st, el que la
	// cambia sin tocar el tono (stretch.go), o nil a velocidad normal.
	speed  float64
	st     *stretcher
	xfeed  crossfeed // para audífonos (crossfeed.go)
	vocals vocals    // quitar la voz (vocals.go)

	// OpenRemote abre una pista remota ("subsonic://...", "radio://..."):
	// ready si ya puede sonar; si no, empieza a prepararla (bajarla,
	// conectar) y vuelve enseguida (se llama desde el hilo del audio, no
	// puede esperar). Prefetch empieza a bajar una que vendrá. Los pone el
	// servicio (internal/remote, internal/radio).
	OpenRemote func(path string) (src decode.Source, ready bool, err error)
	Prefetch   func(path string)

	// El fundido de pausar y seguir va sobre el volumen del player, en
	// tiempo real (no sobre el audio que se genera, que suena hasta 250 ms
	// después): vol es el volumen elegido (0..1) y fadeGen cuenta los
	// fundidos, para que uno nuevo cancele al anterior.
	vol     float64
	fadeGen int
	latency time.Duration // lo que tarda en oírse lo que se manda (el búfer)

	// OnPlayingChanged se llama (fuera del lock) al empezar o parar la reproducción.
	OnPlayingChanged func(playing bool)
	// OnTrackChanged se llama (fuera del lock) al empezar una canción.
	OnTrackChanged func(library.Track)
	// OnStopAfter se llama cuando se paró al acabar la canción (StopAfter).
	OnStopAfter func()
	events      chan func()
	closed      bool
}

// New abre la salida de audio.
func New(sampleRate int, buffer time.Duration) (*Engine, error) {
	usePulseSocket()
	ctx, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:      sampleRate,
		ChannelCount:    2,
		Format:          oto.FormatFloat32LE,
		BufferSize:      buffer,
		ApplicationName: "Audiofilus",
	})
	if err != nil {
		return nil, err
	}
	<-ready
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	e := &Engine{ctx: ctx, rate: sampleRate, q: queue.New(), events: make(chan func(), 16), boost: 1, vol: 1, gain: 1, latency: buffer, limit: newLimiter(sampleRate), meter: newMeter(sampleRate, 2*buffer)}
	e.dsp = DSP{}.Normalize()
	p := ctx.NewPlayer(e)
	p.SetBufferSize(int(buffer.Seconds() * float64(sampleRate) * bytesPerFrame))
	e.player = p
	go e.dispatch()
	return e, nil
}

// usePulseSocket apunta los clientes de PulseAudio al socket del sistema cuando
// no hay uno por usuario, como en Knulli, donde todo corre como root. Sin esto,
// oto caería a ALSA y chocaría con PipeWire.
func usePulseSocket() {
	// En muOS el audio es PipeWire (por ALSA), y su socket está en /run.
	if _, err := os.Stat("/run/muos"); err == nil && os.Getenv("XDG_RUNTIME_DIR") == "" {
		os.Setenv("XDG_RUNTIME_DIR", "/run")
	}
	if os.Getenv("PULSE_SERVER") != "" {
		return
	}
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		if _, err := os.Stat(dir + "/pulse/native"); err == nil {
			return
		}
	}
	for _, p := range []string{"/var/run/pulse/native", "/run/pulse/native"} {
		if _, err := os.Stat(p); err == nil {
			os.Setenv("PULSE_SERVER", "unix:"+p)
			return
		}
	}
}

// dispatch ejecuta las retrollamadas en orden, fuera del lock y del hilo de audio.
func (e *Engine) dispatch() {
	for f := range e.events {
		f()
	}
}

// emit encola una retrollamada para que no corra con el lock tomado ni en el
// hilo de audio. Se llama con e.mu tomado.
func (e *Engine) emit(f func()) {
	if e.closed {
		return
	}
	select {
	case e.events <- f:
	default:
	}
}

// Read implementa io.Reader para el player de oto.
func (e *Engine) Read(p []byte) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	frames := len(p) / bytesPerFrame
	if frames == 0 {
		return 0, nil
	}
	if e.waiting != "" && !e.ended {
		// Una canción remota que se está bajando: silencio hasta que llegue
		// (se pregunta cada 200 ms), y entonces suena desde el principio (o
		// desde donde se pidió saltar mientras tanto).
		if time.Since(e.waitAt) >= 200*time.Millisecond {
			e.waitAt = time.Now()
			src, ready, err := e.OpenRemote(e.waiting)
			switch {
			case err != nil:
				log.Printf("skipping %s: %v", e.waiting, err)
				e.waiting = ""
				if !e.advanceLocked(true) {
					e.ended = true
					e.setPlayingLocked(false)
				}
			case ready:
				at := e.waitSeek
				e.setSourceLocked(e.waiting, "", src)
				if at > 0 {
					e.seekLocked(at)
				}
			}
		}
		if e.waiting != "" {
			clear(p[:frames*bytesPerFrame])
			return frames * bytesPerFrame, nil
		}
	}
	if e.ended || e.rs == nil {
		e.ended = true
		return 0, io.EOF
	}
	if cap(e.fbuf) < frames*2 {
		e.fbuf = make([]float32, frames*2)
	}
	buf := e.fbuf[:frames*2]
	n := 0
	if e.scr != nil {
		n = e.scratchRead(buf)
	}
	for n < len(buf) {
		// A trozos de como mucho xfChunk, para empezar el fundido a tiempo.
		end := len(buf)
		if e.dsp.Crossfade > 0 {
			e.maybeCrossfadeLocked()
			end = min(end, n+xfChunk*2)
		}
		var got int
		var err error
		if e.st != nil {
			got, err = e.st.Read(buf[n:end], e.rs.Read)
		} else {
			got, err = e.rs.Read(buf[n:end])
		}
		gainBuf(buf[n:n+got], e.gain)
		e.mixTailLocked(buf[n : n+got])
		n += got
		if e.meter.spectrum { // solo con la app abierta y despierta, la única que pide un scratch
			e.histWrite(buf[n-got : n])
		}
		if err == nil {
			continue
		}
		if !errors.Is(err, io.EOF) {
			log.Printf("decode error in %s: %v", e.track.Path, err)
		}
		// Terminó la canción: se pasa a la siguiente sin silencio entre medias.
		if e.st != nil {
			e.st = newStretcher(e.speed) // la entrada nueva empieza de cero
		}
		if !e.advanceLocked(true) {
			e.ended = true
			e.setPlayingLocked(false)
			break
		}
	}
	e.eq.process(buf[:n])
	e.vocals.process(buf[:n]) // antes del crossfeed, que mezcla los lados
	e.xfeed.process(buf[:n])
	e.limit.process(buf[:n], e.boost, len(e.eq.bands) > 0 || e.gain > 1)
	start := time.Now().Add(e.meter.latency)
	if e.src != nil && n > 0 && e.meter.spectrum {
		// El segundo de la canción con que empieza buf, a la hora en que se
		// oirá: con él, la interfaz sitúa en la canción lo que mide (el mapa
		// de tempo está en segundos de la canción).
		song := float64(n/2) / float64(e.rate)
		if e.st != nil {
			song *= e.speedLocked()
		}
		e.meter.sync(start, math.Max(e.readPosLocked()-song, 0))
	}
	e.meter.add(buf[:n], start, e.rate)
	gainBuf(buf[:n], 1-e.cut) // después del medidor: como un volumen de hardware
	for i := 0; i < n; i++ {
		binary.LittleEndian.PutUint32(p[i*4:], math.Float32bits(buf[i]))
	}
	if n == 0 {
		return 0, io.EOF
	}
	return n * 4, nil
}

// Seek implementa io.Seeker. oto lo llama desde Player.Seek cuando no hay ningún
// Read en curso; el engine lo aprovecha para cambiar de canción o saltar con el
// búfer de audio vaciado.
func (e *Engine) Seek(offset int64, whence int) (int64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.pending != nil {
		e.pending()
		e.pending = nil
	}
	return 0, nil
}

// apply ejecuta op con el búfer de audio vaciado y luego sigue sonando si tocaba.
func (e *Engine) apply(op func()) {
	e.mu.Lock()
	e.pending = func() {
		e.histReset() // lo que sonó antes ya no vale para un scratch
		op()
	}
	e.mu.Unlock()
	if _, err := e.player.Seek(0, io.SeekStart); err != nil {
		log.Printf("player seek: %v", err)
	}
	e.mu.Lock()
	playing := e.playing
	e.mu.Unlock()
	if playing {
		_ = e.ctx.Resume()
		e.player.Play()
	}
}

// openLocked abre la canción actual de la cola, saltando los archivos que fallen.
func (e *Engine) openLocked() bool {
	for tries := 0; tries < e.q.Len(); tries++ {
		path := e.q.Current()
		if path == "" {
			return false
		}
		if e.OpenRemote != nil && strings.Contains(path, "://") {
			src, ready, err := e.OpenRemote(path)
			if err == nil && !ready {
				// Aún no está: se espera (en Read) con silencio.
				e.closeSourceLocked()
				e.waiting, e.waitAt, e.waitSeek, e.ended = path, time.Now(), 0, false
				e.track = library.ReadTrack(path)
				e.announceLocked()
				return true
			}
			if err != nil {
				log.Printf("skipping %s: %v", path, err)
				if !e.q.Next(false) {
					return false
				}
				continue
			}
			e.setSourceLocked(path, "", src)
			return true
		}
		if e.openFileLocked(path, path) {
			return true
		}
		if !e.q.Next(false) {
			return false
		}
	}
	return false
}

// openFileLocked abre local, el archivo de la canción path (la misma, o el de
// la caché si es remota), y avisa del cambio de canción.
func (e *Engine) openFileLocked(path, local string) bool {
	src, err := decode.Open(local)
	if err != nil {
		log.Printf("skipping %v", err)
		e.waiting = ""
		return false
	}
	e.setSourceLocked(path, local, src)
	return true
}

// setSourceLocked pone src (ya abierta) como la canción path y avisa. local
// es su archivo, si lo hay (de él sale su ReplayGain).
func (e *Engine) setSourceLocked(path, local string, src decode.Source) {
	e.closeSourceLocked()
	e.src = src
	e.rs = resample.NewMode(src, e.rate, e.resamplerLocked())
	e.ended, e.waiting = false, ""
	e.track = library.ReadTrack(path)
	if e.meter.key != nil {
		e.meter.key.reset() // otra canción, quizá en otra tonalidad
	}
	e.gainTags, e.gainOK = library.Gain{}, false
	local = decode.FileOf(local) // una pista de un CUE: la ganancia es la de su archivo
	if local != "" {
		e.gainTags, e.gainOK = library.ReadGain(local)
	}
	e.gain = replayGain(e.dsp, e.gainTags, e.gainOK, e.q.Shuffled())
	e.announceLocked()
}

// announceLocked avisa del cambio de canción y empieza a bajar la siguiente
// si es remota.
func (e *Engine) announceLocked() {
	t := e.track
	next := e.q.Peek()
	e.emit(func() {
		if e.OnTrackChanged != nil {
			e.OnTrackChanged(t)
		}
		if e.Prefetch != nil && next != "" {
			e.Prefetch(next)
		}
	})
}

// closeSourceLocked cierra el archivo actual (y el que se estaba
// apagando en un fundido: un cambio a mano corta en seco).
func (e *Engine) closeSourceLocked() {
	if e.src != nil {
		e.src.Close()
	}
	e.src, e.rs = nil, nil
	e.stopCrossfadeLocked()
}

// advanceLocked pasa a la siguiente canción (ver queue.Next).
func (e *Engine) advanceLocked(auto bool) bool {
	if auto && e.stopAfter {
		e.stopAfter = false
		e.emit(func() {
			if e.OnStopAfter != nil {
				e.OnStopAfter()
			}
		})
		return false
	}
	if !e.q.Next(auto) {
		return false
	}
	if auto && e.q.Repeat == queue.RepeatOne && e.src != nil {
		e.seekLocked(0)
		return true
	}
	return e.openLocked()
}

// seekLocked salta a seconds en la canción actual.
func (e *Engine) seekLocked(seconds float64) {
	e.stopCrossfadeLocked()
	if e.src == nil {
		if e.waiting != "" {
			e.waitSeek = seconds // al llegar
		}
		return
	}
	frame := int64(seconds * float64(e.src.SampleRate()))
	if err := e.src.SeekFrame(frame); err != nil {
		log.Printf("seek: %v", err)
	}
	e.rs.Reset()
	e.ended = false
	e.histReset()
}

// setPlayingLocked cambia el estado y avisa a OnPlayingChanged.
func (e *Engine) setPlayingLocked(on bool) {
	if e.playing == on {
		return
	}
	e.playing = on
	e.emit(func() {
		if e.OnPlayingChanged != nil {
			e.OnPlayingChanged(on)
		}
	})
}

// Load reemplaza la cola y se coloca en start, at segundos; suena si play.
func (e *Engine) Load(tracks []string, start int, at float64, play bool) {
	e.apply(func() {
		e.q.Set(tracks, start)
		e.qver++
		e.closeSourceLocked()
		if !e.openLocked() {
			e.setPlayingLocked(false)
			return
		}
		if at > 0 {
			e.seekLocked(at)
		}
		e.setPlayingLocked(play)
	})
	if !play {
		e.player.Pause()
		return
	}
	// Si venía de una pausa, la salida está dormida, el player parado y su
	// volumen en 0 (el fundido de Pause): op espera en el hilo del audio, que
	// no corre, y sin esto quedaba "sonando" en silencio hasta pausar y
	// reanudar (pasaba al elegir un episodio o una radio con la música en
	// pausa). Despertarla, tocar y subir el volumen (fadeIn cancela además el
	// fundido de la pausa si aún no terminó).
	_ = e.ctx.Resume()
	e.player.Play()
	e.fadeIn()
}

// Append añade canciones al final de la cola.
func (e *Engine) Append(tracks []string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.q.Append(tracks)
	e.qver++
}

// PlayNext encola una canción justo después de la actual.
func (e *Engine) PlayNext(track string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.q.PlayNext(track)
	e.qver++
}

// Play reanuda (o empieza) la reproducción.
func (e *Engine) Play() {
	e.mu.Lock()
	if e.src == nil && e.q.Current() != "" {
		e.mu.Unlock()
		e.apply(func() {
			if e.openLocked() {
				e.setPlayingLocked(true)
			}
		})
		e.fadeIn()
		return
	}
	if e.src == nil {
		e.mu.Unlock()
		return
	}
	ended := e.ended
	e.setPlayingLocked(true)
	e.mu.Unlock()
	_ = e.ctx.Resume()
	// Vuelve a subir: desde donde iba si se estaba apagando, y si no desde 0.
	defer e.fadeIn()
	if ended {
		e.apply(func() { e.seekLocked(0) })
		return
	}
	e.player.Play()
}

// Tiempos del fundido.
const (
	fadeOutSec = 0.3
	fadeInSec  = 0.15
)

// Pause baja el volumen en fadeOutSec y, cuando ya se oyó todo lo que había
// en el búfer (latency), para la salida y la deja dormir. El audio pendiente
// se conserva para reanudar sin cortes.
func (e *Engine) Pause() {
	e.mu.Lock()
	if !e.playing {
		e.mu.Unlock()
		return
	}
	e.setPlayingLocked(false)
	e.fadeGen++
	gen := e.fadeGen
	wait := e.latency + 60*time.Millisecond
	e.mu.Unlock()
	go func() {
		if !e.rampVolume(gen, e.player.Volume(), 0, fadeOutSec) {
			return
		}
		time.Sleep(wait)
		e.mu.Lock()
		still := gen == e.fadeGen && !e.playing
		e.mu.Unlock()
		if still {
			e.player.Pause()
			// En pausa se deja dormir el dispositivo de audio.
			_ = e.ctx.Suspend()
		}
	}()
}

// PauseNow pausa en seco, sin el fundido de Pause: al desenchufar los
// audífonos, porque ese fundido (y la espera al búfer) sonaba por el altavoz.
// El volumen va a cero y el dispositivo se suspende al momento; al volver a
// sonar, Play sube desde cero como siempre.
func (e *Engine) PauseNow() {
	e.mu.Lock()
	if !e.playing {
		e.mu.Unlock()
		return
	}
	e.setPlayingLocked(false)
	e.fadeGen++ // cancela cualquier fundido en curso
	e.mu.Unlock()
	e.player.SetVolume(0)
	e.player.Pause()
	_ = e.ctx.Suspend()
}

// rampVolume lleva el volumen del player de from a to en sec segundos, por
// pasos. Devuelve false si otro fundido lo canceló.
func (e *Engine) rampVolume(gen int, from, to, sec float64) bool {
	const steps = 15
	for k := 1; k <= steps; k++ {
		time.Sleep(time.Duration(sec / steps * float64(time.Second)))
		e.mu.Lock()
		ok := gen == e.fadeGen
		e.mu.Unlock()
		if !ok {
			return false
		}
		e.player.SetVolume(from + (to-from)*float64(k)/steps)
	}
	return true
}

// fadeIn sube el volumen al elegido en fadeInSec, desde el que haya (0 si
// estaba en pausa del todo, o a medias si se estaba apagando).
func (e *Engine) fadeIn() {
	e.mu.Lock()
	e.fadeGen++
	gen, target := e.fadeGen, e.vol
	e.mu.Unlock()
	go e.rampVolume(gen, e.player.Volume(), target, fadeInSec)
}

// Toggle alterna entre sonar y pausa.
func (e *Engine) Toggle() {
	if e.Playing() {
		e.Pause()
	} else {
		e.Play()
	}
}

// Playing dice si está sonando música.
func (e *Engine) Playing() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.playing
}

// live dice si lo que suena es un directo (una emisora: sin duración). Con
// un directo, siguiente y anterior cambian de emisora y dan la vuelta a la
// lista, en vez de pararse al final o reiniciar.
func (e *Engine) liveLocked() bool { return e.src != nil && e.src.Length() <= 0 }

// Next salta a la siguiente canción (con una emisora, tras la última vuelve
// a la primera).
func (e *Engine) Next() { e.apply(e.nextLocked) }

// nextLocked es Next con e.mu tomado.
func (e *Engine) nextLocked() {
	live := e.liveLocked()
	if e.advanceLocked(false) {
		return
	}
	if live && e.q.Len() > 1 && e.q.Jump(0) && e.openLocked() {
		e.setPlayingLocked(true)
		return
	}
	e.ended = true
	e.setPlayingLocked(false)
}

// Prev reinicia la canción, o va a la anterior si acaba de empezar. Con una
// emisora siempre va a la anterior (reiniciar un directo no tiene sentido), y
// antes de la primera, a la última.
func (e *Engine) Prev() {
	pos := e.Status().Position
	e.apply(func() { e.prevLocked(pos) })
}

// prevLocked es Prev con e.mu tomado; pos es por dónde iba.
func (e *Engine) prevLocked(pos float64) {
	if e.liveLocked() {
		if !e.q.Prev() && !e.q.Jump(e.q.Len()-1) {
			return
		}
		e.openLocked()
		return
	}
	if time.Duration(pos*float64(time.Second)) > restartThreshold || !e.q.Prev() {
		e.seekLocked(0)
		return
	}
	e.openLocked()
}

// Jump reproduce la posición i de la cola.
func (e *Engine) Jump(i int) {
	e.apply(func() {
		if e.q.Jump(i) && e.openLocked() {
			e.setPlayingLocked(true)
		}
	})
}

// QueueIDs son los ids de las canciones de la cola, en orden de
// reproducción (queue.IDs): no cambian mientras cada una siga en la cola.
func (e *Engine) QueueIDs() []int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.q.IDs()
}

// Remove quita la canción de la posición pos (en orden de reproducción). Si
// era la que suena, pasa a la siguiente (sonando si sonaba); si la cola queda
// vacía, para.
func (e *Engine) Remove(pos int) {
	e.mu.Lock()
	if pos < 0 || pos >= e.q.Len() {
		e.mu.Unlock()
		return
	}
	if pos != e.q.Index() {
		e.q.Remove(pos)
		e.qver++
		e.mu.Unlock()
		return
	}
	e.mu.Unlock()
	e.apply(func() {
		was := e.playing
		e.q.Remove(pos)
		e.qver++
		e.closeSourceLocked()
		if e.q.Len() == 0 || !e.openLocked() {
			e.setPlayingLocked(false)
			return
		}
		e.setPlayingLocked(was)
	})
}

// Move lleva la canción de la posición from a to (en orden de
// reproducción); la que suena sigue sonando.
func (e *Engine) Move(from, to int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.q.Move(from, to)
	e.qver++
}

// Clear vacía la cola y para.
func (e *Engine) Clear() {
	e.apply(func() {
		e.q.Set(nil, 0)
		e.qver++
		e.track = library.Track{} // ya no suena nada (ni para Status)
		e.closeSourceLocked()
		e.setPlayingLocked(false)
	})
	e.player.Pause()
}

// SeekTo salta a seconds en la canción actual.
func (e *Engine) SeekTo(seconds float64) {
	e.apply(func() { e.seekLocked(math.Max(seconds, 0)) })
}

// SeekBy avanza (o retrocede) delta segundos.
func (e *Engine) SeekBy(delta float64) {
	e.SeekTo(e.Status().Position + delta)
}

// SetShuffle activa o desactiva el aleatorio.
func (e *Engine) SetShuffle(on bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if on != e.q.Shuffled() {
		e.qver++
	}
	e.q.SetShuffle(on)
	// En "auto", ReplayGain va por canción en aleatorio y por disco en orden.
	e.gain = replayGain(e.dsp, e.gainTags, e.gainOK, on)
}

// SetRepeat cambia el modo de repetición.
func (e *Engine) SetRepeat(r queue.Repeat) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.q.Repeat = r
}

// SetVolume cambia el volumen de salida (1 = sin cambios, hasta 2). Hasta 1 lo
// aplica oto; por encima, Read amplifica con el limitador (se nota tras el
// búfer de audio, ~250 ms).
func (e *Engine) SetVolume(v float64) {
	v = math.Max(0, math.Min(v, 2))
	e.mu.Lock()
	e.vol = math.Min(v, 1)
	e.boost = float32(math.Max(v, 1))
	e.fadeGen++ // un cambio de volumen manda sobre un fundido a medias
	playing := e.playing
	e.mu.Unlock()
	if playing {
		e.player.SetVolume(math.Min(v, 1))
	}
}

// SetMaster pone el volumen de salida por software (0..1), el que hace de
// volumen del sistema cuando este no llega a la salida (ver cut).
func (e *Engine) SetMaster(v float64) {
	v = math.Max(0, math.Min(v, 1))
	e.mu.Lock()
	e.cut = float32(1 - v*v) // curva cuadrática: el oído no es lineal
	e.mu.Unlock()
}

// SetSpeed cambia la velocidad de reproducción (de 0,5 a 3; 1 es normal) sin
// cambiar el tono: para audiolibros y podcasts. Vacía el búfer para que se
// oiga enseguida.
func (e *Engine) SetSpeed(v float64) {
	v = math.Max(0.5, math.Min(3, v))
	if math.Abs(v-1) < 0.01 {
		v = 1
	}
	e.mu.Lock()
	same := e.speedLocked() == v
	e.mu.Unlock()
	if same {
		return
	}
	e.apply(func() {
		e.speed = v
		e.st = nil
		if v != 1 {
			e.st = newStretcher(v)
		}
	})
}

// speedLocked es la velocidad (1 si no se puso).
func (e *Engine) speedLocked() float64 {
	if e.speed == 0 {
		return 1
	}
	return e.speed
}

// SetDSP cambia la configuración del sonido (se oye tras el búfer).
func (e *Engine) SetDSP(d DSP) {
	d = d.Normalize()
	e.mu.Lock()
	defer e.mu.Unlock()
	e.dsp = d
	e.eq.setDSP(d, e.rate)
	if d.Crossfeed != e.xfeed.level || e.xfeed.rateAt != e.rate {
		e.xfeed.set(d.Crossfeed, e.rate)
	}
	if d.Vocals != e.vocals.level || e.vocals.rateAt != e.rate {
		e.vocals.set(d.Vocals, e.rate)
	}
	e.gain = replayGain(d, e.gainTags, e.gainOK, e.q.Shuffled())
	if d.Crossfade == 0 {
		e.stopCrossfadeLocked()
	}
}

// SetQualityAuto dice qué hace el remuestreo "auto": quality (el
// escritorio) o linear (las portátiles, por la batería). Lo pone el servicio
// al arrancar, según la plataforma.
func (e *Engine) SetQualityAuto(on bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.qualityAuto = on
}

// resamplerLocked es el remuestreo que toca con la configuración de ahora.
func (e *Engine) resamplerLocked() resample.Mode {
	switch e.dsp.Resampler {
	case "quality":
		return resample.Quality
	case "linear":
		return resample.Linear
	}
	if e.qualityAuto {
		return resample.Quality
	}
	return resample.Linear
}

// resamplerName es el remuestreo de lo que suena (para Status).
func (e *Engine) resamplerName() string {
	if e.rs == nil || e.rs.Passthrough() {
		return ""
	}
	return e.rs.Mode().String()
}

// SetStopAfter pide (o deja de pedir) parar al acabar la canción que suena.
func (e *Engine) SetStopAfter(on bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stopAfter = on
}

// DSPConfig es la configuración del sonido.
func (e *Engine) DSPConfig() DSP {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.dsp
}

// Queue devuelve las canciones en orden de reproducción.
func (e *Engine) Queue() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.q.Tracks()
}

// Status devuelve el estado. Position descuenta el audio que aún está en el búfer.
func (e *Engine) Status() Status {
	// Lo del búfer de oto se pide antes de tomar e.mu: oto llama a Seek con
	// su candado tomado y Seek toma e.mu; al revés se trababan los dos (un
	// Next mientras alguien pedía el estado congelaba el servicio).
	bufBytes := e.player.BufferedSize()
	e.mu.Lock()
	defer e.mu.Unlock()
	s := Status{
		Index:        e.q.Index(),
		Count:        e.q.Len(),
		Shuffle:      e.q.Shuffled(),
		Repeat:       e.q.Repeat.String(),
		Volume:       e.vol * float64(e.boost),
		Track:        e.track,
		DSP:          e.dsp,
		Resampler:    e.resamplerName(),
		StopAfter:    e.stopAfter,
		QueueVersion: e.qver,
	}
	if e.gain != 1 {
		s.Gain = math.Round(20*math.Log10(float64(e.gain))*10) / 10
	}
	s.Loading = e.waiting != ""
	if b, ok := e.src.(interface{ Buffering() bool }); ok && b.Buffering() {
		s.Loading = true // una radio sin datos: suena silencio
	}
	if strings.Contains(e.track.Path, "://") {
		// Lo remoto puede cambiar de título mientras suena (la radio).
		e.track = library.ReadTrack(e.track.Path)
		s.Track = e.track
	}
	switch {
	case e.playing:
		s.State = "playing"
	case (e.src != nil || e.waiting != "") && !e.ended:
		s.State = "paused"
	default:
		s.State = "stopped"
	}
	if e.src != nil {
		buffered := float64(bufBytes) / bytesPerFrame / float64(e.rate)
		if e.st != nil {
			buffered *= e.speed // lo que hay en el búfer es más (o menos) canción
		}
		s.Position = math.Max(e.readPosLocked()-buffered, 0)
		s.Speed = e.speedLocked()
		if l := e.src.Length(); l > 0 {
			s.Duration = float64(l) / float64(e.src.SampleRate())
		}
	}
	return s
}

// readPosLocked es el segundo de la canción que saldrá después de lo ya
// mandado a oto: lo leído de la fuente, menos lo que espera en el remuestreo
// y en el cambio de velocidad. e.src no puede ser nil.
func (e *Engine) readPosLocked() float64 {
	rate := float64(e.src.SampleRate())
	pending := 0.0
	if e.rs != nil {
		pending = e.rs.Pending()
	}
	if e.st != nil {
		pending += e.st.Pending() * rate / float64(e.rate) // está a la frecuencia de salida
	}
	return (float64(e.src.Position()) - pending) / rate
}

// Close para y libera el archivo actual.
func (e *Engine) Close() {
	e.player.Pause()
	e.mu.Lock()
	e.closeSourceLocked()
	e.closed = true
	e.mu.Unlock()
	close(e.events)
}

// Context es la salida de audio. En el móvil, servicio e interfaz van en el
// mismo proceso y oto admite un solo contexto: la interfaz suena por este
// (ver mobile y ui.SharedAudio).
func (e *Engine) Context() *oto.Context { return e.ctx }

// Idle duerme la salida si no suena música: lo llama la interfaz del móvil
// tras sus sonidos (con su propio contexto, lo dormía ella).
func (e *Engine) Idle() {
	e.mu.Lock()
	playing := e.playing
	e.mu.Unlock()
	if !playing {
		_ = e.ctx.Suspend()
	}
}

// PlaySFX suena un efecto (bytes float32 estéreo, ver internal/sfx) por
// encima de la música. Si la salida estaba parada (en pausa), se enciende
// para el efecto y se vuelve a parar al terminar si sigue en pausa.
func (e *Engine) PlaySFX(b []byte, d time.Duration) {
	if len(b) == 0 {
		return
	}
	_ = e.ctx.Resume()
	p := e.ctx.NewPlayer(bytes.NewReader(b))
	p.Play()
	time.AfterFunc(d+500*time.Millisecond, func() {
		_ = p.Close()
		e.mu.Lock()
		playing := e.playing
		e.mu.Unlock()
		if !playing {
			_ = e.ctx.Suspend()
		}
	})
}
