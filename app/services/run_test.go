package services

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"life/core/editflow"
)

// runApp opens an app with running enabled (and config extra), and an item
// whose body is body.
func runApp(t *testing.T, extra, body string) (*App, *recorder, string) {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash here")
	}
	e := newEnv(t)
	e.writeConfig(t, "timezone = \"Europe/Brussels\"\n[app.run]\nenabled = true\n"+extra)
	a, rec := newApp(t, e, nil)
	it := must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "Script", Body: body}))
	return a, rec, it.ID
}

// waitDone waits for run id to end and returns its end and its output by
// stream.
func waitDone(t *testing.T, rec *recorder, id string) (RunDone, map[string]string) {
	t.Helper()
	// A guard against a run that never ends, not a speed check: a Windows
	// runner took over 10 s to start python3 once.
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		rec.mu.Lock()
		out := map[string]string{}
		var done *RunDone
		for i, name := range rec.events {
			switch d := rec.data[i].(type) {
			case RunOutput:
				if name == EventRunOutput && d.ID == id {
					out[d.Stream] += d.Text
				}
			case RunDone:
				if name == EventRunDone && d.ID == id {
					done = &d
				}
			}
		}
		rec.mu.Unlock()
		if done != nil {
			return *done, out
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("run %s did not end", id)
	return RunDone{}, nil
}

const script = "Text\n\n```bash run\necho out; echo err >&2; pwd; exit 3\n```\n\n```bash\necho not runnable\n```\n\n" +
	"```bash run\nsleep 30 & sleep 30; echo never\n```\n\n```ruby run\nputs 1\n```\n"

func TestRunBlock(t *testing.T) {
	a, rec, id := runApp(t, "", script)
	run := must[string](t)(a.Run.Start(id, 0))
	done, out := waitDone(t, rec, run)
	if out["stdout"] != "out\n"+mustHome(t, a)+"\n" || out["stderr"] != "err\n" {
		t.Errorf("output %q", out)
	}
	if done.Exit != 3 || done.Error != "" || done.Cut || done.TimedOut || done.Stopped {
		t.Errorf("done %+v", done)
	}
}

func mustHome(t *testing.T, _ *App) string {
	t.Helper()
	home := must[string](t)(os.UserHomeDir())
	if runtime.GOOS == "windows" && len(home) > 2 && home[1] == ':' {
		// bash on Windows (Git Bash) prints C:\Users\x as /c/Users/x.
		home = "/" + strings.ToLower(home[:1]) + filepath.ToSlash(home[2:])
	}
	return home
}

// saveBody saves a new body through the editor, as the app does.
func saveBody(t *testing.T, a *App, it *Item, body string) {
	t.Helper()
	d := must[*editflow.Draft](t)(a.Items.Edit(it.ID))
	old := it.Body
	content := strings.Replace(d.Content, old, body, 1)
	if content == d.Content {
		t.Fatalf("body not found in the draft:\n%s", d.Content)
	}
	must[*SubmitResult](t)(a.Items.Submit(d.ID, content))
}

func TestRunRefuses(t *testing.T) {
	a, _, id := runApp(t, "", script)
	for name, tc := range map[string]struct {
		block int
		want  string
	}{
		"no such block":            {5, "no runnable block 6"},
		"negative block":           {-1, "no runnable block 0"},
		"language without program": {2, `no program runs "ruby"`},
	} {
		if _, err := a.Run.Start(id, tc.block); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", name, err, tc.want)
		}
	}
	if _, err := a.Run.Start("01ARZ3NDEKTSV4RRFFQ69G5FAV", 0); err == nil {
		t.Error("ran a block of an item that does not exist")
	}

	off, _ := newApp(t, newEnv(t), nil) // [app.run] not enabled
	it := must[*Item](t)(off.Items.Create(NewItem{Type: "note", Title: "S", Body: script}))
	if _, err := off.Run.Start(it.ID, 0); !errors.Is(err, ErrRunOff) || !strings.Contains(err.Error(), "config.toml") {
		t.Errorf("off: err = %v", err)
	}

	phone, _ := newApp(t, newEnv(t), func(o *Options) { o.Platform = AndroidPlatform })
	it = must[*Item](t)(phone.Items.Create(NewItem{Type: "note", Title: "S", Body: script}))
	if _, err := phone.Run.Start(it.ID, 0); !errors.Is(err, ErrNotOnPlatform) {
		t.Errorf("android: err = %v", err)
	}
}

