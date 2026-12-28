package clamav_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

	"github.com/retouching/dxd.moe/internal/clamav"
	"github.com/retouching/dxd.moe/internal/config"
)

const megabyte = 1 << 20

// daemon starts a fake clamd. It gives each connection to a function, then closes it.
func daemon(t *testing.T, network, address string, serve func(net.Conn)) *clamav.Scanner {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), network, address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = connection.Close() }()
				serve(connection)
			}()
		}
	}()
	return clamav.New(config.ClamAV{Network: network, Address: listener.Addr().String(), MaxSize: megabyte})
}

// receive reads a command and the stream that follows it, as clamd does.
func receive(connection io.Reader) (content []byte, err error) {
	reader := bufio.NewReader(connection)
	if command, err := reader.ReadString(0); err != nil || command != "zINSTREAM\x00" {
		return nil, errors.Join(errors.New("wrong command "+command), err)
	}
	for {
		var length uint32
		if err := binary.Read(reader, binary.BigEndian, &length); err != nil {
			return content, err
		}
		if length == 0 {
			return content, nil
		}
		chunk := make([]byte, length)
		if _, err := io.ReadFull(reader, chunk); err != nil {
			return content, err
		}
		content = append(content, chunk...)
	}
}

func TestScan(t *testing.T) {
	t.Parallel()
	for _, network := range []string{"tcp", "unix"} {
		for name, content := range map[string]io.Reader{
			"empty":             strings.NewReader(""),
			"small":             strings.NewReader("hello"),
			"one chunk":         bytes.NewReader(bytes.Repeat([]byte("a"), 64*1024)),
			"large":             bytes.NewReader(bytes.Repeat([]byte("abcdefg"), 50_000)),
			"small pieces":      iotest.OneByteReader(strings.NewReader("hello")),
			"end with the data": iotest.DataErrReader(strings.NewReader("hello")),
			"empty reads":       io.MultiReader(&emptyRead{}, strings.NewReader("hello"), &emptyRead{}, strings.NewReader(" you")),
		} {
			t.Run(network+" "+name, func(t *testing.T) {
				t.Parallel()
				address := "127.0.0.1:0"
				if network == "unix" {
					address = filepath.Join(t.TempDir(), "s")
				}
				received := make(chan []byte, 1)
				scanner := daemon(t, network, address, func(connection net.Conn) {
					got, err := receive(connection)
					if err != nil {
						t.Errorf("stream: %v", err)
					}
					received <- got
					_, _ = connection.Write([]byte("stream: OK\x00"))
				})
				var sent bytes.Buffer
				if threat, err := scanner.Scan(t.Context(), io.TeeReader(content, &sent)); threat != "" || err != nil {
					t.Errorf("Scan() = %q, %v; want a clean file", threat, err)
				}
				if got := <-received; !bytes.Equal(got, sent.Bytes()) {
					t.Errorf("clamd received %d bytes; want the %d bytes of the file", len(got), sent.Len())
				}
			})
		}
	}
}

// emptyRead gives no byte once, then ends.
type emptyRead struct{ done bool }

func (r *emptyRead) Read([]byte) (int, error) {
	if r.done {
		return 0, io.EOF
	}
	r.done = true
	return 0, nil
}

func TestReplies(t *testing.T) {
	t.Parallel()
	for reply, want := range map[string]string{ // the threat, or nothing without a verdict
		"stream: Win.Test.Example-1 FOUND\x00":                     "Win.Test.Example-1",
		"stream: Heuristics.Limits.Exceeded.MaxFileSize FOUND\x00": "Heuristics.Limits.Exceeded.MaxFileSize",
		"INSTREAM size limit exceeded. ERROR\x00":                  "",
		"stream: Can't allocate memory ERROR\x00":                  "",
		"stream: OK":          "",
		"OK\x00":              "",
		"UNKNOWN COMMAND\x00": "",
		"":                    "",
	} {
		scanner := daemon(t, "tcp", "127.0.0.1:0", func(connection net.Conn) {
			_, _ = receive(connection)
			_, _ = io.WriteString(connection, reply)
		})
		threat, err := scanner.Scan(t.Context(), strings.NewReader("hello"))
		if threat != want || errors.Is(err, clamav.ErrUnavailable) != (want == "") {
			t.Errorf("Scan() = %q, %v with the reply %q; want %q", threat, err, reply, want)
		}
	}
}

// TestRefusedStream refuses a stream before its end, as clamd does over StreamMaxLength.
func TestRefusedStream(t *testing.T) {
	t.Parallel()
	scanner := daemon(t, "tcp", "127.0.0.1:0", func(connection net.Conn) {
		_, _ = io.CopyN(io.Discard, connection, 100)
		_, _ = io.WriteString(connection, "INSTREAM size limit exceeded. ERROR\x00")
		_, _ = io.Copy(io.Discard, connection)
	})
	content := &endless{until: time.Now().Add(100 * time.Millisecond)}
	if _, err := scanner.Scan(t.Context(), content); !errors.Is(err, clamav.ErrUnavailable) {
		t.Errorf("Scan() error = %v; want ErrUnavailable", err)
	}
}

