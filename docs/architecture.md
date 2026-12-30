# Architecture

## Two processes

```
┌──────────────────────────┐   Unix socket (JSON)   ┌────────────────────────────────┐
│ Interface (Ebitengine)   │ ◄────────────────────► │ Service: audiofilus daemon     │
│ - library, covers        │   play, next, status…  │ - decodes and plays            │
│ - can be closed          │                        │ - queue, shuffle, repeat       │
│                          │                        │ - pocket mode and gestures     │
└──────────────────────────┘                        │ - lid, button, power (Knulli)  │
                                                    └────────────────────────────────┘
```

The service starts with `audiofilus daemon -detach` (or on its own, the first time `play` is requested) in a new session (`setsid`), so it outlives the launcher: Knulli kills the port's process group when it exits. This way the music keeps playing in the Knulli menu or inside a game, and PipeWire mixes the audio of both.

The interface has no playback state of its own: it asks for it with `status` and sends commands. In the meantime, the CLI plays that role.

## The two modes (author's decision, October 17, 2026)

| | **Background** (interface closed) | **App open** (Ebitengine interface) |
|---|---|---|
| What for | Listening while playing something else or browsing Knulli | Listening with the app, also in the pocket |
| Console suspend | **Normal**: lid, button and inactivity suspend as usual; when it suspends, the music stops | The app prevents it while open, playing or not (lid, button, inactivity): paused in the pocket, it resumes with the triggers |
| Screen off with music | No | Yes: the app's pseudo-sleep, with the double-tap gestures |
| Controls | **Global hotkeys** (pause, forward, rewind, next, previous) that don't clash with Knulli or the emulators | The interface, and the gestures in pseudo-sleep |

How it is built:

