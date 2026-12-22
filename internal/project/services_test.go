package project

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDetectServices(t *testing.T) {
	cases := []struct {
		name string
		env  string
		want []string
	}{
		{"fresh Laravel 11", "CACHE_STORE=database\nMAIL_MAILER=log\nMAIL_HOST=127.0.0.1\nREDIS_HOST=127.0.0.1\n", nil},
		{"redis cache and smtp catcher", "CACHE_STORE=redis\nMAIL_MAILER=smtp\nMAIL_HOST=127.0.0.1\nMAIL_PORT=2525\n", []string{Redis, Mailpit}},
		{"queue on redis, quoted", "QUEUE_CONNECTION=\"redis\"\nREDIS_HOST=localhost\n", []string{Redis}},
		{"old Laravel uses MAIL_DRIVER", "MAIL_DRIVER=smtp\nMAIL_HOST=mailhog\n", []string{Mailpit}},
		{"redis on another machine is left alone", "SESSION_DRIVER=redis\nREDIS_HOST=10.0.0.5\n", nil},
		{"real mail server is left alone", "MAIL_MAILER=smtp\nMAIL_HOST=smtp.mailgun.org\n", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(c.env), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := DetectServices(dir); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestDetectServicesReadsEnvExampleWhenThereIsNoEnv(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env.example"), []byte("CACHE_DRIVER=redis\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := DetectServices(dir); !reflect.DeepEqual(got, []string{Redis}) {
		t.Fatalf("got %v", got)
	}
}

func TestServiceEnv(t *testing.T) {
	got := ServiceEnv([]string{Redis, Mailpit}, map[string]string{"MAIL_DRIVER": "log"}, 6380, 1025)
	want := map[string]string{
		"REDIS_HOST": "127.0.0.1", "REDIS_PORT": "6380",
		"MAIL_MAILER": "smtp", "MAIL_DRIVER": "smtp", "MAIL_HOST": "127.0.0.1", "MAIL_PORT": "1025",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	if got := ServiceEnv([]string{Mailpit}, map[string]string{}, 0, 1025); got["MAIL_DRIVER"] != "" {
		t.Fatal("MAIL_DRIVER must only be set when the project already uses it")
	}
}
