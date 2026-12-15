package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"go.yaml.in/yaml/v3"
)

var platformRoutes = []string{"6.6.6.6/32", "2000::6666/128", "172.18.0.1/32"}

func TestProtectConfigPreservesProfileExclusions(t *testing.T) {
	input := []byte(`shared: &base
  enable: true
  auto-route: true
  auto-redirect: true
  route-exclude-address: [192.0.2.0/24, 6.6.6.6/32]
  inet4-route-exclude-address: [198.51.100.0/24]
tun:
  <<: *base
listeners:
  - name: extra-tun
    type: tun
    route-exclude-address: [2001:db8::/32]
  - name: socks
    type: socks
rules: ["MATCH,DIRECT"]
`)
	output, err := protectConfig(input)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		TUN struct {
			Enable        bool `yaml:"enable"`
			AutoRedirect  bool `yaml:"auto-redirect"`
			tunExclusions `yaml:",inline"`
		}
		Shared    tunExclusions
		Listeners []tunExclusions
		Rules     []string
	}
	if err := yaml.Unmarshal(output, &got); err != nil {
		t.Fatal(err)
	}
	expected := []string{"192.0.2.0/24", "6.6.6.6/32", "198.51.100.0/24", "2000::6666/128", "172.18.0.1/32"}
	if !got.TUN.Enable || !got.TUN.AutoRedirect || !reflect.DeepEqual(got.TUN.Routes, expected) {
		t.Fatalf("TUN settings were changed incorrectly: %#v", got.TUN)
	}
	if !reflect.DeepEqual(got.Shared.Routes, []string{"192.0.2.0/24", "6.6.6.6/32"}) {
		t.Fatalf("shared anchor changed: %v", got.Shared.Routes)
	}
	if !reflect.DeepEqual(got.Listeners[0].Routes, append([]string{"2001:db8::/32"}, platformRoutes...)) || got.Listeners[1].Routes != nil {
		t.Fatalf("listener exclusions incorrect: %+v", got.Listeners)
	}
	if !reflect.DeepEqual(got.Rules, []string{"MATCH,DIRECT"}) {
		t.Fatalf("routing rules changed: %v", got.Rules)
	}
	again, err := protectConfig(output)
	if err != nil || !bytes.Equal(again, output) {
		t.Fatalf("protection was not idempotent: %v", err)
	}
}

func TestProtectStarterAndImplicitTUN(t *testing.T) {
	output, err := protectConfig(starterProfile)
	if err != nil || !bytes.Equal(output, starterProfile) {
		t.Fatalf("the starter must already include the platform exclusions: %v", err)
	}
	for _, input := range [][]byte{nil, []byte("mode: rule\n"), []byte("tun: null\n")} {
		output, err := protectConfig(input)
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			TUN struct {
				Enable        *bool
				tunExclusions `yaml:",inline"`
			}
		}
		if err := yaml.Unmarshal(output, &got); err != nil {
			t.Fatal(err)
		}
		if got.TUN.Enable != nil || !reflect.DeepEqual(got.TUN.Routes, platformRoutes) {
			t.Fatalf("implicit TUN settings changed: %#v", got.TUN)
		}
	}
}

func TestProtectConfigRejectsInvalidRoutes(t *testing.T) {
	for _, input := range []string{"tun: [", "tun: false", "tun: {route-exclude-address: unexpected}"} {
		if _, err := protectConfig([]byte(input)); err == nil {
			t.Fatalf("accepted invalid input %q", input)
		}
	}
}

func TestWriteProtectedConfigLeavesSourceUnchanged(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "active.yaml")
	destination := filepath.Join(dir, ".lazycat-mihomo.yaml")
	input := []byte("tun:\n  enable: true\n")
	if err := os.WriteFile(source, input, 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeProtectedConfig(source, destination); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(source)
	if err != nil || !bytes.Equal(got, input) {
		t.Fatalf("source configuration changed: %v", err)
	}
	info, err := os.Stat(destination)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("effective configuration permissions: %v", info.Mode().Perm())
	}
}
