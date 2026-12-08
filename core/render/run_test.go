package render

import (
	"reflect"
	"strings"
	"testing"
)

func TestRunLanguage(t *testing.T) {
	for info, want := range map[string]string{
		"bash run":      "bash",
		"python run":    "python",
		"sh  run extra": "sh",
		"Bash run":      "bash",
		"go run":        "go", // named; whether it runs is configuration
		"bash":          "",
		"run":           "",
		"bash running":  "",
		"run bash":      "",
		"b@sh run":      "",
		"bash {.run}":   "",
		"":              "",
	} {
		if got := runLanguage(info); got != want {
			t.Errorf("runLanguage(%q) = %q, want %q", info, got, want)
		}
	}
}

func TestRunBlocks(t *testing.T) {
	r := New()
	src := "Intro\n\n" +
		"```bash run\necho one\necho two\n```\n\n" +
		"```bash\necho not runnable\n```\n\n" +
		"~~~python run\nprint(3)\n~~~\n\n" +
		"- in a list:\n\n  ```sh run\n  echo four\n  ```\n\n" +
		"> quoted:\n>\n> ```bash run\n> echo five\n> ```\n\n" +
		"    ```bash run\n    indented code is text\n    ```\n\n" +
		"`inline ```bash run``` is text`\n"
	want := []Runnable{
		{"bash", "echo one\necho two\n"},
		{"python", "print(3)\n"},
		{"sh", "echo four\n"},
		{"bash", "echo five\n"},
	}
	if got := r.RunBlocks(src); !reflect.DeepEqual(got, want) {
		t.Fatalf("RunBlocks =\n%q\nwant\n%q", got, want)
	}
	if got := r.RunBlocks("no code"); got != nil {
		t.Errorf("RunBlocks(no code) = %q", got)
	}
}

func TestRunBlockHTML(t *testing.T) {
	r := New()
	html, err := r.HTML("```bash run\necho hi\n```\n\n```bash\nls\n```\n\n```python run\nprint(1)\n```\n", Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<div class="life-run" data-lang="bash" data-block="0">`,
		`<div class="life-run" data-lang="python" data-block="1">`,
		`echo`, // still highlighted inside
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in\n%s", want, html)
		}
	}
	if strings.Count(html, "life-run") != 2 {
		t.Errorf("a block without run is wrapped:\n%s", html)
	}
	if !strings.Contains(html, `<pre class="chroma">`) && !strings.Contains(html, `<pre`) {
		t.Errorf("no code block:\n%s", html)
	}
}
