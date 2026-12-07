package gui

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/laurentpoirierfr/max-vag/internal/kwp"
	"github.com/laurentpoirierfr/max-vag/internal/session"
)

type (
	C = layout.Context
	D = layout.Dimensions
)

// Couleurs.
var (
	coulFond     = color.NRGBA{R: 0xF3, G: 0xF4, B: 0xF6, A: 0xFF}
	coulCarte    = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	coulTexte    = color.NRGBA{R: 0x1F, G: 0x23, B: 0x28, A: 0xFF}
	coulDiscret  = color.NRGBA{R: 0x5F, G: 0x67, B: 0x70, A: 0xFF}
	coulAccent   = color.NRGBA{R: 0x1F, G: 0x6F, B: 0xEB, A: 0xFF}
	coulConsigne = color.NRGBA{R: 0xD1, G: 0x6B, B: 0x0F, A: 0xFF}
	coulBon      = color.NRGBA{R: 0x1A, G: 0x7F, B: 0x37, A: 0xFF}
	coulAlerte   = color.NRGBA{R: 0xCF, G: 0x22, B: 0x2E, A: 0xFF}
	coulGrille   = color.NRGBA{R: 0xD8, G: 0xDC, B: 0xE0, A: 0xFF}
	coulOngletOn = color.NRGBA{R: 0xDD, G: 0xE9, B: 0xFB, A: 0xFF}
)

// Vue dessine l'interface à partir du contrôleur. Elle garde l'état des
// widgets (boutons, listes) d'une image à l'autre.
type Vue struct {
	c  *Controleur
	th *material.Theme

	onglets                                [nbOnglets]widget.Clickable
	bConnecte, bOuvre, bPlus, bMoins, bOri widget.Clickable
	bLireDef, bEffDef, bIdent              widget.Clickable
	bEnreg, bExport                        widget.Clickable
	choixBoitier                           listeDeroulante
	bBlocs                                 [4]widget.Clickable
	page, liste                            widget.List
}

// NouvelleVue prépare le thème et les widgets.
func NouvelleVue(c *Controleur) *Vue {
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	th.Palette = material.Palette{Bg: coulFond, Fg: coulTexte, ContrastBg: coulAccent, ContrastFg: coulCarte}
	v := &Vue{c: c, th: th}
	v.page.Axis = layout.Vertical
	v.liste.Axis = layout.Vertical
	return v
}

// Dessine traite les clics de l'image précédente puis dessine l'image.
func (v *Vue) Dessine(gtx C) D {
	v.traiteClics(gtx)
	e, onglet := v.c.Instantane()
	paint.Fill(gtx.Ops, coulFond)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return v.entete(gtx, e) }),
		layout.Rigid(func(gtx C) D { return v.barreOnglets(gtx, onglet) }),
		layout.Flexed(1, func(gtx C) D {
			return material.List(v.th, &v.page).Layout(gtx, 1, func(gtx C, _ int) D {
				return layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx C) D {
					switch onglet {
					case OngletRalenti:
						return v.ongletRalenti(gtx, e)
					case OngletBlocs:
						return v.ongletBlocs(gtx, e)
					case OngletDefauts:
						return v.ongletDefauts(gtx, e)
					case OngletIdentification:
						return v.ongletIdentification(gtx, e)
					case OngletJournal:
						return v.ongletJournal(gtx, e)
					}
					return v.ongletTableau(gtx, e)
				})
			})
		}),
		layout.Rigid(func(gtx C) D { return v.pied(gtx, e) }),
	)
}

