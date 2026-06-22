package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

type memoryLogger struct {
	lines []string
}

func (l *memoryLogger) Printf(format string, v ...any) {
	l.lines = append(l.lines, strings.TrimSuffix(fmt.Sprintf(format, v...), "\n"))
}

func (l *memoryLogger) Close() error {
	return nil
}

func TestParseArgsRequiresExactlyOneAction(t *testing.T) {
	_, err := parseArgs([]string{"--dark", "--light"})
	if err == nil {
		t.Fatal("expected conflicting action error")
	}

	cmd, err := parseArgs([]string{"--toggle", "--debug"})
	if err != nil {
		t.Fatalf("parse toggle: %v", err)
	}
	if cmd.mode != modeToggle || !cmd.debug {
		t.Fatalf("unexpected command: %#v", cmd)
	}
}

func TestParseArgsRestrictsPrioToActivate(t *testing.T) {
	_, err := parseArgs([]string{"--dark", "--prio", "10"})
	if err == nil {
		t.Fatal("expected --prio validation error")
	}
}

func TestResolveModePersistsState(t *testing.T) {
	a := testApp(t)

	mode, err := a.resolveMode(modeToggle)
	if err != nil {
		t.Fatalf("toggle from default: %v", err)
	}
	if mode != modeDark {
		t.Fatalf("toggle from default = %s, want dark", mode)
	}

	mode, err = a.resolveMode(modeToggle)
	if err != nil {
		t.Fatalf("toggle from dark: %v", err)
	}
	if mode != modeLight {
		t.Fatalf("toggle from dark = %s, want light", mode)
	}

	state := readFile(t, a.statePath())
	if state != "light\n" {
		t.Fatalf("state = %q, want light", state)
	}
}

func TestActivateDeactivateAndRenumber(t *testing.T) {
	a := testApp(t)
	var stdout bytes.Buffer
	a.stdout = &stdout
	writeExecutable(t, filepath.Join(a.scriptsDir(), "terminal"), "echo terminal\n")
	writeExecutable(t, filepath.Join(a.scriptsDir(), "editor"), "echo editor\n")

	if err := a.activate("terminal", nil); err != nil {
		t.Fatalf("activate terminal: %v", err)
	}
	if err := a.activate("editor", ptr(10)); err != nil {
		t.Fatalf("activate editor: %v", err)
	}
	if err := a.activate("terminal", nil); err != nil {
		t.Fatalf("activate existing terminal: %v", err)
	}

	names := activeNames(t, a.activeDir())
	want := []string{"10-editor", "20-terminal"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("active names = %v, want %v", names, want)
	}

	if err := a.activate("terminal", ptr(30)); err != nil {
		t.Fatalf("reprioritize terminal: %v", err)
	}
	names = activeNames(t, a.activeDir())
	want = []string{"10-editor", "30-terminal"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("active names after reprioritize = %v, want %v", names, want)
	}

	if err := a.renumber(); err != nil {
		t.Fatalf("renumber: %v", err)
	}
	names = activeNames(t, a.activeDir())
	want = []string{"20-editor", "25-terminal"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("active names after renumber = %v, want %v", names, want)
	}

	if err := a.deactivate("editor"); err != nil {
		t.Fatalf("deactivate editor: %v", err)
	}
	names = activeNames(t, a.activeDir())
	want = []string{"25-terminal"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("active names after deactivate = %v, want %v", names, want)
	}

	gotOutput := stdout.String()
	for _, wantLine := range []string{
		"activated terminal as 20-terminal\n",
		"activated editor as 10-editor\n",
		"terminal is already active\n",
		"activated terminal as 30-terminal\n",
		"renumbered active scripts\n",
		"deactivated editor\n",
	} {
		if !strings.Contains(gotOutput, wantLine) {
			t.Fatalf("stdout missing %q in:\n%s", wantLine, gotOutput)
		}
	}
}

func TestActivateRejectsNonExecutableScript(t *testing.T) {
	a := testApp(t)
	scriptPath := filepath.Join(a.scriptsDir(), "terminal")
	if err := os.WriteFile(scriptPath, []byte("#!/bin/sh\necho terminal\n"), 0o644); err != nil {
		t.Fatalf("write script: %v", err)
	}

	err := a.activate("terminal", nil)
	if err == nil {
		t.Fatal("expected non-executable script error")
	}
	if !strings.Contains(err.Error(), "not executable") {
		t.Fatalf("error = %q, want not executable", err)
	}

	names := activeNames(t, a.activeDir())
	if len(names) != 0 {
		t.Fatalf("active names = %v, want none", names)
	}
}

func TestExecuteScriptsInPriorityOrder(t *testing.T) {
	a := testApp(t)
	outPath := filepath.Join(a.configDir, "out")
	writeExecutable(t, filepath.Join(a.activeDir(), "30-last"), "echo last >> "+outPath+"\n")
	writeExecutable(t, filepath.Join(a.activeDir(), "10-first"), "echo first >> "+outPath+"\n")
	writeExecutable(t, filepath.Join(a.activeDir(), "same-b"), "echo same-b >> "+outPath+"\n")
	writeExecutable(t, filepath.Join(a.activeDir(), "same-a"), "echo same-a >> "+outPath+"\n")

	if err := a.executeScripts(modeDark); err != nil {
		t.Fatalf("execute scripts: %v", err)
	}

	got := readFile(t, outPath)
	want := "first\nlast\nsame-a\nsame-b\n"
	if got != want {
		t.Fatalf("script output order = %q, want %q", got, want)
	}
}

func TestRunUsesXDGConfigHome(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)

	var stderr bytes.Buffer
	if err := run([]string{"--dark", "--debug"}, io.Discard, &stderr); err != nil {
		t.Fatalf("run dark: %v", err)
	}

	state := readFile(t, filepath.Join(configHome, appName, "state"))
	if state != "dark\n" {
		t.Fatalf("state = %q, want dark", state)
	}
}

func testApp(t *testing.T) *app {
	t.Helper()
	a := &app{
		configDir: t.TempDir(),
		logger:    &memoryLogger{},
		stdout:    io.Discard,
		stderr:    io.Discard,
	}
	if err := a.ensureDirs(); err != nil {
		t.Fatalf("ensure dirs: %v", err)
	}
	return a
}

func writeExecutable(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	content := "#!/bin/sh\n" + body
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatalf("write executable: %v", err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func activeNames(t *testing.T, dir string) []string {
	t.Helper()
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read active dir: %v", err)
	}
	names := make([]string, 0, len(files))
	for _, file := range files {
		names = append(names, file.Name())
	}
	sort.Strings(names)
	return names
}

func ptr[T any](v T) *T {
	return &v
}