// What runs is the saved body: a block edited in the item runs as saved.
func TestRunUsesSavedBody(t *testing.T) {
	a, rec, id := runApp(t, "", "```bash run\necho first\n```\n")
	it := must[*Item](t)(a.Items.Get(id))
	saveBody(t, a, it, "```bash run\necho second\n```\n")
	_, out := waitDone(t, rec, must[string](t)(a.Run.Start(id, 0)))
	if out["stdout"] != "second\n" {
		t.Errorf("ran %q", out["stdout"])
	}
}

// Stop ends the block and what it started in the background.
func TestRunStop(t *testing.T) {
	a, rec, id := runApp(t, "", script)
	run := must[string](t)(a.Run.Start(id, 1))
	time.Sleep(200 * time.Millisecond)
	start := time.Now()
	a.Run.Stop(run)
	done, out := waitDone(t, rec, run)
	if !done.Stopped || done.Error != "stopped" || done.Exit != -1 || out["stdout"] != "" {
		t.Errorf("done %+v, out %q", done, out)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("stopping took %v: the background sleep kept the run open", time.Since(start))
	}
	if err := a.Run.Stop(run); err != nil {
		t.Errorf("stopping an ended run: %v", err)
	}
}

func TestRunTimeout(t *testing.T) {
	a, rec, id := runApp(t, "timeout = \"300ms\"\n", script)
	done, _ := waitDone(t, rec, must[string](t)(a.Run.Start(id, 1)))
	if !done.TimedOut || done.Error != "stopped after 300ms" {
		t.Errorf("done %+v", done)
	}
}

func TestRunOutputLimit(t *testing.T) {
	a, rec, id := runApp(t, "", "```bash run\nwhile true; do echo 0123456789; done\n```\n")
	a.Run.limit = 1000
	done, out := waitDone(t, rec, must[string](t)(a.Run.Start(id, 0)))
	if !done.Cut || done.Error != "stopped after 1 MB of output" || len(out["stdout"])+len(out["stderr"]) != 1000 {
		t.Errorf("done %+v, %d bytes", done, len(out["stdout"])+len(out["stderr"]))
	}
}

// A block that leaves a process running still ends: the leftover is killed.
func TestRunLeftoverProcess(t *testing.T) {
	a, rec, id := runApp(t, "", "```bash run\nsleep 30 &\necho started\n```\n")
	start := time.Now()
	done, out := waitDone(t, rec, must[string](t)(a.Run.Start(id, 0)))
	if out["stdout"] != "started\n" || done.Exit != 0 || time.Since(start) > 3*time.Second {
		t.Errorf("done %+v, out %q after %v", done, out, time.Since(start))
	}
}

func TestRunPython(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3 here")
	}
	a, rec, id := runApp(t, "", "```python run\nimport sys\nprint(sum(range(5)))\nprint('oops', file=sys.stderr)\n```\n")
	done, out := waitDone(t, rec, must[string](t)(a.Run.Start(id, 0)))
	for k, v := range out { // Python on Windows writes \r\n
		out[k] = strings.ReplaceAll(v, "\r\n", "\n")
	}
	if out["stdout"] != "10\n" || out["stderr"] != "oops\n" || done.Exit != 0 {
		t.Errorf("done %+v, out %q", done, out)
	}
}

func TestRunSettings(t *testing.T) {
	a, _, _ := runApp(t, "", "")
	s := must[*Settings](t)(a.Settings.Get())
	if !s.RunEnabled || !s.Platform.RunCode {
		t.Errorf("settings %+v", s)
	}
}
