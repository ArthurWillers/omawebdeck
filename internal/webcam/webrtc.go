package webcam

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/avw/omawebdeck/internal/config"
	"github.com/pion/ice/v4"
	"github.com/pion/interceptor"
	"github.com/pion/rtcp"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media/ivfwriter"
	"github.com/pion/webrtc/v4/pkg/media/samplebuilder"
)

type Transform struct {
	MirrorH bool `json:"mirror_h"`
	FlipV   bool `json:"flip_v"`
	Rotate  int  `json:"rotate"` // 0, 90, 180, 270
	Width   int  `json:"width"`
	Height  int  `json:"height"`
}

type Status struct {
	Enabled     bool   `json:"enabled"`
	Live        bool   `json:"live"`
	Device      string `json:"device"`
	DeviceReady bool   `json:"device_ready"`
	FFmpegReady bool   `json:"ffmpeg_ready"`
	Codec       string `json:"codec,omitempty"`
	Packets     uint64 `json:"packets"`
	Frames      uint64 `json:"frames"`
	LastError   string `json:"last_error,omitempty"`
	SetupHint   string `json:"setup_hint,omitempty"`
}

type Manager struct {
	mu        sync.Mutex
	cfgStore  *config.Store
	udpMux    ice.UDPMux
	pc        *webrtc.PeerConnection
	cancel    context.CancelFunc
	live      bool
	codec     string
	lastErr   string
	packets   atomic.Uint64
	frames    atomic.Uint64
	listeners []func(Status)
}

func NewManager(store *config.Store) *Manager {
	m := &Manager{cfgStore: store}
	if conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: 8444}); err == nil {
		m.udpMux = webrtc.NewICEUDPMux(nil, conn)
		log.Printf("[webcam] WebRTC ICE UDP mux listening on :8444")
	} else {
		log.Printf("[webcam] warning: could not bind UDP :8444 (%v), using ephemeral ICE ports", err)
	}
	return m
}

func (m *Manager) OnChange(fn func(Status)) {
	m.mu.Lock()
	m.listeners = append(m.listeners, fn)
	m.mu.Unlock()
}

func (m *Manager) notify() {
	st := m.Status()
	m.mu.Lock()
	listeners := append([]func(Status){}, m.listeners...)
	m.mu.Unlock()
	for _, fn := range listeners {
		fn(st)
	}
}

func (m *Manager) Status() Status {
	cfg := m.cfgStore.Get().Webcam
	dev, devReady := resolveDevice(cfg.Device)
	_, ffErr := exec.LookPath(cfg.FFmpegBinary)
	ffReady := ffErr == nil

	m.mu.Lock()
	live := m.live
	codec := m.codec
	lastErr := m.lastErr
	m.mu.Unlock()

	var hint string
	if !devReady {
		hint = "Install v4l2loopback-dkms and run: sudo modprobe v4l2loopback devices=1 video_nr=10 card_label=\"OmaWebDeck Cam\" exclusive_caps=1"
	} else if !ffReady {
		hint = "Install ffmpeg to pipe WebRTC video into " + dev
	}

	return Status{
		Enabled:     cfg.Enabled,
		Live:        live,
		Device:      dev,
		DeviceReady: devReady,
		FFmpegReady: ffReady,
		Codec:       codec,
		Packets:     m.packets.Load(),
		Frames:      m.frames.Load(),
		LastError:   lastErr,
		SetupHint:   hint,
	}
}