func (v *Vue) traiteClics(gtx C) {
	for i := range v.onglets {
		if v.onglets[i].Clicked(gtx) {
			v.c.ChoisitOnglet(i)
		}
	}
	for i := range v.bBlocs {
		if v.bBlocs[i].Clicked(gtx) {
			v.c.ChoisitBloc(kwp.BlocsConnus[i].Numero)
		}
	}
	if i, ok := v.choixBoitier.Choisi(gtx); ok {
		v.c.ChoisitSource(i)
	}
	switch {
	case v.bConnecte.Clicked(gtx):
		v.c.Connecte()
	case v.bOuvre.Clicked(gtx):
		v.c.OuvreRalenti()
	case v.bPlus.Clicked(gtx):
		v.c.Palier(1)
	case v.bMoins.Clicked(gtx):
		v.c.Palier(-1)
	case v.bOri.Clicked(gtx):
		v.c.RetourOrigine()
	case v.bLireDef.Clicked(gtx):
		v.c.LitDefauts()
	case v.bEffDef.Clicked(gtx):
		v.c.EffaceDefauts()
	case v.bIdent.Clicked(gtx):
		v.c.LitIdentification()
	case v.bEnreg.Clicked(gtx):
		v.c.BasculeEnregistrement()
	case v.bExport.Clicked(gtx):
		v.c.Exporte()
	}
}

// --- éléments communs ---

func (v *Vue) texte(taille unit.Sp, coul color.NRGBA, gras bool, s string) layout.Widget {
	return func(gtx C) D {
		l := material.Label(v.th, taille, s)
		l.Color = coul
		if gras {
			l.Font.Weight = font.SemiBold
		}
		return l.Layout(gtx)
	}
}

// carte dessine w sur un fond blanc arrondi, sur toute la largeur offerte.
func carte(gtx C, w layout.Widget) D {
	macro := op.Record(gtx.Ops)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	dims := layout.UniformInset(unit.Dp(16)).Layout(gtx, w)
	appel := macro.Stop()
	rayon := gtx.Dp(8)
	paint.FillShape(gtx.Ops, coulCarte, clip.UniformRRect(image.Rectangle{Max: dims.Size}, rayon).Op(gtx.Ops))
	appel.Add(gtx.Ops)
	return dims
}

func espace(dp unit.Dp) layout.FlexChild {
	return layout.Rigid(layout.Spacer{Width: dp, Height: dp}.Layout)
}

// bouton dessine un bouton, grisé et inactif si actif est faux.
func (v *Vue) bouton(gtx C, b *widget.Clickable, libelle string, actif bool) D {
	if !actif {
		gtx = gtx.Disabled()
	}
	return material.Button(v.th, b, libelle).Layout(gtx)
}

func (v *Vue) ligneBoutons(gtx C, boutons ...layout.Widget) D {
	var enfants []layout.FlexChild
	for i, b := range boutons {
		if i > 0 {
			enfants = append(enfants, espace(8))
		}
		enfants = append(enfants, layout.Rigid(b))
	}
	return layout.Flex{}.Layout(gtx, enfants...)
}

// valeur dessine une étiquette et une grande valeur, pour une tuile.
func (v *Vue) tuile(gtx C, etiquette, valeur string) D {
	return carte(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(v.texte(13, coulDiscret, false, etiquette)),
			espace(4),
			layout.Rigid(v.texte(28, coulTexte, true, valeur)),
		)
	})
}

func (v *Vue) rangee(gtx C, cases ...layout.Widget) D {
	var enfants []layout.FlexChild
	for i, w := range cases {
		if i > 0 {
			enfants = append(enfants, espace(12))
		}
		enfants = append(enfants, layout.Flexed(1, w))
	}
	return layout.Flex{}.Layout(gtx, enfants...)
}

func (v *Vue) titre(s string) layout.Widget { return v.texte(16, coulTexte, true, s) }

// --- entête, onglets, pied ---

func (v *Vue) entete(gtx C, e etat) D {
	return layout.Inset{Top: 12, Bottom: 8, Left: 16, Right: 16}.Layout(gtx, func(gtx C) D {
		etatConnexion, coul := "non connecté", coulAlerte
		switch {
		case e.occupe != "" && !e.connecte:
			etatConnexion, coul = "connexion…", coulDiscret
		case e.connecte:
			etatConnexion, coul = "connecté · "+e.boitier.Nom(), coulBon
		}
		vehicule := "T5 1.9 TDI 85 ch (AXC)"
		if e.lectureSeule {
			vehicule += " · lecture seule"
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(v.texte(20, coulTexte, true, "max-vag")),
			espace(12),
			layout.Rigid(v.texte(13, coulDiscret, false, vehicule)),
			espace(16),
			layout.Rigid(v.texte(13, coulDiscret, false, "Boîtier")),
			espace(8),
			layout.Rigid(func(gtx C) D {
				return v.choixBoitier.Layout(gtx, v, v.c.Sources(), e.choix, e.occupe == "")
			}),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(v.texte(13, coul, true, etatConnexion)),
			espace(12),
			layout.Rigid(func(gtx C) D {
				if e.connecte || e.choix < 0 {
					return D{}
				}
				return v.bouton(gtx, &v.bConnecte, "Reconnecter", e.occupe == "")
			}),
		)
	})
}

