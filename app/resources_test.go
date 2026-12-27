package main

import (
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo"
)

func TestAdaptiveForeground(t *testing.T) {
	f, err := os.Open("resources/icon-foreground.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil || img.Bounds() != image.Rect(0, 0, 432, 432) {
		t.Fatal("foreground size", err)
	}
	for _, x := range []int{0, 431} {
		for _, y := range []int{0, 431} {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
				t.Fatalf("opaque corner %d %d", x, y)
			}
		}
	}
	for y := range 432 {
		for x := range 432 {
			r, g, b, a := img.At(x, y).RGBA()
			dx, dy := float64(x)-215.5, float64(y)-215.5
			if a != 0 && dx*dx+dy*dy > 132*132 {
				t.Fatalf("outside safe circle %d %d", x, y)
			}
			if dx*dx+dy*dy <= 16 && min(r, g, b, a) != 65535 {
				t.Fatalf("missing center dot %d %d", x, y)
			}
		}
	}
}

type failingSecrets struct{}

func (failingSecrets) Set(string, []byte, ...mygo.SecretOptions) error {
	return errors.New("set failed")
}
func (failingSecrets) Delete(string) error { return errors.New("delete failed") }

func TestMobilePreferences(t *testing.T) {
	cfg := config{Token: "private-token", Secure: true}
	for _, token := range []string{"private-token", ""} {
		cfg.Token = token
		saved := mobilePreferences(cfg, failingSecrets{})
		raw, err := json.Marshal(saved)
		if err != nil || strings.Contains(string(raw), "token") || saved.Secure || cfg.Token != token {
			t.Fatal("unsafe mobile preferences")
		}
	}
}