// HandleOffer accepts a WebRTC SDP offer from Safari iOS and returns an SDP answer.
func (m *Manager) HandleOffer(offer webrtc.SessionDescription, tr Transform) (*webrtc.SessionDescription, error) {
	cfg := m.cfgStore.Get().Webcam
	if !cfg.Enabled {
		return nil, errors.New("webcam is disabled in config.toml")
	}
	if tr.Rotate != 0 && tr.Rotate != 90 && tr.Rotate != 180 && tr.Rotate != 270 {
		return nil, fmt.Errorf("invalid rotate value %d", tr.Rotate)
	}
	if tr.Width < 0 || tr.Width > 3840 || tr.Height < 0 || tr.Height > 2160 {
		return nil, fmt.Errorf("invalid dimensions %dx%d", tr.Width, tr.Height)
	}

	// Cleanly tear down any existing camera session (e.g. lens switch or reconnect)
	m.Stop()

	me := &webrtc.MediaEngine{}
	if err := me.RegisterDefaultCodecs(); err != nil {
		return nil, fmt.Errorf("register codecs: %w", err)
	}

	// Register default interceptors (CRITICAL: enables NACK packet retransmission over Wi-Fi + RTCP reports!)
	ir := &interceptor.Registry{}
	if err := webrtc.RegisterDefaultInterceptors(me, ir); err != nil {
		return nil, fmt.Errorf("register interceptors: %w", err)
	}

	se := webrtc.SettingEngine{}
	if m.udpMux != nil {
		se.SetICEUDPMux(m.udpMux)
	}
	api := webrtc.NewAPI(
		webrtc.WithMediaEngine(me),
		webrtc.WithInterceptorRegistry(ir),
		webrtc.WithSettingEngine(se),
	)
	pc, err := api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return nil, fmt.Errorf("new peer connection: %w", err)
	}

	if _, err := pc.AddTransceiverFromKind(webrtc.RTPCodecTypeVideo, webrtc.RTPTransceiverInit{
		Direction: webrtc.RTPTransceiverDirectionRecvonly,
	}); err != nil {
		_ = pc.Close()
		return nil, fmt.Errorf("add video transceiver: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	m.mu.Lock()
	m.pc = pc
	m.cancel = cancel
	m.lastErr = ""
	m.codec = ""
	m.packets.Store(0)
	m.frames.Store(0)
	m.mu.Unlock()

	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		log.Printf("[webcam] peer state: %s", state.String())
		switch state {
		case webrtc.PeerConnectionStateConnected:
			m.mu.Lock()
			m.live = true
			m.mu.Unlock()
			m.notify()
		case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateClosed, webrtc.PeerConnectionStateDisconnected:
			m.mu.Lock()
			if m.pc == pc {
				m.live = false
			}
			m.mu.Unlock()
			cancel()
			m.notify()
		}
	})

	pc.OnTrack(func(track *webrtc.TrackRemote, receiver *webrtc.RTPReceiver) {
		if track.Kind() != webrtc.RTPCodecTypeVideo {
			return
		}
		mime := strings.ToLower(track.Codec().MimeType)
		log.Printf("[webcam] video track started: %s", mime)

		m.mu.Lock()
		m.codec = mime
		m.live = true
		m.mu.Unlock()
		m.notify()

		sendPLI := func() {
			_ = pc.WriteRTCP([]rtcp.Packet{
				&rtcp.PictureLossIndication{MediaSSRC: uint32(track.SSRC())},
			})
		}

		// Request an immediate keyframe on startup and periodically so decoders stay clean.
		go func() {
			sendPLI()
			time.Sleep(300 * time.Millisecond)
			sendPLI()
			ticker := time.NewTicker(3 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					sendPLI()
				}
			}
		}()

		m.pumpTrackToV4L2(ctx, track, mime, cfg, tr, sendPLI)
	})

	if err := pc.SetRemoteDescription(offer); err != nil {
		m.Stop()
		return nil, fmt.Errorf("set remote description: %w", err)
	}

	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		m.Stop()
		return nil, fmt.Errorf("create answer: %w", err)
	}

	gatherComplete := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(answer); err != nil {
		m.Stop()
		return nil, fmt.Errorf("set local description: %w", err)
	}

	select {
	case <-gatherComplete:
	case <-time.After(5 * time.Second):
	}

	return pc.LocalDescription(), nil
}