func (v *Vue) barreOnglets(gtx C, onglet int) D {
	return layout.Inset{Left: 16, Right: 16}.Layout(gtx, func(gtx C) D {
		var enfants []layout.FlexChild
		for i := range v.onglets {
			i := i
			enfants = append(enfants, layout.Rigid(func(gtx C) D {
				return material.Clickable(gtx, &v.onglets[i], func(gtx C) D {
					macro := op.Record(gtx.Ops)
					coul := coulDiscret
					if i == onglet {
						coul = coulAccent
					}
					dims := layout.Inset{Top: 8, Bottom: 8, Left: 14, Right: 14}.Layout(gtx,
						v.texte(14, coul, i == onglet, nomsOnglets[i]))
					appel := macro.Stop()
					if i == onglet {
						paint.FillShape(gtx.Ops, coulOngletOn,
							clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(6)).Op(gtx.Ops))
					}
					appel.Add(gtx.Ops)
					return dims
				})
			}))
		}
		return layout.Flex{}.Layout(gtx, enfants...)
	})
}

func (v *Vue) pied(gtx C, e etat) D {
	ligne := "Prêt."
	if n := len(e.journal); n > 0 {
		ligne = e.journal[n-1]
	}
	if e.occupe != "" {
		ligne = e.occupe + "…"
	}
	return layout.Inset{Top: 6, Bottom: 8, Left: 16, Right: 16}.Layout(gtx,
		func(gtx C) D {
			l := material.Label(v.th, 12, ligne)
			l.Color, l.MaxLines = coulDiscret, 1
			return l.Layout(gtx)
		})
}

// --- onglets ---

func (v *Vue) valeurs(e etat) (regime, liquide, vitesse, tension string) {
	if !e.aMesures {
		return "—", "—", "—", "—"
	}
	m := e.mesures
	return fmt.Sprintf("%d tr/min", m.Regime), fmt.Sprintf("%d °C", m.Liquide),
		fmt.Sprintf("%d km/h", m.Vitesse), fmt.Sprintf("%.1f V", m.TensionV)
}

func (v *Vue) ongletTableau(gtx C, e etat) D {
	regime, liquide, vitesse, tension := v.valeurs(e)
	enfants := []layout.FlexChild{
		layout.Rigid(func(gtx C) D {
			return v.rangee(gtx,
				func(gtx C) D { return v.tuile(gtx, "Régime", regime) },
				func(gtx C) D { return v.tuile(gtx, "Liquide de refroidissement", liquide) },
				func(gtx C) D { return v.tuile(gtx, "Vitesse", vitesse) },
				func(gtx C) D { return v.tuile(gtx, "Tension", tension) },
			)
		}),
		espace(12),
		layout.Rigid(func(gtx C) D {
			return carte(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(v.titre("Régime sur la dernière minute")),
					espace(8),
					layout.Rigid(func(gtx C) D { return v.graphe(gtx, e, 220) }),
				)
			})
		}),
	}
	if !e.connecte {
		enfants = append([]layout.FlexChild{
			layout.Rigid(v.texte(14, coulDiscret, false, "Appuyez sur « Connecter » pour joindre le boîtier.")),
			espace(12),
		}, enfants...)
	}
	if e.simule {
		enfants = append(enfants, espace(12), layout.Rigid(func(gtx C) D { return v.carteVibrations(gtx, e) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, enfants...)
}

func (v *Vue) carteVibrations(gtx C, e etat) D {
	return carte(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(v.titre("Vibrations ressenties")),
			layout.Rigid(v.texte(12, coulDiscret, false, "Modèle du simulateur : baisse quand le ralenti monte, monte avec l'écart entre cylindres.")),
			espace(8),
			layout.Rigid(func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D { return jauge(gtx, e.vibration/10, coulConsigne) }),
					espace(12),
					layout.Rigid(v.texte(16, coulTexte, true, fmt.Sprintf("%.1f / 10", e.vibration))),
				)
			}),
		)
	})
}

