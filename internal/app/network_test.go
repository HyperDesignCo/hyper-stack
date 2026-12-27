package app

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func TestNetworkEnv(t *testing.T) {
	got := networkEnv(map[string]string{
		"APP_URL": "http://shop.test", "ASSET_URL": "https://shop.test:8443/x", "SESSION_DOMAIN": ".shop.test",
		"SANCTUM_STATEFUL_DOMAINS": "shop.test,localhost,shop.test:8443", "OTHER": "https://myshop.test and my-shop.test",
		"APP_NAME": "Shop", "NESTED": "${APP_URL}/shop.test", "QUOTE": `a"shop.test`, "BAD KEY": "shop.test",
	}, "shop.test", "shop.local")
	want := [][2]string{
		{"APP_URL", "https://shop.local"}, {"ASSET_URL", "https://shop.local:8443/x"},
		{"SANCTUM_STATEFUL_DOMAINS", "shop.local,localhost,shop.local:8443"}, {"SESSION_DOMAIN", ".shop.local"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestNetworkPageEscapesTheName(t *testing.T) {
	var b bytes.Buffer
	if err := networkPage.Execute(&b, map[string]string{"Name": "<b>shop", "URL": "https://shop.local", "Certificate": "Hyper Stack on PC"}); err != nil {
		t.Fatal(err)
	}
	if s := b.String(); strings.Contains(s, "<b>shop") || !strings.Contains(s, `href="https://shop.local/"`) {
		t.Error(s)
	}
}
