package gui

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// graphe dessine le régime (bleu) et la consigne de ralenti (orange) sur la
// dernière minute, avec une graduation tous les 50 tr/min.
func (v *Vue) graphe(gtx C, e etat, hauteurDp unit.Dp) D {
	larg, haut := gtx.Constraints.Max.X, gtx.Dp(hauteurDp)
	marge := gtx.Dp(44) // place des graduations à gauche
	zone := image.Rect(marge, gtx.Dp(6), larg, haut-gtx.Dp(18))
	if len(e.historique) < 2 {
		layout.Center.Layout(gtx, v.texte(13, coulDiscret, false, "En attente de mesures…"))
		return D{Size: image.Pt(larg, haut)}
	}

	// Échelle verticale : englobe régime et consigne, au moins 100 tr/min.
	bas, hautV := math.Inf(1), math.Inf(-1)
	for _, p := range e.historique {
		bas, hautV = math.Min(bas, float64(p.regime)), math.Max(hautV, float64(p.regime))
		if p.consigne > 0 {
			bas, hautV = math.Min(bas, float64(p.consigne)), math.Max(hautV, float64(p.consigne))
		}
	}
	bas = math.Floor((bas-20)/50) * 50
	hautV = math.Ceil((hautV+20)/50) * 50
	if hautV-bas < 100 {
		hautV = bas + 100
	}
	fin := e.historique[len(e.historique)-1].instant
	x := func(i int) float32 {
		age := fin.Sub(e.historique[i].instant).Seconds()
		return float32(zone.Max.X) - float32(age/dureeHistorique.Seconds())*float32(zone.Dx())
	}
	y := func(tr float64) float32 {
		return float32(zone.Max.Y) - float32((tr-bas)/(hautV-bas))*float32(zone.Dy())
	}

	// Graduations.
	for tr := bas; tr <= hautV; tr += 50 {
		yy := int(y(tr))
		paint.FillShape(gtx.Ops, coulGrille, clip.Rect(image.Rect(zone.Min.X, yy, zone.Max.X, yy+1)).Op())
		pile := op.Offset(image.Pt(0, yy-gtx.Dp(8))).Push(gtx.Ops)
		v.texte(11, coulDiscret, false, fmt.Sprintf("%.0f", tr))(gtx)
		pile.Pop()
	}
	pile := op.Offset(image.Pt(zone.Min.X, zone.Max.Y+gtx.Dp(2))).Push(gtx.Ops)
	v.texte(11, coulDiscret, false, "−60 s")(gtx)
	pile.Pop()

	trace := func(valeur func(point) (float64, bool), coul color.NRGBA, epaisseur unit.Dp) {
		var chemin clip.Path
		chemin.Begin(gtx.Ops)
		commence := false
		for i, p := range e.historique {
			val, ok := valeur(p)
			if !ok {
				commence = false
				continue
			}
			pt := f32.Pt(x(i), y(val))
			if commence {
				chemin.LineTo(pt)
			} else {
				chemin.MoveTo(pt)
				commence = true
			}
		}
		paint.FillShape(gtx.Ops, coul, clip.Stroke{Path: chemin.End(), Width: float32(gtx.Dp(epaisseur))}.Op())
	}
	trace(func(p point) (float64, bool) { return float64(p.consigne), p.consigne > 0 }, coulConsigne, 2)
	trace(func(p point) (float64, bool) { return float64(p.regime), true }, coulAccent, 2)
	return D{Size: image.Pt(larg, haut)}
}
