// Package config guarda la configuración y el estado junto al binario, para
// que una instalación copiada a otro sitio conserve su configuración.
package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Config es audiofilus.json, junto al binario. Sus rutas relativas se resuelven
// contra la carpeta del binario.
type Config struct {
	// MusicDirs son las carpetas que se reproducen cuando no se indican rutas.
	MusicDirs []string `json:"music_dirs"`
	// SampleRate es la frecuencia de salida; toda canción se remuestrea a ella.
	SampleRate int `json:"sample_rate"`
	// BufferMS es el búfer de audio. Uno mayor despierta la CPU menos veces.
	BufferMS int `json:"buffer_ms"`
	// AudioOutput es la salida de audio elegida en Ajustes (el ID de
	// platform.Output); vacía es automático: un DAC USB al conectarlo.
	AudioOutput string `json:"audio_output,omitempty"`
	// VGMAccurate toca los VGM con los núcleos Nuked de libvgm (OPN2, OPM,
	// OPLL, OPL3): más fieles y bastante más caros en CPU (Ajustes > Sonido;
	// decode.SetVGMAccurate).
	VGMAccurate bool    `json:"vgm_accurate,omitempty"`
	Volume      float64 `json:"volume"`
	// Language es el idioma de la interfaz ("es", "en"); vacío lo elige por $LANG.
	Language string  `json:"language"`
	Sleep    Sleep   `json:"sleep"`
	UI       UI      `json:"ui"`
	Input    Input   `json:"input"`
	Hotkeys  Hotkeys `json:"hotkeys"`
	// Servers son las bibliotecas remotas (Subsonic/OpenSubsonic: Navidrome,
	// gonic, Airsonic...), ver internal/remote.
	Servers []Server `json:"servers,omitempty"`
	// Scrobble son las cuentas donde contar lo que se escucha.
	Scrobble Scrobble `json:"scrobble,omitzero"`
	// DLNA es la música por la red local (internal/dlna): servirla a otros
	// equipos y recibir la que manden.
	DLNA DLNA `json:"dlna,omitzero"`
	// MPD es el servidor del protocolo de MPD (internal/mpd): clientes de
	// MPD y otros audiofilus controlan este y le mandan música.
	MPD MPD `json:"mpd,omitzero"`
}

// MPD configura el servidor MPD del servicio. Apagado por defecto.
type MPD struct {
	On bool `json:"on,omitempty"`
	// Port es el puerto TCP; 0: el de MPD, 6600.
	Port int `json:"port,omitempty"`
	// Password: vacía, cualquiera de la red puede controlarlo.
	Password string `json:"password,omitempty"`
	// Name es como se anuncia en la red (mDNS); vacío: el de DLNA,
	// el del equipo o el modelo de la consola.
	Name string `json:"name,omitempty"`
}

// MPDPort es el puerto del servidor MPD (6600 si no se eligió otro).
func (m MPD) MPDPort() int {
	if m.Port <= 0 || m.Port > 65535 {
		return 6600
	}
	return m.Port
}

// DLNA configura DLNA/UPnP en el servicio. Todo apagado por defecto: con
// algo encendido, el servicio escucha en la red local.
type DLNA struct {
	// Server: la biblioteca se ve desde otros equipos (teles, apps DLNA).
	Server bool `json:"server,omitempty"`
	// Renderer: otros (el móvil, BubbleUPnP...) mandan música que suena aquí.
	Renderer bool `json:"renderer,omitempty"`
	// Name es como se ve en la red; vacío: el del equipo o el modelo de la consola.
	Name string `json:"name,omitempty"`
}

// Scrobble son las cuentas de Last.fm y ListenBrainz (ver internal/scrobble).
type Scrobble struct {
	ListenBrainzToken string `json:"listenbrainz_token,omitempty"`
	ListenBrainzUser  string `json:"listenbrainz_user,omitempty"`
	LastFMSession     string `json:"lastfm_session,omitempty"`
	LastFMUser        string `json:"lastfm_user,omitempty"`
	// LastFMKey y LastFMSecret son la aplicación de Last.fm; vacías, las
	// que trae audiofilus (scrobble.DefaultLastFMKey).
	LastFMKey    string `json:"lastfm_api_key,omitempty"`
	LastFMSecret string `json:"lastfm_secret,omitempty"`
	// NoServer: no contar las escuchas en Subsonic/Jellyfin (de lo que
	// suena de sus servidores; por defecto sí, y Navidrome las reenvía a
	// Last.fm y ListenBrainz si el usuario lo configuró allí).
	NoServer bool `json:"no_server,omitempty"`
}