// endless gives bytes until a moment.
type endless struct{ until time.Time }

func (r *endless) Read(p []byte) (int, error) {
	if time.Now().After(r.until) {
		return 0, io.EOF
	}
	return len(p), nil
}

// TestUnreadableFile checks that a file that cannot be read to its end is never clean.
func TestUnreadableFile(t *testing.T) {
	t.Parallel()
	for _, cause := range []error{errors.New("disk"), io.ErrUnexpectedEOF} {
		ended := make(chan error, 1)
		scanner := daemon(t, "tcp", "127.0.0.1:0", func(connection net.Conn) {
			_, err := receive(connection)
			ended <- err
			_, _ = io.WriteString(connection, "stream: OK\x00")
		})
		_, err := scanner.Scan(t.Context(), io.MultiReader(strings.NewReader("hello"), iotest.ErrReader(cause)))
		if !errors.Is(err, cause) || errors.Is(err, clamav.ErrUnavailable) {
			t.Errorf("Scan() error = %v; want %v", err, cause)
		}
		if err := <-ended; err == nil {
			t.Error("clamd received the end of the stream; want a closed connection")
		}
	}
}

func TestSilentDaemon(t *testing.T) {
	t.Parallel()
	scanner := daemon(t, "tcp", "127.0.0.1:0", func(connection net.Conn) { _, _ = io.Copy(io.Discard, connection) })
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := scanner.Scan(ctx, strings.NewReader("hello")); !errors.Is(err, clamav.ErrUnavailable) || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Scan() error = %v; want ErrUnavailable after the deadline", err)
	}
	if err := scanner.Check(ctx); err == nil {
		t.Error("Check() error = nil without an answer")
	}
}

func TestScansAtTheSameTime(t *testing.T) {
	t.Parallel()
	const most = 4
	var connections atomic.Int64
	started, release := make(chan struct{}, most+1), make(chan struct{})
	scanner := daemon(t, "tcp", "127.0.0.1:0", func(connection net.Conn) {
		connections.Add(1)
		_, _ = receive(connection)
		started <- struct{}{}
		<-release
		_, _ = io.WriteString(connection, "stream: OK\x00")
	})
	results := make(chan error, most)
	for range most {
		go func() {
			_, err := scanner.Scan(t.Context(), strings.NewReader("hello"))
			results <- err
		}()
	}
	for range most {
		<-started
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := scanner.Scan(ctx, strings.NewReader("hello")); !errors.Is(err, clamav.ErrUnavailable) || connections.Load() != most {
		t.Errorf("Scan() error = %v with %d connections; want ErrUnavailable with %d", err, connections.Load(), most)
	}
	close(release)
	for range most {
		if err := <-results; err != nil {
			t.Errorf("Scan() error = %v; want nil", err)
		}
	}
	if _, err := scanner.Scan(t.Context(), strings.NewReader("hello")); err != nil {
		t.Errorf("Scan() error = %v once the others are done; want nil", err)
	}
}

func TestCheck(t *testing.T) {
	t.Parallel()
	for reply, ready := range map[string]bool{"PONG\x00": true, "COMMAND UNAVAILABLE\x00": false, "": false} {
		scanner := daemon(t, "tcp", "127.0.0.1:0", func(connection net.Conn) {
			if command, err := bufio.NewReader(connection).ReadString(0); command != "zPING\x00" {
				t.Errorf("command = %q, %v; want PING", command, err)
			}
			_, _ = io.WriteString(connection, reply)
		})
		if err := scanner.Check(t.Context()); (err == nil) != ready {
			t.Errorf("Check() error = %v with the reply %q; want ready: %v", err, reply, ready)
		}
	}
	missing := clamav.New(config.ClamAV{Network: "unix", Address: filepath.Join(t.TempDir(), "s")})
	if err := missing.Check(t.Context()); err == nil {
		t.Error("Check() error = nil without clamd")
	}
	if _, err := missing.Scan(t.Context(), strings.NewReader("hello")); !errors.Is(err, clamav.ErrUnavailable) {
		t.Errorf("Scan() error = %v without clamd; want ErrUnavailable", err)
	}
}

func TestCovers(t *testing.T) {
	t.Parallel()
	scanner := clamav.New(config.ClamAV{MinSize: megabyte, MaxSize: 2 * megabyte})
	for size, want := range map[int64]bool{0: false, megabyte - 1: false, megabyte: true, 2 * megabyte: true, 2*megabyte + 1: false} {
		if got := scanner.Covers(size); got != want {
			t.Errorf("Covers(%d) = %v; want %v", size, got, want)
		}
	}
	var none *clamav.Scanner
	if none.Covers(megabyte) {
		t.Error("Covers() = true without an antivirus")
	}
}