- **`awake`** is a permission that expires: the interface sends `awake on` when it opens and renews it (it lasts 60 s by default). The daemon prevents suspend only if the permission is valid **and** music is playing (`updateAwake`). If the interface hangs, the permission expires and the console goes back to suspending on its own. In game mode the interface sends `awake open` instead: the app counts as open (the console's volume buttons go through the service, so the volume indicator shows, and the system volume is watched) but suspend is not blocked, since there Knulli's own sleep rules.
- **`sleep`** is the app's pseudo-sleep (screen off, double-tap gestures); the interface requests it.
- **The background shortcut** is active in games, with the interface closed and during its sleep (not with the interface on screen, where FN three times switches between the player and game mode, and the Select after it belongs to the interface; `Daemon.fnShortcut`): FN three times in a row (each press less than 400 ms after the previous one) and, within 1.5 s, L1 (previous), R1 (next), L2 (−10 s), R2 (+10 s) or Select (pause). A short vibration confirms it is armed. Any other button between the FN presses cancels it, so it doesn't clash with games that use FN.

## The controller

`internal/sdlmap` loads SDL2 with `purego` (no cgo, like the SDL2 backend of the Ebitengine fork) only to ask how the controller is mapped: the SDL mapping string (`leftshoulder:b4,...`) and its `/dev/input/eventN`. It uses `SDL_GAMECONTROLLERCONFIG_FILE` if it is in the environment (PortMaster exports it) or PortMaster's `gamecontrollerdb.txt`. Then `input.FromSDL` translates the `bN`/`aN` indices to evdev codes with the same numbering SDL uses on Linux (first from `BTN_JOYSTICK` to `KEY_MAX`, then the rest; axes skip the hats), and the controller is read from evdev with blocking reads: while nothing is pressed it uses no CPU. Waiting for SDL events without a window would mean waking up many times per second.

If SDL is missing or doesn't recognize the controller, the standard Linux codes (`input.Standard`) are used. These don't work on every console (the RG34XX-SP uses different ones, see [knulli.md](knulli.md)). `input.device` in `audiofilus.json` forces a specific device.

## The audio path

```
file ────► decode.Source ─► resample.Reader ─► Engine.Read ─────────────────────────► oto.Player ─► PulseAudio/PipeWire
           (stereo float32,   (to 48 kHz,         [speed: WSOLA] → ReplayGain → crossfade mix →
            its own rate)      linear)            EQ → vocals → crossfeed → limiter → bytes; advances the queue)
```

- **`decode`** picks the decoder from the first bytes of the file (not from the extension) and always outputs interleaved stereo float32 at the file's sample rate. Mono is duplicated; more than two channels are reduced to the two front ones.
- **`resample`** interpolates linearly up to the output rate (48 kHz by default, PipeWire's rate on the console). If they match, it does nothing.
- **`engine`** has a single `oto.Player` that lives the whole time and reads from `Engine.Read`. When a song ends, `Read` opens the next one without a gap.
- **Sound processing** (`engine/dsp.go`, `engine/crossfade.go`), configured with `engine.DSP` (commands `replaygain`, `preamp`, `eq`, `crossfade`; saved in `data/state.json`):
  - **ReplayGain:** the gain is read from the file's tags when it opens (`library.ReadGain`: Vorbis/FLAC `REPLAYGAIN_*`, ID3 `TXXX`, MP4 `----`, Opus `R128_*` + 5 dB) and applied to each chunk as it is read, so a gapless change of song changes the gain on the exact sample. Modes: track, album, auto (album in order, track on shuffle) or off; a preamp; never above what the peak allows. Remote songs (Subsonic transcodes) and radio get none.
  - **Crossfade:** when the song has that many seconds left, the queue advances (the next song is announced as usual) and the old source keeps playing underneath as `tail`, fading with equal-power sine/cosine curves until it ends. Not between consecutive songs of the same album in order, nor with repeat-one, the sleep timer's "end of song", remote songs, very short songs (under three fades) or sources without a length. Reading is done in 1024-frame chunks while it is on, to start on time. A manual change of song or a seek cuts it.
  - **Speed and crossfeed:** for audiobooks and podcasts the UI can set a speed (`speed`), done with WSOLA without changing the pitch (`engine/stretch.go`); crossfeed for headphones (`crossfeed`, `engine/crossfeed.go`). See [audio-quality.md](audio-quality.md).
  - **Equalizer:** ten peaking biquads (31 Hz to 16 kHz, one octave wide, RBJ cookbook), only the bands that are not at 0, with 80 % of the biggest boost taken off first; the limiter then catches what still goes over (it runs whenever the EQ or a positive gain is on, not only with boost). Ten bands cost about 5 % of one core at 480 MHz on the RG34XX-SP.
- **Output rate:** `sample_rate` in `audiofilus.json` (44.1, 48, 96 or 192 kHz, from Settings). oto opens one context per process, so changing it restarts the service (`restart`: `Run` returns `ErrRestart` without telling the interface to close, the binary re-executes itself with `syscall.Exec`, and if it was playing it carries on, `State.Resume`). On macOS it starts a new service and exits instead, as on Windows: there `syscall.Exec` spins forever waiting for a preemption signal that one of Apple's audio threads never takes (`proc.Reexec`). With the file at that rate and nothing applied (volume at 100 %, no ReplayGain or EQ), samples go out untouched; PipeWire or PulseAudio may still resample to their own rate, so this is not a bit-perfect path.
- **`oto`** talks to PulseAudio over its protocol, in pure Go. On Knulli everything runs as root without `XDG_RUNTIME_DIR`; `usePulseSocket` points `PULSE_SERVER` to `/var/run/pulse/native`, because otherwise `oto` would fall back to ALSA and clash with PipeWire.
- **Audio output and USB DACs** (`platform/outputs*.go`, `daemon/outputs.go`, Settings → Audio output). Two backends:
  - **PipeWire or PulseAudio** (Knulli, muOS, ROCKNIX, desktop Linux). The service speaks the protocol directly (`jfreymuth/pulse/proto`; no `pactl`), lists the sinks and subscribes to sinks being added or removed and to the default changing. Idle, it costs nothing. A sink with `device.bus = "usb"` is a DAC. Switching sets the default sink and also moves the service's own stream (PulseAudio doesn't move a stream that was moved by hand before). It never lists sinks on volume changes: on the H700, listing them with HDMI connected froze the picture.
  - **Plain ALSA** (ArkOS, TrimUI, EmuELEC). oto opens one card when the context starts and allows one context per process. Before opening the audio, `PickALSAOutput` puts the card in `OTO_ALSA_DEVICE` (`plughw:CARD=<id>`), which our [oto fork](https://github.com/juanvillacortac/oto/tree/alsa-device) tries before `default`. Switching restarts the service, like the output rate, and it keeps playing. `/proc/asound/cards` is read every 2 s to notice a DAC (driver `USB-Audio`). The system's volume keys still move the built-in card's control, so while a DAC is open that volume is read every second while playing and applied in software (`Engine.SetMaster`, after the meter).
- **Automatic** (the default, `audio_output` empty): a DAC that appears gets the music, including one already connected at startup, since Knulli sets its built-in output at boot. When the DAC goes away the music pauses at once (as with headphones), and the output goes back to the one in use before the DAC rather than the one PipeWire picks (it could be HDMI). A plain-ALSA DAC that goes away restarts the service paused. Choosing an output pins it whenever it's connected. Bluetooth is left to the system: Knulli's `knulli-audio set auto` already prefers it.
- **Elsewhere the system does it.** Windows (oto's WASAPI follows the default endpoint), macOS, Android and iOS route to a USB DAC on their own, so `OpenOutputs` returns nil and Settings has no tile. On plain ALSA the interface's own sounds stay on the built-in card: the service holds the DAC through `plughw`, which has no mixing.

## Threads and lock

- The `oto` audio thread calls `Engine.Read`; commands arrive over the socket. All engine state is guarded by `e.mu`.
- **Changing song or seeking** is done with `apply`: it stores the operation in `e.pending` and calls `Player.Seek`, which waits for the current `Read` to finish, empties the buffer and calls `Engine.Seek`, where the operation runs. This way the rest of the previous song's buffer doesn't play.
- **Callbacks** (`OnPlayingChanged`, `OnTrackChanged`) are queued with `emit` and run in another goroutine, never with the lock held or on the audio thread, because the Knulli one runs `mount`.
- **When paused**, `Context.Suspend` is called so the audio device sleeps.

## State and configuration

Next to the binary:

| File | What it is |
|---|---|
| `audiofilus.json` | The configuration; it is written with the default values the first time (`config.Default`) |
| `data/state.json` | The queue, position, shuffle, repeat and volume; saved on pause, on exit and every 15 s while playing |
| `data/audiofilus.log` | The log when the service runs detached (`-detach`) |
| `data/history.jsonl` | Every listen, one JSON line each (`internal/history`): written by the service, read by the interface |
| `data/favorites.json` | Liked songs and ratings, with their title, artist and album (written by the interface) |
| `data/scrobbles.json` | Listens waiting to reach Last.fm or ListenBrainz (no connection) |
| `data/books.json` | Where each audiobook was left: the file and the second (written by the interface, `ui/books.go`) |
| `data/alarm.json` | The alarm: on, time, days, what plays (written by the service, `daemon/alarm.go`) |

On startup, the service restores the queue and position from last time, paused.

The socket lives at `/tmp/audiofilus-<folder hash>.sock`: `/userdata` on Knulli is exFAT and doesn't support sockets, and the hash keeps two installations from clashing. `AUDIOFILUS_HOME` and `AUDIOFILUS_SOCKET` override the folder and the socket.

## Formats

The C libraries are loaded at runtime with purego (`decode/native.go`), without cgo, just like SDL2: Knulli ships them, and so do almost all desktop Linux systems. If one is missing, that format returns `ErrUnsupported` (and the library skips it); MP3 falls back to go-mp3. `AUDIOFILUS_DECODER=go` forces them off (for comparison, and in the tests).

| Format | Decoder | CPU on the RG34XX-SP* | Notes |
|---|---|---|---|
| MP3 | `libmpg123` (C); otherwise `hajimehoshi/go-mp3` | 0.6 % (go-mp3: ~18 %) | |
| Opus (`.opus`, `.ogg`) | `libopusfile` (C) | 1.4 % | Always 48 kHz |
| AAC (`.m4a`, `.mp4`) | `libfdk-aac` (C) + our own MP4 reader (`decode/mp4.go`) | 2.0 % | HE-AAC comes out at double the sample rate. The packages bundle it in `libs.<arch>` (`tools/fdk-aac/build.sh`): Knulli ships it, muOS doesn't |
| ALAC (`.m4a`) | Pure Go (`decode/alac`, from `alicebob/alac`, MIT) + `mp4.go` | 3.7 % | 16 and 24 bits, mono and stereo |
| Ogg Vorbis | Pure Go (`jfreymuth/oggvorbis`) | 2.7 % | |
| FLAC | Pure Go (`mewkiz/flac`) | 5.3 % | Seeks by bisecting frame headers (no seek table needed, ~40 ms on the console), then decodes up to the requested frame |
| WAV, AIFF | our own (`decode/wav.go`, `decode/aiff.go`) | 0.5 % | 8/16/24/32-bit PCM and 32-bit float; uncompressed AIFF-C |
| Modules (`.mod`, `.xm`, `.it`, `.s3m`…) | `libxmp` (C) | — | Recognized by extension; played once, at 48 kHz |
| Console music (`.nsf`, `.nsfe`, `.spc`, `.gbs`, `.vgm`, `.vgz`, `.gym`, `.hes`, `.kss`, `.ay`, `.sap`) | `libgme` (Game_Music_Emu, C++) | — | Emulates the console's sound chip at 48 kHz. A file with several songs (an NSF holds a whole soundtrack) becomes one track per song, `game.nsf#song=3` (`decode.GMEPath`, expanded by the scanner, titled "Game #3" when the file names no song). Songs that loop, or don't say how long they are, last what libgme suggests (2.5 min by default) and fade out in their last 8 s; songs with their own length end by themselves. Seeking emulates up to that point |
| VGM/VGZ with any chip (arcade boards such as Out Run's YM2151 + SegaPCM, QSound, C140, OKIM6295; NES APU, Game Boy, OPL/OPN, K051649 and the rest) | `libvgm` (ValleyBell, C/C++) through a small C layer, `libvgmshim` (`tools/libvgm/shim.cpp`) | `libgme`, then an error | When `libvgmshim` loads, every `.vgm`/`.vgz` plays through it (`internal/decode/vgm.go`), with the GD3 tags (English, or Japanese when that is all there is). Same rules as libgme: 48 kHz, looping songs play two loops and fade out over 8 s, songs without a loop end by themselves; seeking emulates up to that point. `decode.SetVGMAccurate(true)` switches the files opened afterwards to libvgm's cycle-accurate Nuked cores (`vgm_open_ex` with `VGM_ACCURATE`): Nuked OPN2 for the YM2612/YM3438, Nuked OPM for the YM2151, Nuked OPLL for the YM2413, Nuked OPL3 for the YMF262, the YM3812 and the OPL4's (YMF278B) FM part; every other chip keeps its core, either because it has only one or because the default is already the most faithful (MAME SN76496, SameBoy, NSFPlay, superctr's QSound). The default is the faster cores: on a Ryzen 7 5700U one FM chip costs about 0.2-0.8% of a core with them and 3-7% with Nuked (OPN2, OPLL, OPL3), about 20% with Nuked OPM, so on a handheld's Cortex-A53 Nuked OPM is likely not real time. Listing a file (tags, length) always uses the fast cores. Without it, VGMs go to libgme, which only emulates the Genesis and Master System chips (SN76489, YM2612, YM2413): a file that uses none of those fails with "VGM chips not emulated" instead of playing silence (`vgmchips.go`), and the VGMRips source hides those packs (`decode.VGMFullChips`) |
| 8-bit computers: SID (`.sid`), YM (`.ym`), VTX (`.vtx`), PT3 (`.pt3`) | Pure Go (`internal/chip`, `decode/chip.go`) | ~1.2 % (SID), ~0.4 % (AY) on the PC | Own emulation, no C library, so it works the same on every platform including phones. **AY-3-8910/YM2149** after ayumi (its DAC tables; the chip steps are averaged per output sample instead of its long FIR). **YM** files (YM2/3/3b/5/6, LHA `-lh5-` compressed or not: `lh5.go`) and **VTX** are register dumps; YM5/6 add the Atari's timer effects (SID voice, digidrums, sync buzzer). **PT3** (Pro Tracker 3 and Vortex Tracker II, TurboSound with two AYs) runs Bulba's replay routine (ported from pt3player) at 50 Hz. **SID**: a 6502 (with the stable illegal opcodes), a SID 6581/8580 model stepped every few cycles (oscillators with sync/ring/noise LFSR, the ADSR with its rate-counter bug and exponential decay, a state-variable filter, the 6581 volume DC that makes `$D418` digis audible), up to three SIDs, and just enough C64 for PSID/RSID: memory banking through `$01`, both CIAs (timer IRQ and NMI), the VIC raster IRQ, and a few instructions at the KERNAL's usual IRQ/NMI addresses instead of its ROM. A `.sid` with several songs becomes one track per song, the same way as libgme files (`IsGMEFile`/`GMETracks` route these extensions to `internal/chip`). Songs last what the HVSC's `DOCUMENTS/Songlengths.md5` says when the collection is there (looked up to six folders up), else 3 minutes with an 8 s fade; YM/VTX/PT3 play once to their end. Seeking runs the CPU without rendering (`chip.Skipper`): the SIDs step 2000 cycles at a time, AY dumps just apply registers |
| WMA (`.wma`: WMA 1/2, Pro, Lossless, Voice) | FFmpeg 8.1 (C, LGPL) cut down to the ASF demuxer and the WMA decoders, through a small C layer: `libavshim` (`tools/ffmpeg/shim.c`) | — | Recognized by its ASF header. The shim opens the file, gives interleaved stereo float32 at the file's rate (mono goes to both sides; with more channels, the front left and right), the length and the seek, so Go never reads an FFmpeg struct (`decode/av.go`). Seeking is sample-accurate: WMA blocks carry their packet's time, a few blocks ahead of the audio they decode to, so the shim takes the first block's time as frame 0, snaps the millisecond stamps to the fixed block size, drops what comes before the target, and seeks further back when ASF's approximate seek lands late. Tags are read in Go (`internal/tags`): see below |
| DSD (`.dsf`, `.dff`) | Pure Go (`decode/dsd.go`) | ~32 % at 480 MHz (DSD64) | Two FIR stages (1-bit straight to 88.2 kHz with table lookups, then 44.1 kHz) at -6 dB; DST-compressed DFF is not supported; DSD256 may not keep up on a handheld |

\* Decoding only, in % of one core at 1.5 GHz (`audiofilus bench`, 2026-10-17), with one minute of a real song.

Libraries are looked up first in `libs.<arch>` next to the binary (`libs.aarch64`, `libs.x86_64`, as PortMaster does), then where the system has them. That is how the handhelds get **libgme**, which none of their systems ship: `tools/libgme/build.sh` compiles libgme 0.6.5 with zig (`mise install zig`, or `nix develop .#tools`) against glibc 2.17, with libc++ and zlib (for VGZ) built in, so it only needs the base libc and loads on old systems like ArkOS. The release workflow runs it (zig through mise-action), and `build.sh` puts it, with its LGPL license and a pointer to its source, in the PortMaster zip, the `.muxapp` and the Linux tarballs. `tools/libvgm/build.sh` does the same for **libvgm** (a pinned commit, since it has no releases) plus `shim.cpp`, into one self-contained `libvgmshim.so` (about 1.1 MB per architecture, zlib built in); it ships next to libgme, with `libvgm-LICENSE.txt` listing each source file's license (libvgm has no single license: most files are BSD-3-Clause, some sound cores are GPL-2.0 or LGPL-2.1+, so the library as a whole is GPL-2.0) and `libvgm-SOURCE.txt`. On Windows there is no libgme or libvgm yet. `tools/ffmpeg/build.sh` builds **libavshim** the same way: FFmpeg 8.1.3 configured with `--disable-everything` plus the ASF demuxer and the WMA decoders, no GPL or nonfree parts (so LGPL-2.1+), static, linked with `shim.c` into one `libavshim.so` of about 1.2 MB per architecture (`-Bsymbolic`, as FFmpeg's own shared builds, for its ARM assembly). Since audiofilus ships its own build, it never loads a system FFmpeg, whose structs change between versions. More formats (APE, WavPack, Musepack...) are a matter of adding decoders and demuxers to `FORMATS` in the script and the extension to `decode.Extensions`. The same script builds the Windows DLL (`windows`, called by `tools/windows/dlls.sh`) and the Android libraries (`android`, with the NDK, called by `android/libs.sh`).

**Tags** are read by `internal/tags.ReadFrom`, which every package uses instead of `dhowden/tag.ReadFrom`: it reads ASF headers itself (the content description, the extended content description with `WM/AlbumTitle`, `WM/TrackNumber`, `WM/PartOfSet`, `WM/Year`, `WM/Picture`, `REPLAYGAIN_*`..., and the Metadata and Metadata Library objects inside the header extension, where pictures over 64 KB go) and hands everything else to `dhowden/tag`. WMA tags show up even where `libavshim` is missing; writing them is not supported.

On Windows the same libraries are loaded as DLLs (`decode/native_windows.go`), looked up first in the program's folder: `libmpg123-0.dll`, `libopusfile-0.dll` (with `libopus-0.dll` and `libogg-0.dll`), `libxmp-4.dll` or `libxmp.dll`, `libgme.dll`, `libfdk-aac-2.dll` and `libavshim.dll`. The Windows zip carries them all: `tools/windows/dlls.sh` takes the MSYS2 (mingw64) builds with their dependencies, resolved from the MSYS2 package database and checked with `objdump` (libstdc++, libgcc, libwinpthread, zlib), and `tools/windows/fdk-aac.sh` builds fdk-aac with zig, since MSYS2 no longer ships it (and `tools/ffmpeg/build.sh windows`, libavshim). Their licenses and versions go in `licenses/` (`windows-dlls-SOURCE.txt`). CI loads them on a Windows runner and decodes MP3, AAC, Opus and WMA with them (`TestRequireNative`). Without the DLLs Windows still plays MP3 (go-mp3, also for MP3 radio: `decode/mp3stream.go`), FLAC, Ogg Vorbis, ALAC, WAV and AIFF.

**CUE sheets:** an album ripped to one file with a `.cue` shows up as its tracks. Each track is a path `album.flac#t=start,end` (`decode.CuePath`) that travels through the queue like any other; `decode.Open` opens it as a segment of the file (`OpenSegment`, sample-accurate start and end), the scanner replaces the big file with the sheet's tracks (`library.withCues`) and their titles come from the sheet (`library.ReadCueTrack`). Covers, ReplayGain and MPRIS art use the file's tags.

Tags (title, artist, album) are read by `dhowden/tag`.

## Windows

The service and the interface build for Windows without cgo (`GOOS=windows`): Ebitengine draws with DirectX and oto plays through WASAPI. What changes:

- **Socket:** the same Unix socket, in `%TEMP%` (Windows 10 1803 and later support `AF_UNIX`).
- **Starting the service:** `audiofilus.exe daemon -detach` relaunches it as a detached process with no console (`cmd/audiofilus/detach_windows.go`); the interface starts it hidden (`proc.Hidden`), and the same goes for yt-dlp and ffmpeg.
- **Interface:** built with `-H windowsgui`, so no console window opens behind it. The battery indicator uses `GetSystemPowerStatus`.
- **Not on Windows:** reading the controller from the service (evdev), headset keys, the power button and every handheld integration. Files that need Linux end in `_linux.go`, with a `_other.go` (or `detect_other.go`) twin that compiles elsewhere and does nothing. The interface still gets keyboard and controller input through its window.
- **System volume:** not read or changed (`desktop.SystemVolume` uses `pactl`, which isn't there); the app's own volume works.

CI runs the tests on `windows-latest` and a smoke test: start the service, play the test tones with a virtual sound card, and quit.