// pastille dessine un disque de couleur : vert pour une condition remplie,
// rouge sinon. La police embarquée n'a pas les signes ✓ et ✗.
func pastille(gtx C, coul color.NRGBA) D {
	d := gtx.Dp(12)
	paint.FillShape(gtx.Ops, coul, clip.Ellipse{Max: image.Pt(d, d)}.Op(gtx.Ops))
	return D{Size: image.Pt(d, d)}
}

// jauge dessine une barre horizontale remplie à la fraction f.
func jauge(gtx C, f float64, coul color.NRGBA) D {
	h := gtx.Dp(14)
	w := gtx.Constraints.Max.X
	f = min(max(f, 0), 1)
	paint.FillShape(gtx.Ops, coulGrille, clip.UniformRRect(image.Rect(0, 0, w, h), h/2).Op(gtx.Ops))
	if p := int(float64(w) * f); p > 0 {
		paint.FillShape(gtx.Ops, coul, clip.UniformRRect(image.Rect(0, 0, p, h), h/2).Op(gtx.Ops))
	}
	return D{Size: image.Pt(w, h)}
}

func (v *Vue) ongletRalenti(gtx C, e etat) D {
	r := e.ralenti
	lectureSeule := e.lectureSeule
	libre := e.connecte && e.occupe == ""
	gauche := func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return carte(gtx, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, v.panneauConsigne(e, r, lectureSeule, libre)...)
				})
			}),
			espace(12),
			layout.Rigid(func(gtx C) D { return v.carteGarde(gtx, e) }),
		)
	}
	droite := func(gtx C) D {
		enfants := []layout.FlexChild{
			layout.Rigid(func(gtx C) D {
				return carte(gtx, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(v.titre("Régime (bleu) et consigne (orange)")),
						espace(8),
						layout.Rigid(func(gtx C) D { return v.graphe(gtx, e, 200) }),
					)
				})
			}),
			espace(12),
			layout.Rigid(func(gtx C) D { return v.carteRegularite(gtx, e) }),
		}
		if e.simule {
			enfants = append(enfants, espace(12), layout.Rigid(func(gtx C) D { return v.carteVibrations(gtx, e) }))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, enfants...)
	}
	return layout.Flex{}.Layout(gtx,
		layout.Flexed(0.42, gauche),
		espace(12),
		layout.Flexed(0.58, droite),
	)
}

func (v *Vue) panneauConsigne(e etat, r session.EtatRalenti, lectureSeule, libre bool) []layout.FlexChild {
	enfants := []layout.FlexChild{layout.Rigid(v.titre("Consigne de ralenti"))}
	switch {
	case lectureSeule:
		enfants = append(enfants, espace(8), layout.Rigid(v.texte(13, coulAlerte, false,
			"Bloqué sur le boîtier réel : les encodages constructeur ne sont pas encore validés sur l'EDC16.")))
	case !r.Ouvert:
		enfants = append(enfants,
			espace(8),
			layout.Rigid(v.texte(13, coulDiscret, false,
				"L'ouverture se connecte au calculateur avec le code d'accès, lit la consigne d'origine et la sauvegarde sur disque.")),
			espace(12),
			layout.Rigid(func(gtx C) D { return v.bouton(gtx, &v.bOuvre, "Ouvrir le réglage", libre) }),
		)
	default:
		enfants = append(enfants,
			espace(8),
			layout.Rigid(func(gtx C) D {
				return v.rangee(gtx,
					func(gtx C) D { return v.chiffre(gtx, "Origine", fmt.Sprintf("%d", r.Origine)) },
					func(gtx C) D { return v.chiffre(gtx, "Consigne", fmt.Sprintf("%d", r.Consigne)) },
					func(gtx C) D { return v.chiffre(gtx, "Maximum", fmt.Sprintf("%d", r.Max)) },
				)
			}),
			espace(4),
			layout.Rigid(v.texte(12, coulDiscret, false, fmt.Sprintf("tr/min · paliers de %d · sauvegarde : %s", r.Palier, r.Fichier))),
			espace(12),
			layout.Rigid(func(gtx C) D {
				peutEcrire := libre && len(e.garde) == 0
				return v.ligneBoutons(gtx,
					func(gtx C) D {
						return v.bouton(gtx, &v.bMoins, fmt.Sprintf("− %d", r.Palier), peutEcrire && r.Consigne > r.Origine)
					},
					func(gtx C) D {
						return v.bouton(gtx, &v.bPlus, fmt.Sprintf("+ %d", r.Palier), peutEcrire && r.Consigne < r.Max)
					},
					func(gtx C) D {
						return v.bouton(gtx, &v.bOri, "Revenir à l'origine", peutEcrire && r.Consigne != r.Origine)
					},
				)
			}),
		)
	}
	return enfants
}

