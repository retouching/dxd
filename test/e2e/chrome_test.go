//go:build e2e

package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"
)

// chrome is a Chrome without a window, driven through a pipe with the DevTools protocol.
type chrome struct {
	requests *os.File
	answers  *bufio.Reader
	session  string
	next     int
}

func findChrome(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the pipe to Chrome needs ExtraFiles, which Go does not have on Windows")
	}
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	t.Fatal("the end-to-end tests need Chrome or Chromium")
	return ""
}

// openChrome opens a page. Chrome cannot reach any other address than this machine.
func openChrome(t *testing.T, url string) *chrome {
	t.Helper()
	fromTest, requests, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	answers, toTest, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	command := exec.CommandContext(ctx, findChrome(t),
		"--headless=new", "--remote-debugging-pipe", "--user-data-dir="+t.TempDir(), "--window-size=800,800", "--no-first-run",
		"--disable-background-networking", "--disable-component-update", "--disable-sync", "--disable-gpu",
		"--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE localhost, EXCLUDE *.localhost", "about:blank")
	command.ExtraFiles = []*os.File{fromTest, toTest} // descriptors 3 and 4
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	_, _ = fromTest.Close(), toTest.Close()
	c := &chrome{requests: requests, answers: bufio.NewReader(answers)}
	t.Cleanup(func() {
		_, _ = c.requests.WriteString(`{"id": 0, "method": "Browser.close"}` + "\x00")
		stop := time.AfterFunc(10*time.Second, cancel)
		_ = command.Wait()
		stop.Stop()
		cancel()
		_, _ = requests.Close(), answers.Close()
	})
	var target struct {
		TargetID string `json:"targetId"`
	}
	c.call(t, "Target.createTarget", map[string]any{"url": url}, &target)
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	c.call(t, "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true}, &attached)
	c.session = attached.SessionID
	return c
}

// call sends a command and waits for its answer. Events in between are ignored.
func (c *chrome) call(t *testing.T, method string, params map[string]any, result any) {
	t.Helper()
	c.next++
	message := map[string]any{"id": c.next, "method": method, "params": params}
	if c.session != "" {
		message["sessionId"] = c.session
	}
	data, err := json.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.requests.Write(append(data, 0)); err != nil {
		t.Fatal(err)
	}
	for {
		line, err := c.answers.ReadBytes(0)
		if err != nil {
			t.Fatalf("chrome stopped during %s: %v", method, err)
		}
		var answer struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal(bytes.TrimRight(line, "\x00"), &answer); err != nil {
			t.Fatal(err)
		}
		if answer.ID != c.next {
			continue
		}
		if answer.Error != nil {
			t.Fatalf("%s: %s", method, answer.Error)
		}
		if err := json.Unmarshal(answer.Result, result); err != nil {
			t.Fatal(err)
		}
		return
	}
}

// red returns the share of red pixels on the screen, from 0 to 1.
func (c *chrome) red(t *testing.T) float64 {
	t.Helper()
	var shot struct {
		Data []byte `json:"data"`
	}
	c.call(t, "Page.captureScreenshot", map[string]any{"format": "png"}, &shot)
	picture, err := png.Decode(bytes.NewReader(shot.Data))
	if err != nil {
		t.Fatal(err)
	}
	var count float64
	area := picture.Bounds()
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			pixel, _ := color.NRGBAModel.Convert(picture.At(x, y)).(color.NRGBA)
			if pixel.R > 200 && pixel.G < 60 && pixel.B < 60 {
				count++
			}
		}
	}
	return count / float64(area.Dx()*area.Dy())
}