func buildVideoFilter(tr Transform, cfg config.WebcamConfig) string {
	w, h := tr.Width, tr.Height
	if w <= 0 || h <= 0 {
		w, h = cfg.Width, cfg.Height
	}
	if w <= 0 {
		w = 1920
	}
	if h <= 0 {
		h = 1080
	}
	pixFmt := cfg.PixelFormat
	if pixFmt == "" {
		pixFmt = "yuyv422"
	}

	var filters []string
	switch tr.Rotate {
	case 90:
		filters = append(filters, "transpose=1")
	case 180:
		filters = append(filters, "hflip", "vflip")
	case 270:
		filters = append(filters, "transpose=2")
	}
	if tr.MirrorH {
		filters = append(filters, "hflip")
	}
	if tr.FlipV {
		filters = append(filters, "vflip")
	}
	// Normalize every frame to constant WxH with fast_bilinear so v4l2loopback never breaks stride
	// even when Safari ramps resolution or rotates, while keeping 4K CPU usage low.
	filters = append(filters,
		fmt.Sprintf("scale=%d:%d:flags=fast_bilinear:force_original_aspect_ratio=decrease", w, h),
		fmt.Sprintf("pad=%d:%d:(ow-iw)/2:(oh-ih)/2:black", w, h),
		fmt.Sprintf("format=%s", pixFmt),
	)
	return strings.Join(filters, ",")
}

// isH264Keyframe checks if an Annex-B H.264 sample contains SPS (7) or IDR (5).
func isH264Keyframe(data []byte) bool {
	startCode := []byte{0, 0, 0, 1}
	idx := 0
	for {
		pos := bytes.Index(data[idx:], startCode)
		if pos < 0 {
			break
		}
		nalIdx := idx + pos + 4
		if nalIdx < len(data) {
			nalType := data[nalIdx] & 0x1F
			if nalType == 5 || nalType == 7 {
				return true
			}
		}
		idx = nalIdx
	}
	return false
}

// buildGStreamerCmd constructs a zero-latency GStreamer H.264 -> v4l2sink (sync=false) pipeline
// using avdec_h264 + leaky queue so latency stays ~50ms (lip-sync friendly with PC headset mic)
// and switching camera/mirror/rotate never breaks v4l2loopback caps negotiation.
func buildGStreamerCmd(ctx context.Context, dev string, tr Transform, cfg config.WebcamConfig) (*exec.Cmd, string) {
	if _, err := exec.LookPath("gst-launch-1.0"); err != nil {
		return nil, ""
	}
	if _, err := exec.LookPath("gst-inspect-1.0"); err != nil {
		return nil, ""
	}
	hasElem := func(name string) bool {
		return exec.Command("gst-inspect-1.0", name).Run() == nil
	}
	if !hasElem("v4l2sink") || !hasElem("h264parse") || !hasElem("avdec_h264") {
		return nil, ""
	}

	// Keep v4l2loopback output resolution fixed to config (so switching lenses/mirror/front-back
	// never triggers not-negotiated (-4) while Meet/Zoom/Monologue has /dev/video10 open).
	w, h := cfg.Width, cfg.Height
	if w <= 0 {
		w = 1920
	}
	if h <= 0 {
		h = 1080
	}

	args := []string{
		"-q",
		"fdsrc", "fd=0", "!",
		"h264parse", "!",
		"avdec_h264", "max-threads=4", "!",
	}
	if hasElem("videoflip") {
		switch tr.Rotate {
		case 90:
			args = append(args, "videoflip", "video-direction=90r", "!")
		case 180:
			args = append(args, "videoflip", "video-direction=180", "!")
		case 270:
			args = append(args, "videoflip", "video-direction=90l", "!")
		}
		if tr.MirrorH {
			args = append(args, "videoflip", "video-direction=horiz", "!")
		}
		if tr.FlipV {
			args = append(args, "videoflip", "video-direction=vert", "!")
		}
	}
	args = append(args,
		"videoscale", "method=0", "add-borders=true", "!",
		"videoconvert", "!",
		fmt.Sprintf("video/x-raw,format=YUY2,width=%d,height=%d", w, h), "!",
	)
	if hasElem("capssetter") {
		// Safari H.264 SPS often omits VUI framerate (0/1), which v4l2loopback rejects with flow error -5.
		args = append(args, "capssetter", "replace=false", "caps=video/x-raw,framerate=30/1", "!")
	}
	args = append(args,
		"queue", "max-size-buffers=2", "leaky=downstream", "!",
		"v4l2sink", "device="+dev, "sync=false",
	)
	return exec.CommandContext(ctx, "gst-launch-1.0", args...), "gstreamer:avdec_h264"
}