func (v *Vue) chiffre(gtx C, etiquette, valeur string) D {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(v.texte(12, coulDiscret, false, etiquette)),
		layout.Rigid(v.texte(24, coulTexte, true, valeur)),
	)
}

func (v *Vue) carteGarde(gtx C, e etat) D {
	_, liquide, vitesse, tension := v.valeurs(e)
	condition := func(ok bool, libelle, valeur string) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			coul := coulBon
			if !ok {
				coul = coulAlerte
			}
			return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return pastille(gtx, coul) }),
					espace(8),
					layout.Flexed(1, v.texte(14, coulTexte, false, libelle)),
					layout.Rigid(v.texte(14, coulDiscret, false, valeur)),
				)
			})
		})
	}
	m := e.mesures
	enfants := []layout.FlexChild{
		layout.Rigid(v.titre("Garde-fous avant écriture")),
		espace(8),
		condition(e.aMesures && m.Vitesse == 0, "Véhicule à l'arrêt", vitesse),
		condition(e.aMesures && m.TensionV >= 12.2, "Tension ≥ 12,2 V", tension),
		condition(e.aMesures && m.Liquide >= 80, "Moteur chaud (≥ 80 °C)", liquide),
		condition(e.ralenti.Ouvert && e.ralenti.Fichier != "", "Valeur d'origine sauvegardée", ""),
	}
	if len(e.garde) > 0 && e.aMesures {
		enfants = append(enfants, espace(8),
			layout.Rigid(v.texte(12, coulAlerte, false, "Écriture bloquée : "+strings.Join(e.garde, " ; "))))
	}
	return carte(gtx, func(gtx C) D { return layout.Flex{Axis: layout.Vertical}.Layout(gtx, enfants...) })
}

func (v *Vue) carteRegularite(gtx C, e etat) D {
	return carte(gtx, func(gtx C) D {
		enfants := []layout.FlexChild{
			layout.Rigid(v.titre("Régularité de marche, bloc 013")),
			layout.Rigid(v.texte(12, coulDiscret, false,
				"Écart de débit injecté par cylindre (mg/coup). Un écart fort donne les mêmes vibrations qu'un ralenti trop bas.")),
			espace(8),
		}
		if len(e.regularite.Valeurs) == 0 {
			enfants = append(enfants, layout.Rigid(v.texte(13, coulDiscret, false, "Pas encore lu.")))
		}
		for _, val := range e.regularite.Valeurs {
			val := val
			enfants = append(enfants, layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							gtx.Constraints.Min.X = gtx.Dp(90)
							return v.texte(13, coulTexte, false, val.Nom)(gtx)
						}),
						layout.Flexed(1, func(gtx C) D { return barreCentree(gtx, val.Valeur/2) }),
						espace(8),
						layout.Rigid(func(gtx C) D {
							gtx.Constraints.Min.X = gtx.Dp(56)
							return v.texte(13, coulTexte, true, fmt.Sprintf("%+.2f", val.Valeur))(gtx)
						}),
					)
				})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, enfants...)
	})
}

