package app

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// LogSource is one thing a project writes down.
type LogSource struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// LogLine is one event in a log.
type LogLine struct {
	At   string `json:"at,omitempty"` // 2006-01-02 15:04:05
	Text string `json:"text"`
	Bad  bool   `json:"bad,omitempty"`
	More string `json:"more,omitempty"` // the rest of it, such as a stack trace
}

const (
	maxLogBytes = 1 << 20 // read from the end of a log
	maxLogLines = 200
	maxLogMore  = 6000
)

type projectLog struct {
	LogSource
	file  string
	parse func(string) []LogLine
}

// projectLogs lists the logs a project has something in.
func (a *App) projectLogs(s Site) []projectLog {
	all := []projectLog{
		{LogSource{"app", "Laravel"}, newestLaravelLog(s.Root), parseLaravelLog},
		{LogSource{"requests", "Requests"}, filepath.Join(a.P.Logs, s.Domain+".access.log"), parseAccessLog},
		{LogSource{"server", "PHP and web server"}, filepath.Join(a.P.Logs, s.Domain+".error.log"), parseServerLog},
	}
	for _, w := range a.workers(s) {
		all = append(all, projectLog{LogSource{"worker-" + w.key, w.title}, a.workerLog(s, w), parsePlainLog})
	}
	return slices.DeleteFunc(all, func(l projectLog) bool {
		st, err := os.Stat(l.file)
		return l.file == "" || err != nil || st.Size() == 0
	})
}

// ProjectLogs lists the logs of the project in root.
func (a *App) ProjectLogs(root string) ([]LogSource, error) {
	s, ok := a.knownProject(root)
	if !ok {
		return nil, fmt.Errorf("%s is not one of the projects", root)
	}
	out := []LogSource{}
	for _, l := range a.projectLogs(s) {
		out = append(out, l.LogSource)
	}
	return out, nil
}

// ProjectLog returns the last events of one log, newest first.
func (a *App) ProjectLog(root, id string) ([]LogLine, error) {
	s, ok := a.knownProject(root)
	if !ok {
		return nil, fmt.Errorf("%s is not one of the projects", root)
	}
	for _, l := range a.projectLogs(s) {
		if l.ID != id {
			continue
		}
		text, err := readTail(l.file, maxLogBytes)
		if err != nil {
			return nil, err
		}
		lines := l.parse(text)
		if len(lines) > maxLogLines {
			lines = lines[len(lines)-maxLogLines:]
		}
		slices.Reverse(lines)
		return append([]LogLine{}, lines...), nil
	}
	return []LogLine{}, nil
}

// newestLaravelLog: Laravel writes one file, or one a day.
func newestLaravelLog(root string) string {
	files, _ := filepath.Glob(filepath.Join(globQuote(root), "storage", "logs", "laravel*.log"))
	best, when := "", time.Time{}
	for _, f := range files {
		if st, err := os.Stat(f); err == nil && st.ModTime().After(when) {
			best, when = f, st.ModTime()
		}
	}
	return best
}

// globQuote makes a folder name such as "shop [old]" match only itself.
func globQuote(s string) string { return strings.ReplaceAll(s, "[", "[[]") }

// readTail returns the end of a file, from the start of a line. Logs can be huge.
func readTail(path string, limit int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	cut := st.Size() > limit
	if cut {
		if _, err := f.Seek(-limit, io.SeekEnd); err != nil {
			return "", err
		}
	}
	b, err := io.ReadAll(io.LimitReader(f, limit))
	if err != nil {
		return "", err
	}
	text := strings.ToValidUTF8(strings.ReplaceAll(string(b), "\r\n", "\n"), "")
	if cut {
		_, text, _ = strings.Cut(text, "\n")
	}
	return strings.TrimRight(text, "\n"), nil
}

var (
	laravelHead = regexp.MustCompile(`^\[(\d{4}-\d\d-\d\d)[T ](\d\d:\d\d:\d\d)[^\]]*\] [^\s.]+\.([A-Z]+): (.*)`)
	laravelData = regexp.MustCompile(` \{"(userId|exception)":`)
	accessHead  = regexp.MustCompile(`^\S+ \S+ \S+ \[([^\]]+)\] "(\S+) (.*?)(?: HTTP/[\d.]+)?" (\d{3}) `)
	serverHead  = regexp.MustCompile(`^(\d{4})/(\d\d)/(\d\d) (\d\d:\d\d:\d\d) \[(\w+)\] \S+ (?:\*\d+ )?(.*)`)
)

const logTime = "2006-01-02 15:04:05"

// grouped parses a log whose events can span lines: head starts a new one.
func grouped(text string, head func(line string) (LogLine, bool)) []LogLine {
	var out []LogLine
	for _, line := range strings.Split(text, "\n") {
		if l, ok := head(line); ok {
			out = append(out, l)
			continue
		}
		if len(out) == 0 || strings.TrimSpace(line) == "" {
			continue // the end of an event that starts before what was read
		}
		if last := &out[len(out)-1]; len(last.More) < maxLogMore {
			last.More += line + "\n"
		}
	}
	return out
}

func parseLaravelLog(text string) []LogLine {
	return grouped(text, func(line string) (LogLine, bool) {
		m := laravelHead.FindStringSubmatch(line)
		if m == nil {
			return LogLine{}, false
		}
		l := LogLine{At: m[1] + " " + m[2], Text: m[4], Bad: slices.Contains([]string{"ERROR", "CRITICAL", "ALERT", "EMERGENCY"}, m[3])}
		if i := laravelData.FindStringIndex(l.Text); i != nil {
			l.Text, l.More = l.Text[:i[0]], l.Text[i[0]+1:]+"\n"
		}
		return l, true
	})
}

func parseServerLog(text string) []LogLine {
	return grouped(text, func(line string) (LogLine, bool) {
		m := serverHead.FindStringSubmatch(line)
		if m == nil {
			return LogLine{}, false
		}
		quiet := strings.Contains(m[6], "PHP Deprecated:") || strings.Contains(m[6], "PHP Notice:")
		return LogLine{At: m[1] + "-" + m[2] + "-" + m[3] + " " + m[4], Text: strings.TrimPrefix(m[6], "FastCGI sent in stderr: "),
			Bad: !quiet && slices.Contains([]string{"error", "crit", "alert", "emerg"}, m[5])}, true
	})
}

// parseAccessLog reads nginx lines (Windows) and Caddy's JSON (Mac).
func parseAccessLog(text string) []LogLine {
	var out []LogLine
	add := func(at time.Time, method, uri string, status int) {
		out = append(out, LogLine{At: at.Local().Format(logTime), Text: fmt.Sprintf("%d  %s %s", status, method, uri), Bad: status >= 500})
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "{") {
			var j struct {
				TS      float64 `json:"ts"`
				Status  int     `json:"status"`
				Request struct{ Method, URI string }
			}
			if json.Unmarshal([]byte(line), &j) == nil && j.Status > 0 {
				add(time.UnixMilli(int64(j.TS*1000)), j.Request.Method, j.Request.URI, j.Status)
			}
			continue
		}
		if m := accessHead.FindStringSubmatch(line); m != nil {
			at, err := time.Parse("02/Jan/2006:15:04:05 -0700", m[1])
			if status, serr := strconv.Atoi(m[4]); err == nil && serr == nil {
				add(at, m[2], m[3], status)
			}
		}
	}
	return out
}

func parsePlainLog(text string) []LogLine {
	var out []LogLine
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, LogLine{Text: line, Bad: strings.Contains(line, "FAIL") || strings.Contains(line, "Exception")})
		}
	}
	return out
}
