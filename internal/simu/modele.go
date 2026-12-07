package simu

import (
	"fmt"
	"strings"
	"time"
)

// Modele décrit un boîtier OBD du commerce tel que le simulateur l'imite :
// ses réponses d'identification et ce qu'il sait faire en plus de l'ELM327.
//
// Les chaînes d'identification de l'OBDLink EX suivent la documentation des
// puces STN de ScanTool ; elles sont à confronter au vrai boîtier (lancer
// « max-vag -port … -scan », qui envoie aussi STI et STDI).
type Modele struct {
	Nom      string        // nom commercial, pour l'affichage
	ATI      string        // réponse à ATI et ATZ
	AT1      string        // réponse à AT@1 (description du boîtier)
	STN      bool          // puce STN : commandes ST en plus des commandes AT
	STI      string        // réponse à STI (puce et micrologiciel)
	STDI     string        // réponse à STDI (matériel)
	STSN     string        // réponse à STSN (numéro de série)
	Latence  time.Duration // délai typique par échange
	DebitUSB int           // débit série par défaut, en bauds
}

var (
	// ModeleMS327 est l'OBDMONSTER MS-327 : clone ELM327 v1.5 sur PIC18F25K80.
	ModeleMS327 = Modele{
		Nom: "OBDMONSTER MS-327", ATI: "ELM327 v1.5", AT1: "OBDII to RS232 Interpreter",
		Latence: 30 * time.Millisecond, DebitUSB: 38400,
	}
	// ModeleOBDLinkEX est l'OBDLink EX de ScanTool : puce STN2230, compatible
	// ELM327, branché en USB.
	ModeleOBDLinkEX = Modele{
		Nom: "OBDLink EX", ATI: "ELM327 v1.4b", AT1: "OBDLink EX",
		STN: true, STI: "STN2230 v5.10.3", STDI: "OBDLink EX r1.1", STSN: "SIMU00000001",
		Latence: 10 * time.Millisecond, DebitUSB: 115200,
	}
	// Modeles liste les modèles simulés, par nom court pour les options.
	Modeles = map[string]Modele{"ms327": ModeleMS327, "obdlink-ex": ModeleOBDLinkEX}
)

// ModeleParNom renvoie le modèle d'après son nom court (ms327, obdlink-ex).
func ModeleParNom(nom string) (Modele, error) {
	m, ok := Modeles[strings.ToLower(nom)]
	if !ok {
		return Modele{}, fmt.Errorf("boîtier inconnu %q : ms327 ou obdlink-ex", nom)
	}
	return m, nil
}

// AvecModele choisit le boîtier imité ; MS-327 par défaut. Sa latence
// typique (m.Latence) n'est appliquée que par AvecLatence : sans elle, le
// boîtier simulé répond sans délai, ce qui garde les tests rapides.
func AvecModele(m Modele) OptionBoitier {
	return func(b *Boitier) { b.modele = m }
}

// Protocoles OBD connus des puces STN (STP) : numéro et libellé (STPRS).
var protocolesSTN = map[string]string{
	"31": "ISO 9141-2",
	"32": "ISO 14230-4 (KWP2000), init. 5 bauds",
	"33": "ISO 14230-4 (KWP2000), init. rapide",
	"34": "ISO 15765-4 (CAN 11 bits, 500 kbit/s)",
	"35": "ISO 15765-4 (CAN 29 bits, 500 kbit/s)",
}

// st traite les commandes propres aux puces STN (sans le préfixe « ST »).
func (b *Boitier) st(cmd string) string {
	m := b.modele
	switch {
	case cmd == "I":
		return m.STI
	case cmd == "DI":
		return m.STDI
	case cmd == "SN":
		return m.STSN
	case cmd == "PR":
		return b.protocoleSTN
	case cmd == "PRS":
		return protocolesSTN[b.protocoleSTN]
	case strings.HasPrefix(cmd, "P") && !strings.HasPrefix(cmd, "PX"):
		if _, ok := protocolesSTN[cmd[1:]]; !ok {
			return "?"
		}
		b.protocoleSTN = cmd[1:]
		return "OK"
	case strings.HasPrefix(cmd, "PX"):
		return b.stpx(cmd[2:])
	}
	return "?"
}

// stpx envoie une trame avec ses options, « STPX H:7E0, D:2101 » : seule la
// donnée D compte pour le calculateur simulé ; l'en-tête H est accepté.
func (b *Boitier) stpx(options string) string {
	donnee := ""
	for _, champ := range strings.Split(options, ",") {
		cle, valeur, ok := strings.Cut(champ, ":")
		if !ok {
			return "?"
		}
		switch cle {
		case "D":
			donnee = valeur
		case "H", "T", "R", "F":
		default:
			return "?"
		}
	}
	if donnee == "" {
		return "?"
	}
	return b.requete(donnee)
}
