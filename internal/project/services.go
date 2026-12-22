package project

import (
	"strconv"
	"strings"

	"github.com/hyperdesign/hyper-stack/internal/envfile"
)

// Service names a project may use.
const (
	Redis   = "redis"
	Mailpit = "mailpit"
)

// localHosts are the values of REDIS_HOST / MAIL_HOST that mean "on this machine".
var localHosts = map[string]bool{"": true, "127.0.0.1": true, "localhost": true, "redis": true, "mailpit": true, "mailhog": true}

// DetectServices reads a project's .env (or .env.example) and returns the
// services it expects on this machine. A project without hyper.json gets these
// automatically:
//   - redis, when the cache, session, queue or broadcasting uses Redis on a local host;
//   - mailpit, when mail is sent over SMTP to a local host (a mail catcher).
//
// Settings that point at another machine are left alone.
func DetectServices(dir string) []string {
	env := envfile.Read(dir)
	var out []string
	if localHosts[strings.ToLower(env["REDIS_HOST"])] {
		for _, k := range []string{"CACHE_STORE", "CACHE_DRIVER", "SESSION_DRIVER", "QUEUE_CONNECTION", "QUEUE_DRIVER", "BROADCAST_CONNECTION", "BROADCAST_DRIVER"} {
			if strings.EqualFold(env[k], "redis") {
				out = append(out, Redis)
				break
			}
		}
	}
	mailer := env["MAIL_MAILER"]
	if mailer == "" {
		mailer = env["MAIL_DRIVER"] // Laravel 6 and older
	}
	if strings.EqualFold(mailer, "smtp") && localHosts[strings.ToLower(env["MAIL_HOST"])] {
		out = append(out, Mailpit)
	}
	return out
}

// ServiceEnv returns the .env values that connect a project to the services it
// uses. current is the project's .env as it is now.
func ServiceEnv(services []string, current map[string]string, redisPort, smtpPort int) map[string]string {
	v := map[string]string{}
	for _, s := range services {
		switch s {
		case Redis:
			v["REDIS_HOST"] = "127.0.0.1"
			v["REDIS_PORT"] = strconv.Itoa(redisPort)
		case Mailpit:
			v["MAIL_MAILER"] = "smtp"
			if _, old := current["MAIL_DRIVER"]; old {
				v["MAIL_DRIVER"] = "smtp"
			}
			v["MAIL_HOST"] = "127.0.0.1"
			v["MAIL_PORT"] = strconv.Itoa(smtpPort)
		}
	}
	return v
}
