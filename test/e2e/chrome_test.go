//go:build e2e

package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"github.com/retouching/dxd/v2/test/waittest"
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
		if t.Failed() {
			c.describe(t)
		}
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

// describe logs what the page shows, to explain a failure.
func (c *chrome) describe(t *testing.T) {
	t.Helper()
	var page struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
	}
	const script = `[location.pathname, ...(window.problems ?? []), document.body.innerText].join("\n")`
	if failure := c.try(t, "Runtime.evaluate", map[string]any{"expression": script}, &page); failure != "" {
		t.Logf("no page to describe: %s", failure)
		return
	}
	t.Logf("the page at the end:\n%s", page.Result.Value)
}

// call sends a command that must work.
func (c *chrome) call(t *testing.T, method string, params map[string]any, result any) {
	t.Helper()
	if failure := c.try(t, method, params, result); failure != "" {
		t.Fatalf("%s: %s", method, failure)
	}
}

// try sends a command and waits for its answer. Events in between are ignored. It returns the error of Chrome, or nothing.
func (c *chrome) try(t *testing.T, method string, params map[string]any, result any) (failure string) {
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
			return string(answer.Error)
		}
		if result == nil {
			return ""
		}
		if err := json.Unmarshal(answer.Result, result); err != nil {
			t.Fatal(err)
		}
		return ""
	}
}

// evaluate runs a script in the page and returns its value as a text. Between two pages, Chrome refuses to run it.
func (c *chrome) evaluate(t *testing.T, script string) string {
	t.Helper()
	var answer struct {
		Result struct {
			Value any `json:"value"`
		} `json:"result"`
		Exception json.RawMessage `json:"exceptionDetails"`
	}
	waittest.Until(t, "Chrome runs "+script, func() bool {
		return c.try(t, "Runtime.evaluate", map[string]any{"expression": script, "returnByValue": true}, &answer) == ""
	})
	if answer.Exception != nil {
		t.Fatalf("%s: %s", script, answer.Exception)
	}
	return fmt.Sprint(answer.Result.Value)
}

// wait runs a script until it gives this value.
func (c *chrome) wait(t *testing.T, what, script, want string) {
	t.Helper()
	waittest.Until(t, what, func() bool { return c.evaluate(t, script) == want })
}

// watch opens a page and keeps every error of its scripts and everything that its policy blocks. problems gives them.
func (c *chrome) watch(t *testing.T, url string) {
	t.Helper()
	const script = `window.problems = [];
		addEventListener("securitypolicyviolation", (event) => problems.push(event.violatedDirective + " blocks " + event.blockedURI));
		addEventListener("error", (event) => problems.push(event.message || "cannot load " + (event.target.src || event.target.href)), true);
		addEventListener("unhandledrejection", (event) => problems.push(String(event.reason)));`
	c.call(t, "Page.enable", nil, nil)
	c.call(t, "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": script}, nil)
	c.call(t, "Page.navigate", map[string]any{"url": url}, nil)
}

func (c *chrome) problems(t *testing.T) string {
	t.Helper()
	return c.evaluate(t, `problems.join("\n")`)
}

// choose gives a file of the disk to the file field of the page.
func (c *chrome) choose(t *testing.T, path string) {
	t.Helper()
	var field struct {
		Result struct {
			ID string `json:"objectId"`
		} `json:"result"`
	}
	c.call(t, "Runtime.evaluate", map[string]any{"expression": `document.querySelector("input[type=file]")`}, &field)
	c.call(t, "DOM.setFileInputFiles", map[string]any{"objectId": field.Result.ID, "files": []string{path}}, nil)
}

// write types a text in a field of the page, in the place of its content.
func (c *chrome) write(t *testing.T, name, text string) {
	t.Helper()
	field := fmt.Sprintf(`document.querySelector(":is(input, textarea)[name=%s]")`, name)
	c.wait(t, "the page has the field "+name, "!!"+field, "true")
	c.evaluate(t, field+".select()")
	c.call(t, "Input.insertText", map[string]any{"text": text}, nil)
}

// press clicks the button or the link with this name. An open dialog hides everything under it.
func (c *chrome) press(t *testing.T, text string) {
	t.Helper()
	c.click(t, "the button "+text, button(text))
}

// enter presses the Enter key on the button or the link with this name. The browser updates the page between two listeners of a real key, and not during the click of a script.
func (c *chrome) enter(t *testing.T, text string) {
	t.Helper()
	element := button(text)
	c.wait(t, "the page has the button "+text, "!!"+element, "true")
	c.evaluate(t, element+".focus()")
	key := map[string]any{"type": "keyDown", "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13, "text": "\r"}
	c.call(t, "Input.dispatchKeyEvent", key, nil)
	key["type"] = "keyUp"
	delete(key, "text")
	c.call(t, "Input.dispatchKeyEvent", key, nil)
}

func button(text string) string {
	return fmt.Sprintf(`[...([...document.querySelectorAll("dialog")].at(-1) ?? document).querySelectorAll("button, a")]
		.find((button) => (button.ariaLabel ?? button.textContent) === %q)`, text)
}

// follow clicks the first link to this path of the site.
func (c *chrome) follow(t *testing.T, path string) {
	t.Helper()
	c.click(t, "a link to "+path, fmt.Sprintf(`[...document.querySelectorAll("a")].find((link) => link.pathname === %q)`, path))
}

// take chooses this option in the list of the page that has it.
func (c *chrome) take(t *testing.T, choice string) {
	t.Helper()
	option := fmt.Sprintf(`[...document.querySelectorAll("select option")].find((option) => option.text === %q)`, choice)
	c.wait(t, "the page has the choice "+choice, "!!"+option, "true")
	c.evaluate(t, fmt.Sprintf(`(({ parentElement: list, value }) => { list.value = value; list.dispatchEvent(new Event("change", { bubbles: true })); })(%s)`, option))
}

func (c *chrome) click(t *testing.T, what, element string) {
	t.Helper()
	c.wait(t, "the page has "+what, "!!"+element, "true")
	c.evaluate(t, element+".click()")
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