// Server es una biblioteca remota.
type Server struct {
	// Name es como sale en la barra de pantallas; también nombra su caché.
	Name string `json:"name"`
	// Type es el protocolo: "subsonic" (vacío también) o "jellyfin" (también
	// Emby).
	Type     string `json:"type,omitempty"`
	URL      string `json:"url"`
	User     string `json:"user"`
	Password string `json:"password"`
	// Quality es lo que se pide al escuchar: "" (MP3 a 192 kbps: poco que
	// bajar y lo más barato de decodificar), "original", o los kbps del MP3
	// ("320", "128", "96").
	Quality string `json:"quality,omitempty"`
	// CacheMB es cuánto puede ocupar lo escuchado en data/cache (0: 400 MB).
	CacheMB int `json:"cache_mb,omitempty"`
}

// Sleep configura el sleep de la app: pantalla apagada y gestos en los gatillos.
type Sleep struct {
	DoubleTapMS int `json:"double_tap_ms"`
	ChordMS     int `json:"chord_ms"`
	// Governor es el governor de CPU durante el sleep. Vacío es "powersave"
	// (lo mismo que el modo Power Saver de Knulli): con libmpg123 decodificar
	// a 480 MHz cuesta ~2 % de un núcleo, y pausada en el bolsillo la consola
	// gasta ~25 mA menos que con "performance". "keep" no lo toca.
	Governor      string `json:"governor"`
	RumbleMS      int    `json:"rumble_ms"`
	PauseRumbleMS int    `json:"pause_rumble_ms"`
	// GesturesOff apaga los gestos de los gatillos durante el sleep (Start
	// sigue despertando): en consolas con gatillos flojos, como la Miyoo
	// Flip cerrada en el bolsillo, se disparaban solos (#23).
	GesturesOff bool `json:"gestures_off,omitempty"`
}