func (m *Manager) pumpTrackToV4L2(ctx context.Context, track *webrtc.TrackRemote, mime string, cfg config.WebcamConfig, tr Transform, sendPLI func()) {
	dev, devReady := resolveDevice(cfg.Device)
	var ffCmd *exec.Cmd
	var ffStdin io.WriteCloser

	var inputFmt string
	switch mime {
	case "video/h264":
		inputFmt = "h264"
	case "video/vp8":
		inputFmt = "ivf"
	default:
		m.setError(fmt.Sprintf("unsupported codec %s (prefer H.264 in Safari)", mime))
		return
	}

	if devReady {
		// Prefer GStreamer (VA-API hardware decode + v4l2sink sync=false = zero DTS drift / lowest latency)
		if inputFmt == "h264" {
			if gstCmd, engine := buildGStreamerCmd(ctx, dev, tr, cfg); gstCmd != nil {
				gstCmd.Stderr = os.Stderr
				stdin, err := gstCmd.StdinPipe()
				if err == nil && gstCmd.Start() == nil {
					ffCmd = gstCmd
					ffStdin = stdin
					log.Printf("[webcam] piping %s -> %s via %s (sync=false, %dx%d)", mime, dev, engine, tr.Width, tr.Height)
				}
			}
		}

		// Fallback to ffmpeg if GStreamer plugins aren't installed yet
		if ffCmd == nil {
			if _, err := exec.LookPath(cfg.FFmpegBinary); err == nil {
				vf := buildVideoFilter(tr, cfg)
				pixFmt := cfg.PixelFormat
				if pixFmt == "" {
					pixFmt = "yuyv422"
				}
				args := []string{
					"-hide_banner",
					"-loglevel", "error",
					"-threads", "0",
					"-fflags", "+genpts+nobuffer+discardcorrupt",
					"-flags", "low_delay",
					"-probesize", "65536",
					"-analyzeduration", "0",
					"-f", inputFmt,
					"-i", "pipe:0",
					"-vf", vf,
					"-r", "30",
					"-pix_fmt", pixFmt,
					"-f", "v4l2",
					dev,
				}
				ffCmd = exec.CommandContext(ctx, cfg.FFmpegBinary, args...)
				ffCmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
				ffCmd.Stderr = os.Stderr
				stdin, err := ffCmd.StdinPipe()
				if err != nil {
					m.setError(fmt.Sprintf("ffmpeg stdin: %v", err))
				} else if err := ffCmd.Start(); err != nil {
					m.setError(fmt.Sprintf("start ffmpeg: %v", err))
				} else {
					ffStdin = stdin
					log.Printf("[webcam] piping %s -> %s via ffmpeg fallback (%dx%d %s)", mime, dev, tr.Width, tr.Height, pixFmt)
				}
			} else {
				m.setError("ffmpeg not found in PATH")
			}
		}
	} else {
		m.setError("no v4l2loopback device found (stream active in monitor-only mode)")
	}

	// Async writer channel so ffmpeg scaling never blocks ReadRTP() or overflows the UDP buffer!
	frameCh := make(chan []byte, 16)
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		for data := range frameCh {
			if ffStdin == nil {
				continue
			}
			if _, err := ffStdin.Write(data); err != nil {
				m.setError(fmt.Sprintf("write h264: %v", err))
				return
			}
		}
	}()

	defer func() {
		close(frameCh)
		<-writerDone
		if ffStdin != nil {
			_ = ffStdin.Close()
		}
		if ffCmd != nil && ffCmd.Process != nil {
			_ = syscall.Kill(-ffCmd.Process.Pid, syscall.SIGKILL)
			_ = ffCmd.Process.Kill()
			_ = ffCmd.Wait()
		}
		m.mu.Lock()
		m.live = false
		m.mu.Unlock()
		m.notify()
	}()

	if inputFmt == "h264" {
		// 512-packet window handles large 4K IDR keyframes (~150-300 RTP packets) without truncation!
		sb := samplebuilder.New(512, &codecs.H264Packet{}, 90000)
		gotKeyframe := false
		for {
			pkt, _, err := track.ReadRTP()
			if err != nil {
				if !errors.Is(err, io.EOF) && ctx.Err() == nil {
					log.Printf("[webcam] read rtp ended: %v", err)
				}
				return
			}
			m.packets.Add(1)
			sb.Push(pkt)
			for {
				sample := sb.Pop()
				if sample == nil {
					break
				}
				if len(sample.Data) == 0 {
					continue
				}
				if !gotKeyframe {
					if !isH264Keyframe(sample.Data) {
						sendPLI()
						continue
					}
					gotKeyframe = true
				}
				m.frames.Add(1)
				// Copy slice and send non-blocking; if ffmpeg lags, wait for next keyframe cleanly
				buf := make([]byte, len(sample.Data))
				copy(buf, sample.Data)
				select {
				case frameCh <- buf:
				default:
					// Queue full: drop and request a fresh keyframe so decoder never sees broken refs
					gotKeyframe = false
					sendPLI()
				}
			}
		}
	}

	// VP8 fallback
	var ivfw *ivfwriter.IVFWriter
	if ffStdin != nil {
		var err error
		ivfw, err = ivfwriter.NewWith(ffStdin)
		if err != nil {
			m.setError(fmt.Sprintf("ivfwriter: %v", err))
		}
	}
	for {
		pkt, _, err := track.ReadRTP()
		if err != nil {
			if !errors.Is(err, io.EOF) && ctx.Err() == nil {
				log.Printf("[webcam] read rtp ended: %v", err)
			}
			return
		}
		m.packets.Add(1)
		if ivfw != nil {
			if err := ivfw.WriteRTP(pkt); err != nil {
				m.setError(fmt.Sprintf("write ivf: %v", err))
				return
			}
		}
	}
}

func (m *Manager) setError(msg string) {
	log.Printf("[webcam] %s", msg)
	m.mu.Lock()
	m.lastErr = msg
	m.mu.Unlock()
	m.notify()
}

func (m *Manager) Stop() {
	m.mu.Lock()
	pc := m.pc
	cancel := m.cancel
	m.pc = nil
	m.cancel = nil
	m.live = false
	m.codec = ""
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if pc != nil {
		_ = pc.Close()
	}
	m.notify()
}

// resolveDevice finds an explicit or auto-detected Linux v4l2loopback virtual camera device.
func resolveDevice(configured string) (string, bool) {
	configured = strings.TrimSpace(configured)
	if configured != "" && configured != "auto" {
		if _, err := os.Stat(configured); err == nil {
			return configured, true
		}
		return configured, false
	}

	entries, err := filepath.Glob("/sys/devices/virtual/video4linux/video*")
	if err != nil || len(entries) == 0 {
		return "/dev/video10", false
	}
	sort.Strings(entries)
	name := filepath.Base(entries[0])
	dev := filepath.Join("/dev", name)
	if _, err := os.Stat(dev); err == nil {
		return dev, true
	}
	return dev, false
}
