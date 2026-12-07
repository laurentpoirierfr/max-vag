// Package garde regroupe les conditions à réunir avant toute écriture dans un
// calculateur. Aucune écriture ne part si une seule manque.
package garde

import "fmt"

// Seuils.
const (
	TensionMin        = 12.2 // V, en dessous l'écriture peut être interrompue
	LiquideMinRalenti = 80   // °C, le ralenti se règle moteur chaud
)

// Etat est l'état du véhicule relu juste avant l'écriture.
type Etat struct {
	VitesseKmh int
	TensionV   float64
	LiquideC   int
}

// Verifie renvoie les raisons de refuser l'écriture ; aucune si elle est permise.
func Verifie(e Etat, sauvegardeFaite, moteurChaudRequis bool) []string {
	var raisons []string
	if e.VitesseKmh != 0 {
		raisons = append(raisons, fmt.Sprintf("véhicule en mouvement (%d km/h)", e.VitesseKmh))
	}
	if e.TensionV < TensionMin {
		raisons = append(raisons, fmt.Sprintf("tension trop basse (%.1f V < %.1f V)", e.TensionV, TensionMin))
	}
	if !sauvegardeFaite {
		raisons = append(raisons, "valeur d'origine non sauvegardée")
	}
	if moteurChaudRequis && e.LiquideC < LiquideMinRalenti {
		raisons = append(raisons, fmt.Sprintf("moteur pas assez chaud (%d °C < %d °C)", e.LiquideC, LiquideMinRalenti))
	}
	return raisons
}
