package main

import (
	"bytes"
	"testing"
)

func TestRun(t *testing.T) {
	tests := []struct {
		nom    string
		args   []string
		sortie string
		erreur bool
	}{
		{"par défaut", nil, "Bonjour, monde !\n", false},
		{"avec un nom", []string{"-nom", "Ada"}, "Bonjour, Ada !\n", false},
		{"version", []string{"-version"}, "max-vag dev\n", false},
		{"nom vide", []string{"-nom", " "}, "", true},
		{"option inconnue", []string{"-inconnue"}, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.nom, func(t *testing.T) {
			var b bytes.Buffer
			err := run(tt.args, &b)
			if (err != nil) != tt.erreur {
				t.Fatalf("err = %v", err)
			}
			if !tt.erreur && b.String() != tt.sortie {
				t.Errorf("sortie %q, attendu %q", b.String(), tt.sortie)
			}
		})
	}
}
