// Package salut contient la logique du programme, séparée de main pour être
// testée directement.
package salut

import (
	"errors"
	"strings"
)

// Message renvoie la salutation d'une personne.
func Message(nom string) (string, error) {
	nom = strings.TrimSpace(nom)
	if nom == "" {
		return "", errors.New("nom vide")
	}
	return "Bonjour, " + nom + " !", nil
}
