// Package simu simule l'intégralité du matériel externe : le boîtier OBD à
// puce ELM327 et, derrière lui, le moteur 1.9 TDI 85 ch (AXC) d'un T5 de 2005
// avec son calculateur Bosch EDC16.
//
// Les encodages des blocs de mesure, le canal d'adaptation du ralenti et le
// calcul de la clé d'accès sont propres au simulateur : ils devront être
// confrontés au vrai calculateur avant toute écriture réelle.
package simu

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sync"
	"time"
)

// Valeurs du moteur simulé.
const (
	RalentiOrigine uint16 = 820  // consigne de ralenti d'origine, tr/min
	RalentiMin     uint16 = 750  // borne basse acceptée par le calculateur simulé
	RalentiMax     uint16 = 1000 // borne haute acceptée par le calculateur simulé
	LiquideMoteur         = 88.0 // température de fonctionnement, °C
)

// Vehicule simule le moteur et ses capteurs. Son état évolue avec le temps :
// le régime rejoint la consigne de ralenti, le liquide chauffe jusqu'à 88 °C.
// Il est sûr pour un usage concurrent.
type Vehicule struct {
	mu       sync.Mutex
	horloge  func() time.Time
	derniere time.Time
	alea     *rand.Rand
	regime   float64
	liquide  float64
	batterie float64
	vitesse  int
	consigne uint16
	ecarts   [4]float64
	defauts  []uint16
	// defautsVAG sont les codes défaut constructeur, à 5 chiffres.
	defautsVAG []uint16
}

// OptionVehicule règle le véhicule simulé.
type OptionVehicule func(*Vehicule)

// AvecHorloge remplace l'horloge, pour des tests déterministes.
func AvecHorloge(h func() time.Time) OptionVehicule {
	return func(v *Vehicule) { v.horloge = h }
}

// AvecGraine fixe la graine du bruit de mesure.
func AvecGraine(g uint64) OptionVehicule {
	return func(v *Vehicule) { v.alea = rand.New(rand.NewPCG(g, g^0x9e3779b97f4a7c15)) }
}

// AvecLiquide fixe la température initiale du liquide de refroidissement.
func AvecLiquide(c float64) OptionVehicule {
	return func(v *Vehicule) { v.liquide = c }
}

// AvecBatterie fixe la tension du réseau de bord.
func AvecBatterie(volts float64) OptionVehicule {
	return func(v *Vehicule) { v.batterie = volts }
}

// NouveauVehicule renvoie un moteur au ralenti d'origine, à froid par défaut.
func NouveauVehicule(opts ...OptionVehicule) *Vehicule {
	v := &Vehicule{
		horloge:  time.Now,
		regime:   float64(RalentiOrigine),
		liquide:  25,
		batterie: 13.9,
		consigne: RalentiOrigine,
		ecarts:   [4]float64{0.42, -0.31, 0.18, -0.29},
		defauts:  []uint16{0x0380}, // P0380 : circuit de préchauffage
		// Codes constructeur fictifs, pour l'affichage.
		defautsVAG: []uint16{16785, 18058},
	}
	AvecGraine(1)(v)
	for _, opt := range opts {
		opt(v)
	}
	v.derniere = v.horloge()
	return v
}

// avance fait évoluer l'état jusqu'à maintenant. Appelée verrou pris.
func (v *Vehicule) avance() {
	maintenant := v.horloge()
	dt := maintenant.Sub(v.derniere).Seconds()
	v.derniere = maintenant
	if dt <= 0 {
		return
	}
	v.regime += (float64(v.consigne) - v.regime) * (1 - math.Exp(-dt/0.8))
	v.liquide += (LiquideMoteur - v.liquide) * (1 - math.Exp(-dt/240))
}

// Regime renvoie le régime moteur mesuré, en tr/min, avec un bruit de ±5.
func (v *Vehicule) Regime() float64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.avance()
	return v.regime + (v.alea.Float64()-0.5)*10
}

// Liquide renvoie la température du liquide de refroidissement, en °C.
func (v *Vehicule) Liquide() float64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.avance()
	return v.liquide
}

// Batterie renvoie la tension du réseau de bord, en volts.
func (v *Vehicule) Batterie() float64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.batterie
}

// Vitesse renvoie la vitesse du véhicule, en km/h.
func (v *Vehicule) Vitesse() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.vitesse
}

// FixeVitesse simule un véhicule qui roule.
func (v *Vehicule) FixeVitesse(kmh int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.vitesse = kmh
}

// Ecarts renvoie l'écart de débit injecté par cylindre (bloc 013), en mg/coup.
func (v *Vehicule) Ecarts() [4]float64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.ecarts
}

// Defauts renvoie les codes défaut mémorisés.
func (v *Vehicule) Defauts() []uint16 {
	v.mu.Lock()
	defer v.mu.Unlock()
	return append([]uint16(nil), v.defauts...)
}

// EffaceDefauts vide la mémoire de défauts.
func (v *Vehicule) EffaceDefauts() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.defauts = nil
}

// DefautsConstructeur renvoie les codes défaut constructeur mémorisés.
func (v *Vehicule) DefautsConstructeur() []uint16 {
	v.mu.Lock()
	defer v.mu.Unlock()
	return append([]uint16(nil), v.defautsVAG...)
}

// EffaceDefautsConstructeur vide la mémoire de défauts constructeur.
func (v *Vehicule) EffaceDefautsConstructeur() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.defautsVAG = nil
}

// Consigne renvoie la consigne de ralenti, en tr/min.
func (v *Vehicule) Consigne() uint16 {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.consigne
}

// FixeConsigne change la consigne de ralenti, dans les bornes du calculateur.
func (v *Vehicule) FixeConsigne(trMin uint16) error {
	if trMin < RalentiMin || trMin > RalentiMax {
		return fmt.Errorf("consigne %d tr/min hors bornes [%d, %d]", trMin, RalentiMin, RalentiMax)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.avance()
	v.consigne = trMin
	return nil
}

// Ressenti renvoie un indice de vibrations ressenties de 0 à 10. Avec un volant
// monomasse, elles baissent quand le ralenti monte ; un déséquilibre entre
// cylindres en ajoute. C'est un modèle illustratif, non une mesure.
func (v *Vehicule) Ressenti() float64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.avance()
	indice := math.Max(0, (960-v.regime)/28)
	for _, e := range v.ecarts {
		indice += math.Abs(e) * 1.5
	}
	return math.Min(10, indice)
}
