package app

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hyperdesign/hyper-stack/internal/config"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func pageApp(t *testing.T) *App {
	t.Helper()
	a, err := NewAt(config.PathsFor(filepath.Join(t.TempDir(), "hs")), io.Discard, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	for _, d := range []string{a.P.Sites, a.P.Logs, a.P.WWW, a.P.Run} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return a
}

func TestLaravelLogGroupsTheStackTrace(t *testing.T) {
	got := parseLaravelLog(`#7 the end of an older error
[2026-12-15 12:25:44] local.ERROR: Column 'parent' cannot be null {"userId":1,"exception":"[object] (Error)
[stacktrace]
#0 {main}
"}
[2026-12-15T12:26:00.123456+02:00] production.INFO: Paid`)
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	if e := got[0]; e.At != "2026-12-15 12:25:44" || e.Text != "Column 'parent' cannot be null" || !e.Bad || !strings.Contains(e.More, "#0 {main}") || !strings.Contains(e.More, "userId") {
		t.Errorf("%+v", e)
	}
	if e := got[1]; e.At != "2026-12-15 12:26:00" || e.Text != "Paid" || e.Bad || e.More != "" {
		t.Errorf("%+v", e)
	}
}

func TestAccessLogOfBothServers(t *testing.T) {
	got := parseAccessLog(`127.0.0.1 - - [15/Dec/2026:10:00:00 +0000] "GET /cart?a=1 HTTP/2.0" 200 5 "-" "x"
127.0.0.1 - - [15/Dec/2026:10:00:01 +0000] "" 400 0 "-" "-"
{"level":"info","ts":1797328800.25,"request":{"method":"POST","uri":"/checkout"},"status":500}`)
	if len(got) != 2 || got[0].Text != "200  GET /cart?a=1" || got[0].Bad || got[1].Text != "500  POST /checkout" || !got[1].Bad {
		t.Fatalf("%+v", got)
	}
	if got[0].At[:10] == "" || got[0].At != got[1].At {
		t.Errorf("the same moment is written %q and %q", got[0].At, got[1].At)
	}
}

func TestServerLog(t *testing.T) {
	got := parseServerLog(`2026/12/22 18:25:19 [error] 26392#21744: *515 FastCGI sent in stderr: "PHP Deprecated:  old thing" while reading
2026/12/22 18:25:20 [error] 26392#21744: *516 FastCGI sent in stderr: "PHP Fatal error:  boom
more" while reading`)
	if len(got) != 2 || got[0].Bad || !got[1].Bad || !strings.HasPrefix(got[1].Text, `"PHP Fatal`) || !strings.Contains(got[1].More, "more") {
		t.Fatalf("%+v", got)
	}
}

func TestReadTailStartsOnALine(t *testing.T) {
	f := filepath.Join(t.TempDir(), "x.log")
	write(t, f, "first line\r\nsecond\r\nthird\r\n")
	if got, err := readTail(f, 18); err != nil || got != "second\nthird" && got != "third" {
		t.Errorf("%q %v", got, err)
	}
	if got, _ := readTail(f, 1000); got != "first line\nsecond\nthird" {
		t.Errorf("%q", got)
	}
}

func TestProjectLogsOnlyForKnownProjects(t *testing.T) {
	a := pageApp(t)
	root := filepath.Join(a.P.WWW, "shop")
	write(t, filepath.Join(root, "storage", "logs", "laravel-2026-12-01.log"), "[2026-12-01 10:00:00] local.ERROR: old\n[2026-12-01 10:00:01] local.ERROR: new\n")
	write(t, filepath.Join(a.P.Logs, "shop.test.access.log"), "")
	list, err := a.ProjectLogs(root)
	if err != nil || len(list) != 1 || list[0].ID != "app" {
		t.Fatalf("%+v %v", list, err)
	}
	lines, err := a.ProjectLog(root, "app")
	if err != nil || len(lines) != 2 || lines[0].Text != "new" {
		t.Errorf("%+v %v", lines, err)
	}
	outside := t.TempDir()
	if _, err := a.ProjectLogs(outside); err == nil {
		t.Error("the logs of any folder can be read")
	}
	for _, tool := range []string{"folder", "editor", "terminal"} {
		if err := a.OpenTool(outside, tool); err == nil {
			t.Errorf("%s opens any folder", tool)
		}
	}
	if err := a.OpenTool(root, "calc.exe"); err == nil {
		t.Error("an unknown tool was opened")
	}
}

func TestBackgroundTasks(t *testing.T) {
	a := pageApp(t)
	ctx := context.Background()
	root := filepath.Join(a.P.WWW, "shop")
	write(t, filepath.Join(root, "artisan"), "<?php")
	if err := a.saveSite(Site{Name: "shop", Domain: "shop.test", Root: root, PHP: "8.3"}); err != nil {
		t.Fatal(err)
	}
	if err := a.SetBackground(ctx, "shop", "queue", true); err == nil {
		t.Error("switched on without Laravel installed")
	}
	scheduling := filepath.Join(root, "vendor", "laravel", "framework", "src", "Illuminate", "Console", "Scheduling")
	write(t, filepath.Join(scheduling, "Event.php"), "<?php")
	if err := a.SetBackground(ctx, "shop", "queue", true); err != nil {
		t.Fatal(err)
	}
	if err := a.SetBackground(ctx, "shop", "schedule", true); err == nil {
		t.Error("the scheduler needs schedule:work")
	}
	s, _ := a.loadSite("shop")
	if w := a.workers(s); len(w) != 1 || w[0].key != "queue" {
		t.Errorf("%+v", w)
	}
	if b := a.background(s); len(b) != 2 || !b[0].On || b[0].Running || b[1].Missing == "" {
		t.Errorf("%+v", b)
	}
	// The project's own worker does the same: never two of them.
	s.Workers = []string{"php artisan queue:work"}
	if w := a.workers(s); len(w) != 1 || w[0].key != "0" {
		t.Errorf("%+v", w)
	}
	if err := a.SetBackground(ctx, "shop", "queue", false); err != nil {
		t.Fatal(err)
	}
	if s, _ := a.loadSite("shop"); len(s.Background) != 0 {
		t.Errorf("still on: %+v", s.Background)
	}
}

func TestPHPChangeKeepsTheDetectedServices(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shop")
	write(t, filepath.Join(dir, ".env"), "CACHE_STORE=redis\nREDIS_HOST=127.0.0.1\n")
	if err := writePHPVersion(dir, "8.4", "from_app"); err != nil {
		t.Fatal(err)
	}
	if m := readJSON(t, filepath.Join(dir, "hyper.json")); len(m["services"].([]any)) != 1 {
		t.Errorf("%v", m)
	}
}
