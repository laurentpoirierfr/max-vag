package salut

import "testing"

func TestMessage(t *testing.T) {
	if m, err := Message("  Ada "); err != nil || m != "Bonjour, Ada !" {
		t.Errorf("%q, %v", m, err)
	}
	if _, err := Message(""); err == nil {
		t.Error("un nom vide doit être refusé")
	}
}
