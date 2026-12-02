package kwp

import (
	"context"
	"encoding/binary"
	"fmt"
	"strings"
)

// Valeur est une grandeur d'un bloc de mesure.
type Valeur struct {
	Nom    string
	Valeur float64
	Unite  string
}

// Bloc est un bloc de mesure décodé.
type Bloc struct {
	Numero  int
	Titre   string
	Valeurs []Valeur
}

// BlocsConnus sont les blocs décodés par l'application, dans l'ordre d'affichage.
var BlocsConnus = []struct {
	Numero int
	Titre  string
}{
	{1, "Base : régime, température, tension"},
	{3, "Recirculation des gaz (EGR) et débit d'air"},
	{11, "Suralimentation (turbo)"},
	{13, "Régularité de marche par cylindre"},
}

// LitBloc lit et décode un bloc de mesure. Encodages propres au simulateur,
// à confronter à l'EDC16 réel.
func (c *Client) LitBloc(ctx context.Context, numero int) (Bloc, error) {
	titre := ""
	for _, b := range BlocsConnus {
		if b.Numero == numero {
			titre = b.Titre
		}
	}
	if titre == "" {
		return Bloc{}, fmt.Errorf("bloc %03d non décodé", numero)
	}
	rep, err := c.requete(ctx, 0x21, byte(numero))
	if err != nil {
		return Bloc{}, err
	}
	d := rep[2:]
	u16 := func(i int) float64 { return float64(binary.BigEndian.Uint16(d[i:])) }
	taille := map[int]int{1: 5, 3: 7, 11: 7, 13: 8}[numero]
	if len(d) != taille {
		return Bloc{}, fmt.Errorf("bloc %03d illisible : % X", numero, rep)
	}
	b := Bloc{Numero: numero, Titre: titre}
	switch numero {
	case 1:
		b.Valeurs = []Valeur{
			{"Régime", u16(0), "tr/min"},
			{"Liquide de refroidissement", float64(d[2]) - 40, "°C"},
			{"Tension", u16(3) / 1000, "V"},
		}
	case 3:
		b.Valeurs = []Valeur{
			{"Régime", u16(0), "tr/min"},
			{"Débit d'air, consigne", u16(2), "mg/coup"},
			{"Débit d'air, mesuré", u16(4), "mg/coup"},
			{"Commande vanne EGR", float64(d[6]), "%"},
		}
	case 11:
		b.Valeurs = []Valeur{
			{"Régime", u16(0), "tr/min"},
			{"Suralimentation, consigne", u16(2), "mbar"},
			{"Suralimentation, mesurée", u16(4), "mbar"},
			{"Commande vanne N75", float64(d[6]), "%"},
		}
	case 13:
		for i := range 4 {
			b.Valeurs = append(b.Valeurs, Valeur{
				fmt.Sprintf("Cylindre %d", i+1),
				float64(int16(binary.BigEndian.Uint16(d[2*i:]))) / 100, "mg/coup",
			})
		}
	}
	return b, nil
}

// Identite décrit le calculateur.
type Identite struct {
	Reference   string
	Designation string
	Logiciel    string
	Codage      string
}

// Identification lit l'identification du calculateur (service 1A).
func (c *Client) Identification(ctx context.Context) (Identite, error) {
	rep, err := c.requete(ctx, 0x1A, 0x9B)
	if err != nil {
		return Identite{}, err
	}
	champs := strings.Split(string(rep[2:]), ";")
	if len(champs) != 4 {
		return Identite{}, fmt.Errorf("identification illisible : %q", rep[2:])
	}
	return Identite{champs[0], champs[1], champs[2], champs[3]}, nil
}

// DefautsConstructeur lit les codes défaut constructeur (5 chiffres).
func (c *Client) DefautsConstructeur(ctx context.Context) ([]string, error) {
	rep, err := c.requete(ctx, 0x18, 0x02, 0xFF, 0x00)
	if err != nil {
		return nil, err
	}
	if len(rep) < 2 || len(rep) != 2+3*int(rep[1]) {
		return nil, fmt.Errorf("défauts constructeur illisibles : % X", rep)
	}
	codes := make([]string, 0, rep[1])
	for i := 2; i < len(rep); i += 3 {
		codes = append(codes, fmt.Sprintf("%05d", binary.BigEndian.Uint16(rep[i:])))
	}
	return codes, nil
}

// EffaceDefautsConstructeur efface les codes défaut constructeur.
func (c *Client) EffaceDefautsConstructeur(ctx context.Context) error {
	_, err := c.requete(ctx, 0x14, 0xFF, 0x00)
	return err
}
