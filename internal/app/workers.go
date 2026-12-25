package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/hyperdesign/hyper-stack/internal/process"
	rt "github.com/hyperdesign/hyper-stack/internal/runtime"
)

// worker is a program that runs next to a project while it is started.
type worker struct {
	key     string // "0", "1"... for those in hyper.json, or the key of a background task
	title   string
	command string
}

// backgroundTask is a Laravel program that can be switched on per project,
// without a hyper.json. The choice stays on this computer.
type backgroundTask struct {
	key, title, command string
	covers              []string // words in a hyper.json worker that already does this
}

var backgroundTasks = []backgroundTask{
	// listen, not work: it picks up changed code without a restart.
	{"queue", "Queue worker", "php artisan queue:listen --tries=1", []string{"queue:", "horizon"}},
	{"schedule", "Scheduler", "php artisan schedule:work", []string{"schedule:"}},
}

// covered reports whether one of the project's own workers does the task.
func (t backgroundTask) covered(s Site) bool {
	return slices.ContainsFunc(s.Workers, func(command string) bool {
		return slices.ContainsFunc(t.covers, func(word string) bool { return strings.Contains(command, word) })
	})
}

// missing says why a project cannot run the task, or "".
func (t backgroundTask) missing(s Site) string {
	laravel := filepath.Join(s.Root, "vendor", "laravel", "framework", "src", "Illuminate", "Console", "Scheduling")
	switch {
	case !dirExists(laravel):
		return "Run composer install first"
	case t.key == "schedule" && !fileExists(filepath.Join(laravel, "ScheduleWorkCommand.php")):
		return "Needs Laravel 8 or newer"
	}
	return ""
}

// workers lists everything that runs next to a project.
func (a *App) workers(s Site) []worker {
	var out []worker
	for i, command := range s.Workers {
		out = append(out, worker{fmt.Sprint(i), command, command})
	}
	for _, t := range backgroundTasks {
		if slices.Contains(s.Background, t.key) && !t.covered(s) {
			out = append(out, worker{t.key, t.title, t.command})
		}
	}
	return out
}

func (a *App) workerLog(s Site, w worker) string {
	return filepath.Join(a.P.Logs, fmt.Sprintf("%s-worker-%s.log", s.Name, w.key))
}

func (a *App) workerSpec(s Site, w worker) process.Spec {
	name, args := shellCommand(w.command)
	return process.Spec{
		Name: workerName(s.Name, w), Bin: name, Args: args, Dir: s.Root,
		Env: envDelta(a.shellEnv(s)), RunDir: a.P.Run, LogFile: a.workerLog(s, w),
	}
}

func workerName(site string, w worker) string { return "worker-" + site + "-" + w.key }

func (a *App) workerRunning(s Site, w worker) bool {
	return process.Running(process.Spec{Name: workerName(s.Name, w), RunDir: a.P.Run})
}

// stopWorkers stops everything that runs next to a project.
func (a *App) stopWorkers(s Site) error {
	for _, w := range a.workers(s) {
		if err := process.Stop(a.workerSpec(s, w)); err != nil {
			return err
		}
	}
	return nil
}

// BackgroundInfo is the state of a task a Laravel project can run in the background.
type BackgroundInfo struct {
	Key     string `json:"key"`
	Title   string `json:"title"`
	On      bool   `json:"on"`
	Running bool   `json:"running"`
	Missing string `json:"missing,omitempty"` // why it cannot be switched on
}

func (a *App) background(s Site) []BackgroundInfo {
	out := []BackgroundInfo{}
	if !fileExists(filepath.Join(s.Root, "artisan")) {
		return out
	}
	for _, t := range backgroundTasks {
		if t.covered(s) {
			continue // it is in the list of the project's own workers
		}
		on := slices.Contains(s.Background, t.key)
		out = append(out, BackgroundInfo{Key: t.key, Title: t.title, On: on, Missing: t.missing(s),
			Running: on && a.workerRunning(s, worker{key: t.key})})
	}
	return out
}

// SetBackground switches a background task of a started-before project on or
// off. It runs whenever the project does.
func (a *App) SetBackground(ctx context.Context, name, key string, on bool) error {
	s, ok := a.loadSite(name)
	if !ok {
		return fmt.Errorf("start %s once first", name)
	}
	i := slices.IndexFunc(backgroundTasks, func(t backgroundTask) bool { return t.key == key })
	if i < 0 {
		return fmt.Errorf("unknown background task %q", key)
	}
	t := backgroundTasks[i]
	w := worker{t.key, t.title, t.command}
	if on {
		if why := t.missing(s); why != "" {
			return fmt.Errorf("%s: %s", t.title, why)
		}
	}
	s.Background = slices.DeleteFunc(s.Background, func(k string) bool { return k == key })
	if on {
		s.Background = append(s.Background, key)
	}
	if err := a.saveSite(s); err != nil {
		return err
	}
	if !on {
		a.say("%s is off for %s", t.title, name)
		return process.Stop(a.workerSpec(s, w))
	}
	web, _ := a.RT.ServiceStatus(ctx, rt.Nginx)
	if t.covered(s) || !web.Running || !a.RT.SiteRegistered(name) {
		a.say("%s will run when %s starts", t.title, name)
		return nil
	}
	spec := a.workerSpec(s, w)
	if err := process.Start(spec); err != nil {
		return err
	}
	// A project that cannot run it (a broken .env, a missing table) ends at once.
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(2 * time.Second):
	}
	if !process.Running(spec) {
		b, _ := os.ReadFile(spec.LogFile)
		return fmt.Errorf("the %s of %s stopped right away:\n%s", strings.ToLower(t.title), name, tail(string(b), 8))
	}
	a.say("%s is on for %s", t.title, name)
	return nil
}