// UI son las opciones de la interfaz.
type UI struct {
	// SleepAfter: segundos sin tocar nada, mientras suena, hasta el sleep de la
	// app (pantalla apagada); 0 es nunca.
	SleepAfter int  `json:"sleep_after_seconds"`
	Clock24    bool `json:"clock_24h"`
	// SwapAB intercambia A y B (confirmar y volver).
	SwapAB bool `json:"swap_ab"`
	// SleepMode es cómo se apaga la pantalla: "backlight" (apaga la
	// retroiluminación; en el PC no hace nada) u "oled" (solo la pinta de negro,
	// que en una OLED es tener los píxeles apagados).
	SleepMode string `json:"sleep_mode"`
	// Orientation gira la interfaz en las portátiles, para sostenerlas en
	// vertical: "" (horizontal), "left" (la consola girada a la izquierda, la
	// cruceta abajo) o "right" (girada a la derecha, la cruceta arriba). La
	// cruceta, el stick y A/B/X/Y giran con ella (ui.Input.rot).
	Orientation string `json:"orientation,omitempty"`
	// VerticalControls es cómo se maneja en vertical: "" (con las dos manos,
	// cada grupo de botones gira en su sitio) u "one" (con la mano de abajo:
	// el stick de esa mitad mueve y sus botones aceptan y vuelven; con la
	// cruceta abajo, la cruceta y A/B/X/Y se intercambian).
	VerticalControls string `json:"vertical_controls,omitempty"`
	// Sounds es el volumen de los sonidos de la música (pausa, siguiente,
	// anterior, aleatorio, al azar; también los del atajo de FN y los gestos
	// del sleep, que pone el servicio): "off", "low", "" (medio) o "high"
	// (ver internal/sfx).
	Sounds string `json:"sounds,omitempty"`
	// UISounds es el de los de la interfaz (moverse, aceptar, menús,
	// pantallas, escribir, el splash), con los mismos valores.
	UISounds string `json:"ui_sounds,omitempty"`
	// Vibration es la fuerza de la vibración de las portátiles (la de los
	// gestos del bolsillo, el atajo de FN, los topes del volumen): "off",
	// "low", "" (media) o "high". El motor solo se enciende o se apaga: la
	// fuerza es cuánto dura (VibrationScale).
	Vibration string `json:"vibration,omitempty"`
	// EQProfile es el perfil de EQ de los audífonos puesto ahora (un
	// ParametricEQ.txt de eq/, por su nombre); vacío, ninguno.
	EQProfile string `json:"eq_profile,omitempty"`
	// RadioCountry es el país de las emisoras populares: "" el de la zona
	// horaria, "world" todo el mundo, o un código de dos letras ("VE").
	RadioCountry string `json:"radio_country,omitempty"`
	// GameBoy es el modo Game Boy (el código Konami): todo en cuatro verdes.
	GameBoy bool `json:"game_boy,omitempty"`
	// HiddenScreens son las pantallas que no salen en la barra de Select
	// (Ajustes > Pantallas): "search", "radio", "podcasts", "modules",
	// "queue", "visual", "downloads" o "games". El reproductor, la
	// biblioteca y Ajustes no se pueden quitar.
	HiddenScreens []string `json:"hidden_screens,omitempty"`
	// HiddenTabs son las secciones de la biblioteca que no salen: "songs",
	// "albums", "artists", "lists" o "folders" (Buscar siempre está).
	HiddenTabs []string `json:"hidden_tabs,omitempty"`
	// AlbumsByFolder arma los álbumes por carpeta en vez de por las
	// etiquetas (artista del álbum y álbum): cada carpeta con música es un
	// álbum, con su nombre.
	AlbumsByFolder bool `json:"albums_by_folder,omitempty"`
	// Cassette muestra en el reproductor un casete con la portada de
	// etiqueta, en vez de la portada con el vinilo asomando; Tape es su
	// aspecto (Ajustes > Casete).
	Cassette bool   `json:"cassette,omitempty"`
	Tape     TapeUI `json:"tape,omitzero"`
	// HiddenFormats son, por sección de la biblioteca ("songs", "albums",
	// "artists", "folders"), las extensiones que no salen en ella ("mp3",
	// "flac"...). Lo que no está, sale: un formato nuevo se ve.
	HiddenFormats map[string][]string `json:"hidden_formats,omitempty"`
	// LibSort es el orden de cada sección de la biblioteca ("songs",
	// "albums", "artists"): "title", "year", "added", "plays" o "songs" (ver
	// sortModes en la interfaz). Lo que no está va en el orden de siempre.
	LibSort map[string]string `json:"lib_sort,omitempty"`
	// CloseToBackground: al cerrar la interfaz (la ventana, o si muere), la
	// música sigue sonando en segundo plano. Sin poner (nil), sí en el
	// escritorio y no en las portátiles (ver ui.App.keepPlaying).
	CloseToBackground *bool `json:"close_to_background,omitempty"`
	// LyricsOffline apaga la búsqueda de letras en internet (LRCLIB): solo
	// se usan los .lrc y las etiquetas.
	LyricsOffline bool `json:"lyrics_offline,omitempty"`
	// LyricsNoKaraoke: la línea de la letra sincronizada que suena sale
	// entera en el color de acento, sin irse tiñendo letra a letra (#11).
	LyricsNoKaraoke bool `json:"lyrics_no_karaoke,omitempty"`
	// MilkDropColors son los colores del visualizador MilkDrop: "" los de
	// cada preset, "album" los del disco que suena (el tema).
	MilkDropColors string `json:"milkdrop_colors,omitempty"`
	// MilkDropDir y RadioDir son las carpetas de los presets de MilkDrop y
	// de las listas de radio; vacías, las de siempre (milkdrop/ y radio/
	// junto a audiofilus).
	MilkDropDir string `json:"milkdrop_dir,omitempty"`
	// Visualizer es el último visualizador que se vio ("lake", "milk"...),
	// para volver a él.
	Visualizer string `json:"visualizer,omitempty"`
	// VisualBG pone ese visualizador de fondo en el reproductor, atenuado.
	// Encendido por defecto; se guarda también apagado (sin omitempty), para
	// que apagarlo no vuelva al valor por defecto al abrir.
	VisualBG bool `json:"visual_bg"`
	// ThemeColor es un color fijo para la interfaz ("blue", "purple"...;
	// ui/theme.go), por ejemplo el de la carcasa, "album" el de cada disco o
	// "system" el del tema de Omarchy; vacío (sin elegir), el del sistema en
	// Omarchy y el de cada disco en lo demás.
	ThemeColor string `json:"theme_color,omitempty"`
	// BookSpeed es la velocidad de los audiolibros y los podcasts (0 o 1:
	// normal); la música va siempre a la normal.
	BookSpeed float64 `json:"book_speed,omitempty"`
	RadioDir  string  `json:"radio_dir,omitempty"`
}

