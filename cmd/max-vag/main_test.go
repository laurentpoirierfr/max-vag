package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	tests := []struct {
		nom      string
		args     []string
		contient []string
		erreur   bool
	}{
		{"version", []string{"-version"}, []string{"max-vag dev"}, false},
		{"mesures", []string{"-mesures", "-latence", "0", "-liquide", "85"},
			[]string{"ELM327 v1.5", "Liquide : 85 °C", "Tension : 13.9 V", "tr/min"}, false},
		{"code hors bornes", []string{"-code", "70000"}, nil, true},
		{"option inconnue", []string{"-inconnue"}, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.nom, func(t *testing.T) {
			var b bytes.Buffer
			err := run(tt.args, strings.NewReader(""), &b)
			if (err != nil) != tt.erreur {
				t.Fatalf("err = %v", err)
			}
			for _, c := range tt.contient {
				if !strings.Contains(b.String(), c) {
					t.Errorf("sortie %q sans %q", b.String(), c)
				}
			}
		})
	}
}
