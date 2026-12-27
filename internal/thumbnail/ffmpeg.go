package thumbnail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/retouching/dxd.moe/internal/metadata"
)

const (
	// maxPixels is the largest frame that ffmpeg decodes. It fits a video in 8K.
	maxPixels = 1 << 26
	// maxPNG is the most that ffmpeg can answer: the pixels of a thumbnail, with room for the format.
	maxPNG = side*side*4 + 64<<10
	// frames is the number of frames that ffmpeg compares to choose the most typical one. Many videos start with a black one.
	frames = 50
	// afterKill is the wait for the output of ffmpeg once it was stopped.
	afterKill = 5 * time.Second
	// versionLimit is the longest wait for the version of ffmpeg.
	versionLimit = 10 * time.Second

	proxyUser = "dxd"
	// contentURL is what ffmpeg asks to the proxy. The name does not exist, so nothing can answer in its place.
	contentURL = "http://file.invalid/content"
)

var (
	errNotFFmpeg = errors.New("the program does not answer like ffmpeg")
	errOldFFmpeg = errors.New("ffmpeg 8.1 or later is needed")

	formatVersion = regexp.MustCompile(`(?m)^libavformat +(\d+)\. *(\d+)\.`)
)

// codecs are the decoders that ffmpeg can use. The others are rare in videos, and each one adds code that reads files of strangers.
func codecs() string {
	return strings.Join([]string{
		"h264", "hevc", "vp8", "vp9", "libvpx", "libvpx-vp9", "av1", "libdav1d", "libaom-av1",
		"mpeg4", "msmpeg4v1", "msmpeg4v2", "msmpeg4", "mpeg1video", "mpeg2video", "h263", "flv", "wmv1", "wmv2", "wmv3", "vc1",
		"theora", "prores", "mjpeg", "png", "webp",
	}, ",")
}

// demuxerOf returns the format that ffmpeg must read for a type of file, or nothing when it cannot give a thumbnail.
// Without this choice, ffmpeg guesses the format, and some of them open other addresses.
func demuxerOf(kind string) string {
	switch kind {
	case "image/heic", "image/heic-sequence", "image/heif", "image/heif-sequence", "image/avif":
		return "mov"
	case "video/mp4", "video/quicktime", "video/x-m4v", "video/3gpp", "video/3gpp2", "audio/mp4", "audio/x-m4a":
		return "mov"
	case "video/webm", "video/matroska", "video/x-matroska":
		return "matroska"
	case "video/x-msvideo":
		return "avi"
	case "video/mp2t":
		return "mpegts"
	case "video/mpeg":
		return "mpeg"
	case "video/x-flv":
		return "flv"
	case "video/x-ms-asf", "video/x-ms-wmv":
		return "asf"
	case "video/ogg", "audio/ogg":
		return "ogg"
	case "audio/mpeg":
		return "mp3"
	case "audio/flac":
		return "flac"
	}
	return ""
}

// ffmpeg reads a frame of a video, the cover of a sound, or a HEIC or AVIF image with the ffmpeg program.
type ffmpeg struct{ path string }

// check runs ffmpeg once, so a wrong path is known before the first video.
func (f ffmpeg) check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, versionLimit)
	defer cancel()
	command := exec.CommandContext(ctx, f.path, "-version") //nolint:gosec // the person who runs dxd chooses the program
	command.Env = []string{}
	command.WaitDelay = afterKill
	answer, err := command.Output()
	if err != nil {
		return err
	}
	return checkVersion(answer)
}

// checkVersion refuses the versions that show one tile of a HEIC photo instead of the whole photo. It reads the version of a library,
// because the one of the program can be any text.
func checkVersion(answer []byte) error {
	version := formatVersion.FindSubmatch(answer)
	if version == nil || !bytes.HasPrefix(answer, []byte("ffmpeg version ")) {
		return errNotFFmpeg
	}
	major, _ := strconv.Atoi(string(version[1]))
	minor, _ := strconv.Atoi(string(version[2]))
	if major < 62 || major == 62 && minor < 12 {
		return errOldFFmpeg
	}
	return nil
}

// picture returns the picture of a file at the size of a thumbnail. Each call of open gives the content from its start.
func (f ffmpeg) picture(ctx context.Context, kind string, open func() (*source, error)) (*image.RGBA, error) {
	wanted := frame{demuxer: demuxerOf(kind), stream: "V:0", choice: fmt.Sprintf("thumbnail=%d,", frames), start: "1", threads: 2} // not the cover of the video
	var err error
	switch kind, _, _ := strings.Cut(kind, "/"); kind {
	case "audio":
		wanted = frame{demuxer: wanted.demuxer, stream: "v:0", threads: 1}
	case "image":
		wanted = frame{demuxer: wanted.demuxer, threads: 1}
		if wanted.stream, err = streamOf(open); err != nil {
			return nil, err
		}
	}
	answer, err := f.run(ctx, wanted, open)
	if errors.Is(err, errNoPicture) && wanted.start != "" { // the video can be shorter
		wanted.start = ""
		answer, err = f.run(ctx, wanted, open)
	}
	if err != nil {
		return nil, err
	}
	config, err := png.DecodeConfig(bytes.NewReader(answer))
	if err == nil && (config.Width > side || config.Height > side) {
		err = fmt.Errorf("%d by %d pixels", config.Width, config.Height)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: answer of ffmpeg: %w", errNoPicture, err)
	}
	picture, err := png.Decode(bytes.NewReader(answer))
	if err != nil {
		return nil, fmt.Errorf("%w: answer of ffmpeg: %w", errNoPicture, err)
	}
	return shrink(picture), nil
}

