// Package clamav asks clamd, the daemon of ClamAV, whether a file is a threat.
package clamav

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"github.com/retouching/dxd.moe/internal/config"
)

// ErrUnavailable means that clamd gave no verdict. The file must then be refused.
var ErrUnavailable = errors.New("file not scanned")

const (
	// timeout is the longest that a scan takes, with its wait. clamd stops after 2 minutes by default.
	timeout = 10 * time.Minute
	// checkTimeout is the longest wait for the first answer of clamd.
	checkTimeout = 5 * time.Second
	// maxScans is how many files dxd sends at the same time. clamd keeps a copy of each one during its scan.
	maxScans = 4
	// chunkSize is how much of a file goes in one chunk.
	chunkSize = 64 * 1024
	// lengthSize is the size of the length that comes before each chunk.
	lengthSize = 4
	// maxReply is the most that dxd reads of a reply.
	maxReply = 4096
)

// Scanner sends files to one clamd. A nil Scanner scans nothing.
type Scanner struct {
	settings config.ClamAV
	turns    chan struct{}
}

// New returns a scanner.
func New(settings config.ClamAV) *Scanner {
	return &Scanner{settings: settings, turns: make(chan struct{}, maxScans)}
}

// Covers tells whether a file of this size must be scanned.
func (s *Scanner) Covers(size int64) bool {
	return s != nil && size >= s.settings.MinSize && size <= s.settings.MaxSize
}

// Check returns an error if clamd is not ready.
func (s *Scanner) Check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	reply, err := s.ask(ctx, "PING", func(io.Writer) error { return nil })
	if err == nil && reply != "PONG" {
		err = fmt.Errorf("clamd answers %q", reply)
	}
	return err
}

// Scan returns the name of the threat that clamd finds in a file, or nothing for a clean file.
func (s *Scanner) Scan(ctx context.Context, content io.Reader) (threat string, err error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	select {
	case s.turns <- struct{}{}:
		defer func() { <-s.turns }()
	case <-ctx.Done():
		return "", fmt.Errorf("%w: %w", ErrUnavailable, ctx.Err())
	}
	reply, err := s.ask(ctx, "INSTREAM", func(connection io.Writer) error { return sendChunks(connection, content) })
	if failure, ok := errors.AsType[*contentError](err); ok {
		return "", failure.cause
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if verdict, ok := strings.CutPrefix(reply, "stream: "); ok {
		if verdict == "OK" {
			return "", nil
		}
		if threat, found := strings.CutSuffix(verdict, " FOUND"); found {
			return threat, nil
		}
	}
	return "", fmt.Errorf("%w: clamd answers %q", ErrUnavailable, reply)
}

// ask sends a command and what follows it, then returns the reply.
func (s *Scanner) ask(ctx context.Context, command string, send func(io.Writer) error) (string, error) {
	connection, err := (&net.Dialer{}).DialContext(ctx, s.settings.Network, s.settings.Address)
	if err != nil {
		return "", err
	}
	defer func() { _ = connection.Close() }()
	// Closing the connection ends the reads and the writes that wait.
	defer context.AfterFunc(ctx, func() { _ = connection.Close() })()

	// The "z" ends the command and the reply with a zero byte.
	_, err = io.WriteString(connection, "z"+command+"\x00")
	if err == nil {
		err = send(connection)
	}
	if _, ok := errors.AsType[*contentError](err); ok {
		return "", err
	}
	// clamd can refuse a stream before its end. Its reply then tells more than the failed write.
	reply, readErr := bufio.NewReader(io.LimitReader(connection, maxReply)).ReadString(0)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if readErr != nil {
		return "", errors.Join(err, fmt.Errorf("incomplete reply of clamd: %w", readErr))
	}
	return strings.TrimSuffix(reply, "\x00"), nil
}

// contentError is a failure of the file, not of clamd.
type contentError struct{ cause error }

// Error returns the text of the failure.
func (e *contentError) Error() string { return e.cause.Error() }

// sendChunks sends a file in the form that INSTREAM takes: the length of each chunk, then its bytes. A chunk without bytes is the end.
func sendChunks(connection io.Writer, content io.Reader) error {
	buffer := make([]byte, lengthSize+chunkSize)
	for {
		n, err := content.Read(buffer[lengthSize:])
		if err != nil && !errors.Is(err, io.EOF) {
			return &contentError{err}
		}
		if n > 0 {
			binary.BigEndian.PutUint32(buffer, uint32(n)) //nolint:gosec // at most chunkSize
			if _, err := connection.Write(buffer[:lengthSize+n]); err != nil {
				return err
			}
		}
		if err != nil {
			_, err := connection.Write(make([]byte, lengthSize))
			return err
		}
	}
}