// barreCentree dessine une barre partant du centre, vers la droite si f > 0.
func barreCentree(gtx C, f float64) D {
	w, h := gtx.Constraints.Max.X, gtx.Dp(12)
	milieu := w / 2
	paint.FillShape(gtx.Ops, coulGrille, clip.Rect(image.Rect(0, h/2-1, w, h/2+1)).Op())
	f = min(max(f, -1), 1)
	fin := milieu + int(float64(milieu)*f)
	r := image.Rect(min(milieu, fin), 0, max(milieu, fin), h)
	coul := coulAccent
	if f > 0.5 || f < -0.5 {
		coul = coulAlerte
	}
	paint.FillShape(gtx.Ops, coul, clip.Rect(r).Op())
	paint.FillShape(gtx.Ops, coulDiscret, clip.Rect(image.Rect(milieu-1, 0, milieu+1, h)).Op())
	return D{Size: image.Pt(w, h)}
}

func (v *Vue) ongletBlocs(gtx C, e etat) D {
	var boutons []layout.Widget
	for i, b := range kwp.BlocsConnus {
		i, b := i, b
		boutons = append(boutons, func(gtx C) D {
			return v.bouton(gtx, &v.bBlocs[i], fmt.Sprintf("%03d", b.Numero), e.blocChoisi != b.Numero)
		})
	}
	titre := ""
	for _, b := range kwp.BlocsConnus {
		if b.Numero == e.blocChoisi {
			titre = fmt.Sprintf("Bloc %03d · %s", b.Numero, b.Titre)
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return v.ligneBoutons(gtx, boutons...) }),
		espace(12),
		layout.Rigid(func(gtx C) D {
			return carte(gtx, func(gtx C) D {
				enfants := []layout.FlexChild{layout.Rigid(v.titre(titre)), espace(8)}
				if !e.connecte {
					enfants = append(enfants, layout.Rigid(v.texte(13, coulDiscret, false, "Connectez le boîtier pour lire les blocs.")))
				} else if len(e.bloc.Valeurs) == 0 {
					enfants = append(enfants, layout.Rigid(v.texte(13, coulDiscret, false, "Lecture…")))
				}
				for _, val := range e.bloc.Valeurs {
					val := val
					enfants = append(enfants, layout.Rigid(func(gtx C) D {
						return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx C) D {
							return layout.Flex{}.Layout(gtx,
								layout.Flexed(1, v.texte(14, coulTexte, false, val.Nom)),
								layout.Rigid(v.texte(14, coulTexte, true, formate(val))),
							)
						})
					}))
				}
				enfants = append(enfants, espace(8), layout.Rigid(v.texte(12, coulDiscret, false,
					"Rafraîchi en continu. Encodages du simulateur, à confronter à l'EDC16 réel.")))
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, enfants...)
			})
		}),
	)
}

func formate(val kwp.Valeur) string {
	if val.Valeur == float64(int(val.Valeur)) {
		return fmt.Sprintf("%d %s", int(val.Valeur), val.Unite)
	}
	return fmt.Sprintf("%.2f %s", val.Valeur, val.Unite)
}

func (v *Vue) ongletDefauts(gtx C, e etat) D {
	libre := e.connecte && e.occupe == ""
	liste := func(titre string, codes []string) layout.Widget {
		return func(gtx C) D {
			return carte(gtx, func(gtx C) D {
				enfants := []layout.FlexChild{layout.Rigid(v.titre(titre)), espace(8)}
				switch {
				case !e.aDefauts:
					enfants = append(enfants, layout.Rigid(v.texte(13, coulDiscret, false, "Pas encore lus.")))
				case len(codes) == 0:
					enfants = append(enfants, layout.Rigid(v.texte(14, coulBon, false, "Aucun défaut mémorisé.")))
				}
				for _, code := range codes {
					enfants = append(enfants, layout.Rigid(v.texte(16, coulAlerte, true, code)))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, enfants...)
			})
		}
	}
	remarque := "L'effacement remet à zéro les deux mémoires. Lisez et notez les codes avant."
	if e.lectureSeule {
		remarque = "Lecture seule : seuls les défauts OBD peuvent être effacés."
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return v.ligneBoutons(gtx,
				func(gtx C) D { return v.bouton(gtx, &v.bLireDef, "Lire les défauts", libre) },
				func(gtx C) D { return v.bouton(gtx, &v.bEffDef, "Effacer les défauts", libre && e.aDefauts) },
			)
		}),
		espace(8),
		layout.Rigid(v.texte(12, coulDiscret, false, remarque)),
		espace(12),
		layout.Rigid(func(gtx C) D {
			return v.rangee(gtx,
				liste("OBD générique (mode 03)", e.defauts.OBD),
				liste("Constructeur, calculateur moteur", e.defauts.Constructeur),
			)
		}),
	)
}