// streamOf returns the main picture of a HEIC or AVIF image, as ffmpeg names it. Without a name, ffmpeg takes the first tile of a photo.
func streamOf(open func() (*source, error)) (string, error) {
	content, err := open()
	if err != nil {
		return "", err
	}
	picture, found, err := metadata.MainPicture(content, content.size)
	switch {
	case err != nil:
		return "", content.cause(err)
	case !found:
		return "", fmt.Errorf("%w: no main picture", errNoPicture)
	case picture.Grid >= 0:
		return fmt.Sprintf("g:%d", picture.Grid), nil
	}
	return fmt.Sprintf("i:%d", picture.Item), nil
}

// frame tells ffmpeg what to read.
type frame struct {
	demuxer string
	stream  string // in the file
	choice  string // filter that chooses one frame, empty to take the first one
	threads int    // of each decoder: a photo of 48 megapixels has 192 tiles, and as many decoders
	start   string // in seconds, empty for the first frame: from second 0, ffmpeg skips the cover of a sound that starts a bit later
}

// run returns one frame in PNG. ffmpeg reads the content from this process over HTTP, so nothing is written to the disk.
func (f ffmpeg) run(ctx context.Context, wanted frame, open func() (*source, error)) ([]byte, error) {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	content := &proxy{open: open, password: rand.Text()}
	server := &http.Server{Handler: content, ReadHeaderTimeout: limit}
	defer func() { _ = server.Close() }()

	// Pixels are not always square: iw*sar is the width on a screen.
	const shrunk = "min(1,%[1]d/max(iw*sar,ih))"
	filter := fmt.Sprintf("[0:%[2]s]scale=w='max(1,round(iw*sar*"+shrunk+"))':h='max(1,round(ih*"+shrunk+"))',%[3]sformat=rgba", side, wanted.stream, wanted.choice)
	answer := &limitedBuffer{left: maxPNG}
	arguments := []string{"-nostdin", "-loglevel", "quiet"}
	if wanted.start != "" {
		arguments = append(arguments, "-ss", wanted.start)
	}
	arguments = append(arguments, "-protocol_whitelist", "http,tcp", "-codec_whitelist", codecs(),
		"-max_pixels", strconv.Itoa(maxPixels), "-threads", strconv.Itoa(wanted.threads), "-f", wanted.demuxer, "-i", contentURL,
		"-filter_complex_threads", "1", "-filter_complex", filter, "-frames:v", "1", "-codec:v", "png", "-f", "image2pipe", "pipe:1")
	command := exec.CommandContext(ctx, f.path, arguments...) //nolint:gosec // the person who runs dxd chooses the program
	// Other users of the machine can read the arguments of a program, but not its environment.
	address := url.URL{Scheme: "http", User: url.UserPassword(proxyUser, content.password), Host: listener.Addr().String()}
	command.Env = []string{"http_proxy=" + address.String()}
	command.Stdout = answer
	command.WaitDelay = afterKill
	if err := command.Start(); err != nil {
		return nil, errors.Join(err, listener.Close())
	}
	// ffmpeg gets no content before its limits are set.
	if err := restrict(command.Process.Pid); err != nil {
		return nil, errors.Join(fmt.Errorf("limit ffmpeg: %w", err), command.Process.Kill(), listener.Close(), ignoreExit(command.Wait()))
	}
	go func() { _ = server.Serve(listener) }()
	err = command.Wait()
	switch failure := content.failed(); {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case failure != nil:
		return nil, failure
	case err != nil:
		return nil, fmt.Errorf("%w: ffmpeg: %w", errNoPicture, err)
	case answer.data.Len() == 0:
		return nil, fmt.Errorf("%w: no frame", errNoPicture)
	}
	return answer.data.Bytes(), nil
}

// ignoreExit drops the error of a program that was stopped on purpose.
func ignoreExit(err error) error {
	if _, stopped := errors.AsType[*exec.ExitError](err); stopped {
		return nil
	}
	return err
}

// proxy gives the plain content of one file to the ffmpeg process that knows its password.
type proxy struct {
	open     func() (*source, error)
	password string

	mu      sync.Mutex
	failure error
}

func (p *proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte(proxyUser+":"+p.password))
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Proxy-Authorization")), []byte(want)) != 1 {
		w.Header().Set("Proxy-Authenticate", `Basic realm="dxd"`) // ffmpeg only sends the password after this answer
		w.WriteHeader(http.StatusProxyAuthRequired)
		return
	}
	content, err := p.open()
	if err != nil {
		p.fail(err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, "", time.Time{}, content)
	p.fail(content.failure)
}

// fail keeps the first error of the storage: ffmpeg only sees a file that ends too early.
func (p *proxy) fail(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failure == nil {
		p.failure = err
	}
}

func (p *proxy) failed() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.failure
}

var errTooLong = errors.New("answer too long")

// limitedBuffer refuses what does not fit.
type limitedBuffer struct {
	data bytes.Buffer
	left int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.left {
		return 0, errTooLong
	}
	b.left -= len(p)
	return b.data.Write(p)
}
