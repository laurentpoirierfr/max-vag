// Package kwp dialogue avec le calculateur moteur en diagnostic constructeur,
// sur le modèle de KWP2000 (ISO 14230) : session, accès protégé, blocs de
// mesure, canaux d'adaptation.
//
// Les identifiants de blocs, le canal du ralenti et le calcul de la clé
// suivent pour l'instant le calculateur simulé ; ils seront ajustés sur l'EDC16
// réel en phase 1.
package kwp

import (
	"context"
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/laurentpoirierfr/max-vag/internal/elm"
)

// Identifiants utilisés.
const (
	SessionDiagnostic byte = 0x89
	CanalRalenti      byte = 0x01
	BlocBase          byte = 0x01
	BlocRegularite    byte = 0x13
)

var libelles = map[byte]string{
	0x11: "service non supporté",
	0x12: "sous-fonction non supportée",
	0x22: "conditions non remplies",
	0x31: "valeur hors plage",
	0x33: "accès refusé, connexion requise",
	0x35: "code d'accès invalide",
	0x36: "trop d'essais, couper le contact avant de réessayer",
}

// ErreurNegative est un refus du calculateur (réponse 7F).
type ErreurNegative struct{ Service, Code byte }

func (e *ErreurNegative) Error() string {
	l, ok := libelles[e.Code]
	if !ok {
		l = "refus"
	}
	return fmt.Sprintf("calculateur : service %02X refusé, %s (%02X)", e.Service, l, e.Code)
}

// Client parle au calculateur moteur à travers le boîtier.
type Client struct{ a *elm.Adaptateur }

// NouveauClient parle au calculateur à travers a.
func NouveauClient(a *elm.Adaptateur) *Client { return &Client{a: a} }

func (c *Client) requete(ctx context.Context, req ...byte) ([]byte, error) {
	parts := make([]string, len(req))
	for i, b := range req {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	rep, err := c.a.Requete(ctx, strings.Join(parts, " "))
	if err != nil {
		return nil, err
	}
	if len(rep) >= 3 && rep[0] == 0x7F {
		return nil, &ErreurNegative{Service: rep[1], Code: rep[2]}
	}
	if rep[0] != req[0]+0x40 {
		return nil, fmt.Errorf("réponse inattendue au service %02X : % X", req[0], rep)
	}
	return rep, nil
}

// OuvreSession ouvre la session de diagnostic constructeur.
func (c *Client) OuvreSession(ctx context.Context) error {
	_, err := c.requete(ctx, 0x10, SessionDiagnostic)
	return err
}

// Connexion déverrouille les écritures avec le code d'accès (graine puis clé).
func (c *Client) Connexion(ctx context.Context, code uint16) error {
	rep, err := c.requete(ctx, 0x27, 0x01)
	if err != nil {
		return err
	}
	if len(rep) != 4 {
		return fmt.Errorf("graine illisible : % X", rep)
	}
	cle := binary.BigEndian.Uint16(rep[2:]) ^ code
	_, err = c.requete(ctx, 0x27, 0x02, byte(cle>>8), byte(cle))
	return err
}

// Base regroupe les valeurs du bloc de mesure 01.
type Base struct {
	Regime   int     // tr/min
	Liquide  int     // °C
	TensionV float64 // V
}

// LitBase lit le bloc de mesure 01.
func (c *Client) LitBase(ctx context.Context) (Base, error) {
	rep, err := c.requete(ctx, 0x21, BlocBase)
	if err != nil {
		return Base{}, err
	}
	if len(rep) != 7 {
		return Base{}, fmt.Errorf("bloc 01 illisible : % X", rep)
	}
	return Base{
		Regime:   int(binary.BigEndian.Uint16(rep[2:])),
		Liquide:  int(rep[4]) - 40,
		TensionV: float64(binary.BigEndian.Uint16(rep[5:])) / 1000,
	}, nil
}

// LitRegularite lit le bloc 013 : écart de débit injecté par cylindre, en mg/coup.
func (c *Client) LitRegularite(ctx context.Context) ([4]float64, error) {
	var ecarts [4]float64
	rep, err := c.requete(ctx, 0x21, BlocRegularite)
	if err != nil {
		return ecarts, err
	}
	if len(rep) != 10 {
		return ecarts, fmt.Errorf("bloc 013 illisible : % X", rep)
	}
	for i := range ecarts {
		ecarts[i] = float64(int16(binary.BigEndian.Uint16(rep[2+2*i:]))) / 100
	}
	return ecarts, nil
}

// LitAdaptation lit la valeur d'un canal d'adaptation.
func (c *Client) LitAdaptation(ctx context.Context, canal byte) (uint16, error) {
	rep, err := c.requete(ctx, 0x22, 0x00, canal)
	if err != nil {
		return 0, err
	}
	if len(rep) != 5 || rep[2] != canal {
		return 0, fmt.Errorf("canal %02X illisible : % X", canal, rep)
	}
	return binary.BigEndian.Uint16(rep[3:]), nil
}

// EcritAdaptation écrit la valeur d'un canal d'adaptation. Connexion requise.
func (c *Client) EcritAdaptation(ctx context.Context, canal byte, valeur uint16) error {
	_, err := c.requete(ctx, 0x2E, 0x00, canal, byte(valeur>>8), byte(valeur))
	return err
}
