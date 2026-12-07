package gui

import (
	"image"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// listeDeroulante est une liste déroulante : un bouton qui montre le choix
// courant et, une fois ouvert, la liste des options par-dessus la fenêtre.
// Gio n'en fournit pas ; celle-ci se dessine avec op.Defer pour passer
// au-dessus du contenu, y compris pour les clics.
type listeDeroulante struct {
	tete    widget.Clickable
	options []widget.Clickable
	ouverte bool
	choisi  int
	aChoisi bool
}

// Choisi renvoie l'option cliquée depuis la dernière image, s'il y en a une.
func (l *listeDeroulante) Choisi(gtx C) (int, bool) {
	if l.tete.Clicked(gtx) {
		l.ouverte = !l.ouverte
	}
	for i := range l.options {
		if l.options[i].Clicked(gtx) {
			l.ouverte = false
			l.choisi, l.aChoisi = i, true
		}
	}
	if l.aChoisi {
		l.aChoisi = false
		return l.choisi, true
	}
	return 0, false
}

// Layout dessine la liste ; actif faux la grise et la referme.
func (l *listeDeroulante) Layout(gtx C, v *Vue, noms []string, courant int, actif bool) D {
	if len(l.options) != len(noms) {
		l.options = make([]widget.Clickable, len(noms))
	}
	if !actif {
		l.ouverte = false
		gtx = gtx.Disabled()
	}
	libelle := "choisir…"
	if courant >= 0 && courant < len(noms) {
		libelle = noms[courant]
	}
	largeur := gtx.Dp(260)

	dims := material.Clickable(gtx, &l.tete, func(gtx C) D {
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = largeur, largeur
		return cadre(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					lbl := material.Label(v.th, 13, libelle)
					lbl.MaxLines = 1
					if !actif {
						lbl.Color = coulDiscret
					}
					return lbl.Layout(gtx)
				}),
				espace(8),
				layout.Rigid(func(gtx C) D { return triangle(gtx, l.ouverte) }),
			)
		})
	})
	if !l.ouverte {
		return dims
	}

	// La liste, sous le bouton, dessinée en dernier.
	macro := op.Record(gtx.Ops)
	pile := op.Offset(image.Pt(0, dims.Size.Y+gtx.Dp(4))).Push(gtx.Ops)
	gtx.Constraints = layout.Exact(image.Pt(largeur, gtx.Constraints.Max.Y))
	gtx.Constraints.Min.Y = 0
	cadre(gtx, func(gtx C) D {
		var enfants []layout.FlexChild
		for i, nom := range noms {
			enfants = append(enfants, layout.Rigid(func(gtx C) D {
				return material.Clickable(gtx, &l.options[i], func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					coul, gras := coulTexte, false
					if i == courant {
						coul, gras = coulAccent, true
					}
					return layout.Inset{Top: 6, Bottom: 6, Left: 4, Right: 4}.Layout(gtx, v.texte(13, coul, gras, nom))
				})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, enfants...)
	})
	pile.Pop()
	op.Defer(gtx.Ops, macro.Stop())
	return dims
}

// cadre dessine w sur un fond arrondi bordé de gris.
func cadre(gtx C, w layout.Widget) D {
	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 6, Bottom: 6, Left: 10, Right: 10}.Layout(gtx, w)
	appel := macro.Stop()
	r := image.Rectangle{Max: dims.Size}
	rayon := gtx.Dp(6)
	paint.FillShape(gtx.Ops, coulGrille, clip.UniformRRect(r, rayon).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, coulCarte, clip.UniformRRect(r.Inset(1), rayon-1).Op(gtx.Ops))
	appel.Add(gtx.Ops)
	return dims
}

// triangle dessine la flèche de la liste, vers le bas (ou le haut si ouverte).
func triangle(gtx C, haut bool) D {
	t := float32(gtx.Dp(unit.Dp(10)))
	var p clip.Path
	p.Begin(gtx.Ops)
	if haut {
		p.MoveTo(f32.Pt(0, t*0.75))
		p.LineTo(f32.Pt(t, t*0.75))
		p.LineTo(f32.Pt(t/2, t*0.25))
	} else {
		p.MoveTo(f32.Pt(0, t*0.25))
		p.LineTo(f32.Pt(t, t*0.25))
		p.LineTo(f32.Pt(t/2, t*0.75))
	}
	p.Close()
	paint.FillShape(gtx.Ops, coulDiscret, clip.Outline{Path: p.End()}.Op())
	return D{Size: image.Pt(int(t), int(t))}
}
