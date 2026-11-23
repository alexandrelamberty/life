package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"life/core/items"
	"life/core/model"
)

// resolve turns a ref into one item. When several items match and a terminal
// is attached, the user picks one (fzf when installed, else a numbered list);
// without a terminal the AmbiguousError is returned (exit code 4).
func (e *env) resolve(ctx context.Context, a *app, t model.ItemType, ref string) (*model.Item, error) {
	it, err := a.items.Resolve(ctx, t, ref)
	var amb *items.AmbiguousError
	if !errors.As(err, &amb) || !e.stdinTTY {
		return it, err
	}
	return e.pick(amb)
}

func (e *env) pick(amb *items.AmbiguousError) (*model.Item, error) {
	lines := make([]string, len(amb.Matches))
	for i, it := range amb.Matches {
		lines[i] = fmt.Sprintf("%s\t%s\t%s", it.ID, it.Type, it.DisplayTitle())
	}
	if path, err := exec.LookPath("fzf"); err == nil {
		cmd := exec.Command(path, "--with-nth=2..", "--delimiter=\t", "--prompt", amb.Ref+"> ")
		cmd.Stdin = strings.NewReader(strings.Join(lines, "\n"))
		cmd.Stderr = e.stderr
		out, err := cmd.Output()
		if err != nil {
			return nil, errors.New("nothing selected")
		}
		id, _, _ := strings.Cut(string(bytes.TrimSpace(out)), "\t")
		for _, it := range amb.Matches {
			if it.ID == id {
				return it, nil
			}
		}
		return nil, errors.New("nothing selected")
	}
	fmt.Fprintf(e.stderr, "%q matches %d items:\n", amb.Ref, len(amb.Matches))
	for i, it := range amb.Matches {
		fmt.Fprintf(e.stderr, "%3d  %s  %-7s  %s\n", i+1, shortID(it.ID), it.Type, it.DisplayTitle())
	}
	fmt.Fprint(e.stderr, "Number (empty to cancel): ")
	line := e.readLine()
	n, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || n < 1 || n > len(amb.Matches) {
		return nil, errors.New("nothing selected")
	}
	return amb.Matches[n-1], nil
}

// confirm asks a yes/no question on the terminal.
func (e *env) confirm(question string) bool {
	fmt.Fprintf(e.stderr, "%s [y/N] ", question)
	line := e.readLine()
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	return false
}

// readLine reads one line of terminal input. All prompts share one reader so
// that buffered input is never lost between them.
func (e *env) readLine() string {
	if e.lines == nil {
		e.lines = bufio.NewReader(e.stdin)
	}
	line, _ := e.lines.ReadString('\n')
	return line
}
