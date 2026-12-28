package main

import (
	"errors"

	"github.com/metalgrid/weld/ui"
)

const nodeHalfHeight = 13

func (c canvas) flow(size ui.Size) error {
	if err := errors.Join(
		c.label("02  /  WORKFLOW", point(18, 14), 11, teal, mono, leftAlign),
		c.label("Buoy to bulletin", point(18, 32), 23, ink, title, leftAlign),
	); err != nil {
		return err
	}

	firstY, lastY := float32(68), size.Height-23
	if size.Height >= 238 {
		firstY, lastY = 116, size.Height-38
		if err := c.label("Only valid readings reach the bulletin.", point(18, 65), 13, muted, title, leftAlign); err != nil {
			return err
		}
	}
	midY := (firstY + lastY) / 2
	inner := size.Width - 36
	mainX, retryX := 18+inner*0.29, 18+inner*0.78
	const halfGate, halfGateWidth = 14, 45

	standard := ui.Stroke{Color: muted, Width: 1.5, Cap: ui.CapRound, Join: ui.JoinRound}
	retry := ui.Stroke{Color: amber, Width: 1.5, Cap: ui.CapRound, Join: ui.JoinRound}
	gateTip, publishTip := point(mainX, midY-halfGate-2), point(mainX, lastY-nodeHalfHeight-2)
	retryTip := point(retryX, lastY-nodeHalfHeight-2)
	var branch ui.Path
	branchStart := point(mainX+halfGateWidth, midY)
	branch.MoveTo(branchStart)
	branch.CubicTo(point(retryX, midY), point(retryX, midY), retryTip)
	if err := errors.Join(
		c.DrawLine(point(mainX, firstY+nodeHalfHeight), gateTip, standard), c.arrowhead(gateTip, standard),
		c.DrawLine(point(mainX, midY+halfGate), publishTip, standard), c.arrowhead(publishTip, standard),
		c.DrawPath(&branch, retry), c.arrowhead(retryTip, retry),
	); err != nil {
		return err
	}

	var gate ui.Path
	gate.MoveTo(point(mainX, midY-halfGate))
	gate.LineTo(branchStart)
	gate.LineTo(point(mainX, midY+halfGate))
	gate.LineTo(point(mainX-halfGateWidth, midY))
	gate.Close()
	if err := errors.Join(
		c.FillPath(&gate, ui.Fill{Color: background, Rule: ui.FillNonZero}),
		c.DrawPath(&gate, ui.Stroke{Color: muted, Width: 1, Cap: ui.CapButt, Join: ui.JoinBevel}),
		c.label("Valid?", point(mainX, midY-8), 13, ink, title, centerAlign),
		c.node(point(mainX, firstY), min(126, inner*0.43), "Read buoy", background, ink),
		c.node(point(mainX, lastY), min(126, inner*0.43), "Publish", seaGlass, teal),
		c.node(point(retryX, lastY), min(106, inner*0.38), "Resample", sand, amber),
	); err != nil {
		return err
	}
	return errors.Join(
		c.label("YES", point(mainX+11, (midY+lastY)/2-7), 11, muted, mono, leftAlign),
		c.label("NO", point((branchStart.X+retryX)/2, midY-17), 11, amber, mono, centerAlign),
	)
}

func (c canvas) arrowhead(tip ui.Point, stroke ui.Stroke) error {
	return c.DrawPolyline([]ui.Point{point(tip.X-3.5, tip.Y-5), tip, point(tip.X+3.5, tip.Y-5)}, stroke)
}

func (c canvas) node(center ui.Point, width float32, text string, fill, textColor ui.Color) error {
	left, right := center.X-width/2, center.X+width/2
	top, bottom := center.Y-nodeHalfHeight, center.Y+nodeHalfHeight
	const r = 8
	var outline ui.Path
	outline.MoveTo(point(left+r, top))
	outline.LineTo(point(right-r, top))
	outline.QuadTo(point(right, top), point(right, top+r))
	outline.LineTo(point(right, bottom-r))
	outline.QuadTo(point(right, bottom), point(right-r, bottom))
	outline.LineTo(point(left+r, bottom))
	outline.QuadTo(point(left, bottom), point(left, bottom-r))
	outline.LineTo(point(left, top+r))
	outline.QuadTo(point(left, top), point(left+r, top))
	outline.Close()
	return errors.Join(
		c.FillPath(&outline, ui.Fill{Color: fill, Rule: ui.FillNonZero}),
		c.label(text, point(center.X, center.Y-8), 13, textColor, title, centerAlign),
	)
}
