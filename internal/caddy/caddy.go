// Package caddy renders the web server configuration used on macOS.
package caddy

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"text/template"
)

// Site is one project served by Caddy.
type Site struct {
	Domain    string
	Aliases   []string // more names for the same site (the public address while it is shared)
	Root      string   // project root, used when WebRoot is empty
	WebRoot   string   // the folder to serve (public/, or the project folder)
	FPMAddr   string   // host:port of the PHP-FPM pool
	CertFile  string
	KeyFile   string
	LogDir    string
	HTTPPort  int // zero means 80
	HTTPSPort int // zero means 443
	MaxBodyMB int // largest request; zero means 72
}

// The hidden-file rule uses two matchers because Go's regular expressions have
// no look-ahead (which is what "dotfiles except .well-known" would need).
const siteTmpl = `# Managed by Hyper Stack. Do not edit.
https://{{.Domain}}:{{.HTTPSPort}}{{range .Aliases}}, https://{{.}}:{{$.HTTPSPort}}{{end}} {
    tls "{{.CertFile}}" "{{.KeyFile}}"
    root * "{{.WebRoot}}"
    encode gzip
    request_body {
        max_size {{.MaxBodyMB}}MiB
    }
    @hidden {
        path_regexp ^/\.
        not path /.well-known/*
    }
    respond @hidden 403
    php_fastcgi {{.FPMAddr}}
    file_server
    log {
        output file "{{.LogDir}}/{{.Domain}}.access.log"
    }
}

http://{{.Domain}}:{{.HTTPPort}} {
    redir https://{{.Domain}}{{if ne .HTTPSPort 443}}:{{.HTTPSPort}}{{end}}{uri} permanent
}
`

// Network is a project as other devices on the local network see it: a small
// page over HTTP (with the certificate to install), and the site over HTTPS.
type Network struct {
	Site                // Domain is the .local name
	PageDir string      // the page and the certificate
	Env     [][2]string // variables PHP gets instead of the ones in .env
}

const networkTmpl = `
http://{{.Domain}}:{{.HTTPPort}} {
    root * "{{.PageDir}}"
    @page path / /hyper-stack.crt
    handle @page {
        header / Cache-Control no-store
        header /hyper-stack.crt Content-Type application/x-x509-ca-cert
        file_server
    }
    handle {
        redir https://{{.Domain}}{{if ne .HTTPSPort 443}}:{{.HTTPSPort}}{{end}}{uri} 302
    }
}
`

var networkPage = template.Must(template.New("network").Parse(networkTmpl))

// RenderNetwork returns the configuration of a project shared on the network.
func RenderNetwork(n Network) (string, error) {
	if n.PageDir == "" {
		return "", fmt.Errorf("caddy site: PageDir is empty")
	}
	if n.HTTPPort == 0 {
		n.HTTPPort = 80
	}
	if n.HTTPSPort == 0 {
		n.HTTPSPort = 443
	}
	site, err := Render(n.Site)
	if err != nil {
		return "", err
	}
	site, _, _ = strings.Cut(site, "\nhttp://") // without the redirect to HTTPS
	if len(n.Env) > 0 {
		var env strings.Builder
		for _, v := range n.Env {
			fmt.Fprintf(&env, "        env %s \"%s\"\n", v[0], v[1])
		}
		line := "    php_fastcgi " + n.FPMAddr
		site = strings.Replace(site, line, line+" {\n"+env.String()+"    }", 1)
	}
	var b bytes.Buffer
	if err := networkPage.Execute(&b, n); err != nil {
		return "", err
	}
	return site + b.String(), nil
}

var bodyLimit = regexp.MustCompile(`(?m)^(\s*max_size )\S+$`)

// SetMaxBody changes the largest request in an already rendered site file.
func SetMaxBody(conf string, mb int) string {
	return bodyLimit.ReplaceAllString(conf, fmt.Sprintf("${1}%dMiB", mb))
}

var tmpl = template.Must(template.New("site").Parse(siteTmpl))

// Render returns the Caddyfile block for s.
func Render(s Site) (string, error) {
	if s.WebRoot == "" && s.Root != "" {
		s.WebRoot = s.Root + "/public"
	}
	if s.HTTPPort == 0 {
		s.HTTPPort = 80
	}
	if s.HTTPSPort == 0 {
		s.HTTPSPort = 443
	}
	if s.MaxBodyMB == 0 {
		s.MaxBodyMB = 72
	}
	for name, v := range map[string]string{"Domain": s.Domain, "WebRoot": s.WebRoot, "FPMAddr": s.FPMAddr, "CertFile": s.CertFile, "KeyFile": s.KeyFile, "LogDir": s.LogDir} {
		if v == "" {
			return "", fmt.Errorf("caddy site: %s is empty", name)
		}
	}
	var b bytes.Buffer
	if err := tmpl.Execute(&b, s); err != nil {
		return "", err
	}
	return b.String(), nil
}

// Main returns the top-level Caddyfile that imports every site file in sitesDir.
// Certificates are supplied per site, so automatic HTTPS is off. admin is the
// address of the admin endpoint used to reload the configuration.
func Main(sitesDir string, httpPort, httpsPort int, admin string) string {
	return fmt.Sprintf("{\n    admin %s\n    auto_https off\n    http_port %d\n    https_port %d\n}\n\nimport \"%s/*.caddy\"\n",
		admin, httpPort, httpsPort, sitesDir)
}

var tlsLine = regexp.MustCompile(`(?m)^[ \t]*tls .*\n`)

const localGuard = "    @network not remote_ip 127.0.0.0/8 ::1\n    abort @network\n"

// SetAccess decides who gets an answer from an already rendered site: only this
// computer, or with open every device on the network. Binding to 127.0.0.1 instead is not
// possible: macOS lets an ordinary user have ports 80 and 443 only on all
// addresses.
func SetAccess(conf string, open bool) string {
	conf = strings.ReplaceAll(conf, localGuard, "")
	if at := tlsLine.FindStringIndex(conf); !open && at != nil {
		conf = conf[:at[1]] + localGuard + conf[at[1]:]
	}
	return conf
}