// TapeUI es el aspecto del casete del reproductor (Ajustes > Casete). Cada
// valor cero es el de por defecto: un casete sin tocar no escribe nada.
type TapeUI struct {
	// Skin son sus colores: "" neón, o "black", "ocean", "lava", "toxic",
	// "cyber", "vapor", "chrome", o "cover" (los cuatro colores más vivos
	// de la portada).
	Skin string `json:"skin,omitempty"`
	// Label es lo que lleva pegado: "" la portada (el título escrito a mano
	// si no hay), "hand" siempre el título escrito a mano.
	Label string `json:"label,omitempty"`
	// Paper es el color de la etiqueta detrás de la letra: "" el estampado
	// del aspecto, o "white", "yellow", "navy", "pink", "purple", "green",
	// "orange", "red".
	Paper string `json:"paper,omitempty"`
	// Thin escribe con el grosor normal en vez de en negrita.
	Thin bool `json:"thin,omitempty"`
	// HandSize es el tamaño de la letra en porcentaje; 0 es 100.
	HandSize int `json:"hand_size,omitempty"`
	// Glow es la luz de sus bordes: "" motas de polvo flotando, "static"
	// fugas de luz quietas, "off" nada.
	Glow string `json:"glow,omitempty"`
	// GlowAnim mueve el resplandor: "" o "breathe" respira, "none" quieto,
	// "orbit" (una luz que recorre el borde) o "beat" (con los graves).
	GlowAnim string `json:"glow_anim,omitempty"`
	// DustSize es el tamaño de las motas en porcentaje; 0 es 200.
	DustSize int `json:"dust_size,omitempty"`
	// NoReflection quita su reflejo en el suelo, debajo.
	NoReflection bool `json:"no_reflection,omitempty"`
}

// Input elige el mando. Lo normal es dejarlo vacío: el mando y su mapeo salen
// de SDL, igual que en los juegos de PortMaster.
type Input struct {
	// Device es un dispositivo evdev concreto (/dev/input/eventN); vacío elige el mando.
	Device string `json:"device"`
}

// Hotkeys configura el atajo de segundo plano: FN pulsado Taps veces y luego
// L1 (anterior), R1 (siguiente), L2 (retroceder), R2 (adelantar) o Select (pausar).
type Hotkeys struct {
	Enabled  bool `json:"enabled"`
	Taps     int  `json:"taps"`
	TapMS    int  `json:"tap_ms"`
	WindowMS int  `json:"window_ms"`
	SeekSec  int  `json:"seek_seconds"`
}

// Default es la configuración que se usa (y se escribe) si no existe
// audiofilus.json.
func Default() Config {
	return Config{
		MusicDirs:  []string{}, // vacío: la interfaz pide la carpeta la primera vez
		SampleRate: 48000,
		BufferMS:   250,
		Volume:     1,
		Sleep: Sleep{
			DoubleTapMS:   400,
			ChordMS:       600,
			RumbleMS:      150,
			PauseRumbleMS: 400,
		},
		UI:      UI{SleepAfter: 30, Clock24: true, SleepMode: "backlight", Visualizer: "milk", VisualBG: true},
		Hotkeys: Hotkeys{Enabled: true, Taps: 3, TapMS: 400, WindowMS: 1500, SeekSec: 10},
	}
}

// Paths ubica cada archivo respecto al binario.
type Paths struct {
	Base   string // carpeta del binario
	Config string // audiofilus.json
	Data   string // data/: estado y logs
	State  string // data/state.json
	Log    string // data/audiofilus.log
	Socket string // socket de control, en /tmp (FAT/exFAT no admiten sockets)
}