func (v *Vue) ongletIdentification(gtx C, e etat) D {
	ligne := func(nom, valeur string) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx C) D {
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						gtx.Constraints.Min.X = gtx.Dp(180)
						return v.texte(14, coulDiscret, false, nom)(gtx)
					}),
					layout.Flexed(1, v.texte(14, coulTexte, true, valeur)),
				)
			})
		})
	}
	ou := func(ok bool, s string) string {
		if !ok || s == "" {
			return "—"
		}
		return s
	}
	b := e.boitier
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return carte(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(v.titre("Boîtier et liaison")),
					espace(8),
					ligne("Boîtier", ou(e.connecte, b.Identifiant)),
					ligne("Matériel (STDI)", ou(e.connecte, b.Materiel)),
					ligne("Puce (STI)", ou(e.connecte, b.Puce)),
					ligne("Source", e.source),
					ligne("Protocole (ATDPN)", ou(e.connecte, b.Protocole)),
					ligne("Tension à la prise", ou(e.connecte, fmt.Sprintf("%.1f V", b.TensionV))),
				)
			})
		}),
		espace(12),
		layout.Rigid(func(gtx C) D {
			return carte(gtx, func(gtx C) D {
				id := e.ident
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(v.titre("Calculateur moteur")),
					espace(8),
					ligne("Référence", ou(e.aIdent, id.Reference)),
					ligne("Désignation", ou(e.aIdent, id.Designation)),
					ligne("Logiciel", ou(e.aIdent, id.Logiciel)),
					ligne("Codage", ou(e.aIdent, id.Codage)),
					espace(12),
					layout.Rigid(func(gtx C) D {
						return v.ligneBoutons(gtx, func(gtx C) D {
							return v.bouton(gtx, &v.bIdent, "Lire l'identification", e.connecte && e.occupe == "")
						})
					}),
				)
			})
		}),
	)
}

func (v *Vue) ongletJournal(gtx C, e etat) D {
	libelle := "Démarrer l'enregistrement"
	if e.enregistre {
		libelle = "Arrêter l'enregistrement"
	}
	n := v.c.Releves()
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return carte(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(v.titre("Enregistrement des mesures")),
					layout.Rigid(v.texte(12, coulDiscret, false,
						fmt.Sprintf("%d relevés en mémoire · export CSV dans %s/", n, v.c.d.DossierJournaux))),
					espace(12),
					layout.Rigid(func(gtx C) D {
						return v.ligneBoutons(gtx,
							func(gtx C) D { return v.bouton(gtx, &v.bEnreg, libelle, e.connecte) },
							func(gtx C) D { return v.bouton(gtx, &v.bExport, "Exporter en CSV", n > 0) },
						)
					}),
				)
			})
		}),
		espace(12),
		layout.Rigid(func(gtx C) D {
			return carte(gtx, func(gtx C) D {
				enfants := []layout.FlexChild{layout.Rigid(v.titre("Événements")), espace(8)}
				for i := len(e.journal) - 1; i >= 0 && i >= len(e.journal)-40; i-- {
					enfants = append(enfants, layout.Rigid(v.texte(13, coulTexte, false, e.journal[i])))
				}
				if len(e.journal) == 0 {
					enfants = append(enfants, layout.Rigid(v.texte(13, coulDiscret, false, "Rien pour l'instant.")))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, enfants...)
			})
		}),
	)
}
