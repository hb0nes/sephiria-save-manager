package shell

import (
	"gioui.org/layout"
	"gioui.org/widget/material"

	"github.com/b0nes/sephiria-save-manager/ui/components"
	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// Placeholder is a minimal Screen: a title and a Card holding a single line
// of body copy. The New*Placeholder constructors below give tests a
// lightweight stand-in for the real Snapshots/Editor/Settings screens when
// a test only needs a working Screen, not the real one's behaviour.
type Placeholder struct {
	title string
	body  string
}

// NewSnapshotsPlaceholder stands in for the real Snapshots screen.
func NewSnapshotsPlaceholder() *Placeholder {
	return &Placeholder{
		title: "Snapshots",
		body:  "Snapshots screen placeholder.",
	}
}

// NewEditorPlaceholder stands in for the real Editor screen.
func NewEditorPlaceholder() *Placeholder {
	return &Placeholder{
		title: "Editor",
		body:  "Editor screen placeholder.",
	}
}

// NewSettingsPlaceholder stands in for the real Settings screen.
func NewSettingsPlaceholder() *Placeholder {
	return &Placeholder{
		title: "Settings",
		body:  "Settings screen placeholder.",
	}
}

// Title implements Screen.
func (p *Placeholder) Title() string {
	return p.title
}

// Layout implements Screen.
func (p *Placeholder) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	return components.Card(gtx, th, 0, func(gtx layout.Context) layout.Dimensions {
		lbl := material.Label(th.Material, th.Tokens.Body.Size, p.body)
		lbl.Font.Weight = th.Tokens.Body.Weight
		lbl.Color = th.Tokens.InkSoft
		return lbl.Layout(gtx)
	})
}