// Locate encuentra la carpeta del binario. AUDIOFILUS_HOME la sustituye (útil
// con `go run`, cuyo binario vive en una carpeta temporal).
func Locate() (Paths, error) {
	base := os.Getenv("AUDIOFILUS_HOME")
	if base == "" {
		exe, err := os.Executable()
		if err != nil {
			return Paths{}, err
		}
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		base = filepath.Dir(exe)
		// Inside Audiofilus.app the binary's folder is read-only (app
		// translocation) and replaced on every update.
		if runtime.GOOS == "darwin" && inAppBundle(base) {
			dir, err := os.UserConfigDir()
			if err != nil {
				return Paths{}, err
			}
			base = filepath.Join(dir, "Audiofilus")
			if err := os.MkdirAll(base, 0o755); err != nil {
				return Paths{}, err
			}
		}
	}
	base, err := filepath.Abs(base)
	if err != nil {
		return Paths{}, err
	}
	sum := sha256.Sum256([]byte(base))
	sock := os.Getenv("AUDIOFILUS_SOCKET")
	if sock == "" {
		sock = filepath.Join(os.TempDir(), "audiofilus-"+hex.EncodeToString(sum[:4])+".sock")
	}
	data := filepath.Join(base, "data")
	return Paths{
		Base:   base,
		Config: filepath.Join(base, "audiofilus.json"),
		Data:   data,
		State:  filepath.Join(data, "state.json"),
		Log:    filepath.Join(data, "audiofilus.log"),
		Socket: sock,
	}, nil
}

// inAppBundle says whether dir is the Contents/MacOS folder of a macOS .app.
func inAppBundle(dir string) bool {
	return strings.HasSuffix(filepath.ToSlash(dir), ".app/Contents/MacOS")
}

// Resolve hace absoluta una ruta respecto a la carpeta del binario.
func (p Paths) Resolve(path string) string {
	if filepath.IsAbs(path) || strings.Contains(path, "://") { // las remotas, tal cual
		return path
	}
	return filepath.Join(p.Base, path)
}

// Load lee audiofilus.json; la primera vez lo escribe con los valores por defecto.
func Load(p Paths) (Config, error) {
	cfg := Default()
	b, err := os.ReadFile(p.Config)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, writeJSON(p.Config, cfg)
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// Save escribe audiofilus.json.
func Save(p Paths, cfg Config) error {
	return writeJSON(p.Config, cfg)
}

// State es lo que audiofilus recuerda entre ejecuciones.
type State struct {
	Queue    []string `json:"queue"`
	Index    int      `json:"index"`
	Position float64  `json:"position"`
	Shuffle  bool     `json:"shuffle"`
	Repeat   string   `json:"repeat"`
	Volume   float64  `json:"volume"`
	// DSP es la configuración del sonido (engine.DSP: ReplayGain,
	// ecualizador, fundido), tal cual.
	DSP json.RawMessage `json:"dsp,omitempty"`
	// Resume: al arrancar, seguir sonando (lo deja un reinicio del servicio
	// que estaba sonando).
	Resume bool `json:"resume,omitempty"`
}

// LoadState lee data/state.json; si no existe, el estado está vacío.
func LoadState(p Paths) State {
	var s State
	if b, err := os.ReadFile(p.State); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	return s
}

// SaveState escribe data/state.json de forma atómica.
func SaveState(p Paths, s State) error {
	if err := os.MkdirAll(p.Data, 0o755); err != nil {
		return err
	}
	return writeJSON(p.State, s)
}

// writeJSON escribe v en path a través de un archivo temporal y un rename,
// para no dejar el archivo a medias si se corta la corriente. El temporal es
// propio de cada escritura: la interfaz y el servicio (o el servicio viejo y
// el nuevo, al reiniciarse) guardan a la vez, y con un nombre fijo uno
// renombraba el del otro y el suyo fallaba ("rename state.json.tmp: no such
// file or directory").
func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(append(b, '\n'))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, 0o644)
	}
	if err == nil {
		err = renameRetry(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// renameRetry es os.Rename con unos reintentos: en Windows, cambiar un
// archivo que otro proceso está cambiando a la vez da "Access is denied" un
// instante.
func renameRetry(from, to string) error {
	var err error
	for range 20 {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return err
}

// VibrationScale es por cuánto se multiplica la duración de cada vibración con
// el nivel v (UI.Vibration): 0 la apaga.
func VibrationScale(v string) float64 {
	switch v {
	case "off":
		return 0
	case "low":
		return 0.5
	case "high":
		return 1.6
	}
	return 1
}
