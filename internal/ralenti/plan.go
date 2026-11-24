// Package ralenti prépare et applique la montée du ralenti par paliers, à partir
// de la valeur d'origine lue dans le calculateur. Contexte : volant monomasse
// monté à la place du bi-masse ; relever le ralenti réduit les vibrations.
package ralenti

import "fmt"

// Bornes du plan.
const (
	HausseMaxDefaut = 150 // tr/min au-dessus de l'origine
	PalierDefaut    = 50  // tr/min
	HausseMaxLimite = 200
	PalierLimite    = 50
)

// Plan borne la consigne entre l'origine et l'origine + HausseMax.
type Plan struct {
	Origine   int
	HausseMax int
	Palier    int
}

// NouveauPlan renvoie le plan par défaut pour une origine donnée.
func NouveauPlan(origine int) (Plan, error) {
	p := Plan{Origine: origine, HausseMax: HausseMaxDefaut, Palier: PalierDefaut}
	return p, p.valide()
}

func (p Plan) valide() error {
	switch {
	case p.Origine < 600 || p.Origine > 1100:
		return fmt.Errorf("ralenti d'origine improbable : %d tr/min", p.Origine)
	case p.HausseMax < 0 || p.HausseMax > HausseMaxLimite:
		return fmt.Errorf("hausse maximale hors bornes : %d tr/min", p.HausseMax)
	case p.Palier < 1 || p.Palier > PalierLimite:
		return fmt.Errorf("palier hors bornes : %d tr/min", p.Palier)
	}
	return nil
}

// Max renvoie la consigne la plus haute permise.
func (p Plan) Max() int { return p.Origine + p.HausseMax }

// Autorise indique si la consigne est dans le plan.
func (p Plan) Autorise(consigne int) bool { return consigne >= p.Origine && consigne <= p.Max() }

// Suivant renvoie le palier suivant depuis actuel, vers le haut (sens > 0) ou
// vers le bas, borné au plan. Faux s'il n'y a plus de palier dans ce sens.
func (p Plan) Suivant(actuel, sens int) (int, bool) {
	cible := actuel + p.Palier
	if sens < 0 {
		cible = actuel - p.Palier
	}
	cible = min(max(cible, p.Origine), p.Max())
	return cible, cible != actuel
}

// Paliers renvoie les consignes successives de depuis à cible, cible incluse.
func (p Plan) Paliers(depuis, cible int) ([]int, error) {
	if !p.Autorise(depuis) || !p.Autorise(cible) {
		return nil, fmt.Errorf("hors plage : %d → %d tr/min (permis : %d à %d)", depuis, cible, p.Origine, p.Max())
	}
	var paliers []int
	sens := 1
	if cible < depuis {
		sens = -1
	}
	for c := depuis; c != cible; {
		c, _ = p.Suivant(c, sens)
		if (sens > 0 && c > cible) || (sens < 0 && c < cible) {
			c = cible
		}
		paliers = append(paliers, c)
	}
	return paliers, nil
}
