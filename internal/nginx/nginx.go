// Package nginx renders per-site vhost files from a template.
package nginx

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"text/template"
)

// Site holds everything a vhost needs. Paths must already use forward slashes
// (nginx accepts them on Windows too).
type Site struct {
	Domain   string
	Aliases  []string // more names for the same site (the public address while it is shared)
	Root     string   // project root; the web root is Root/public unless WebRoot is set
	WebRoot  string   // optional override (e.g. phpMyAdmin has no public/ folder)
	FPMAddr  string   // upstream name or host:port
	CertFile string
	KeyFile  string
	LogDir   string
	// Ports; zero means 80 / 443.
	HTTPPort  int
	HTTPSPort int
}

const vhostTmpl = `# Managed by Hyper Stack. Do not edit.
server {
    listen {{.HTTPPort}};
    server_name {{.Domain}};
    return 301 https://$host:{{.HTTPSPort}}$request_uri;
}

server {
    listen {{.HTTPSPort}} ssl;
    http2 on;
    server_name {{.Domain}}{{range .Aliases}} {{.}}{{end}};
    root "{{.WebRoot}}";
    index index.php index.html;

    ssl_certificate "{{.CertFile}}";
    ssl_certificate_key "{{.KeyFile}}";

    access_log "{{.LogDir}}/{{.Domain}}.access.log";
    error_log "{{.LogDir}}/{{.Domain}}.error.log";

    location / {
        try_files $uri $uri/ /index.php?$query_string;
    }

    location ~ \.php$ {
        fastcgi_pass {{.FPMAddr}};
        fastcgi_param SCRIPT_FILENAME $realpath_root$fastcgi_script_name;
        include fastcgi_params;
    }

    location ~ /\.(?!well-known).* {
        deny all;
    }
}
`

var tmpl = template.Must(template.New("vhost").Parse(vhostTmpl))

// Render returns the vhost configuration for s.
func Render(s Site) (string, error) {
	for name, v := range map[string]string{"Domain": s.Domain, "Root": s.Root, "FPMAddr": s.FPMAddr, "CertFile": s.CertFile, "KeyFile": s.KeyFile, "LogDir": s.LogDir} {
		if v == "" {
			return "", fmt.Errorf("nginx vhost: %s is empty", name)
		}
	}
	if s.WebRoot == "" {
		s.WebRoot = s.Root + "/public"
	}
	if s.HTTPPort == 0 {
		s.HTTPPort = 80
	}
	if s.HTTPSPort == 0 {
		s.HTTPSPort = 443
	}
	var b bytes.Buffer
	if err := tmpl.Execute(&b, s); err != nil {
		return "", err
	}
	return b.String(), nil
}

var (
	listenLine = regexp.MustCompile(`(?m)^([ \t]*listen )(?:127\.0\.0\.1:)?(\d+)`)
	rootLine   = regexp.MustCompile(`(?m)^[ \t]*root "`)
)

const localGuard = "    allow 127.0.0.1;\n    deny all; # this computer only\n"

// SetAccess decides who can connect to an already rendered site: only this
// computer, or with lan every network. private keeps other devices out even
// then. (All sites must listen on the same kind of address: nginx sends a
// request to the most specific one, whatever name was asked for.)
func SetAccess(conf string, lan, private bool) string {
	addr := "127.0.0.1:"
	if lan {
		addr = ""
	}
	conf = listenLine.ReplaceAllString(conf, "${1}"+addr+"${2}")
	conf = strings.ReplaceAll(conf, localGuard, "")
	if at := rootLine.FindStringIndex(conf); private && at != nil {
		conf = conf[:at[0]] + localGuard + conf[at[0]:]
	}
	return conf
}
