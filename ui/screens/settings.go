// This file (settings.go) is the Settings screen: save directory (with a
// picker and profile.Validate), hotkey capture rows (settings_hotkeys.go),
// max snapshots, safety toggles, sound, and the "open folder" buttons.
//
// Every control persists immediately on change -- there is no separate Save
// button ("Every setting below takes effect immediately").
package screens

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/b0nes/sephiria-save-manager/internal/applog"
	"github.com/b0nes/sephiria-save-manager/internal/config"
	"github.com/b0nes/sephiria-save-manager/internal/hotkeys"
	"github.com/b0nes/sephiria-save-manager/internal/notify"
	"github.com/b0nes/sephiria-save-manager/internal/profile"
	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
	"github.com/b0nes/sephiria-save-manager/ui/components"
	"github.com/b0nes/sephiria-save-manager/ui/folderpicker"
	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// SettingsDeps is everything the Settings screen needs from outside.
// OnSaveDirChanged, if non-nil, is called after a browsed save directory
// passes profile.Validate and cfg.SaveDirOverride has been persisted, so
// main.go can propagate the new directory to the Snapshots and Editor
// screens live rather than requiring a restart.
type SettingsDeps struct {
	Config    *config.Config
	HotkeyMgr *hotkeys.Manager
	Notifier  *notify.Notifier

	SaveDir       string
	HotkeyEntries []HotkeyEntry

	OnSaveDirChanged func(newDir string)
}

// Settings is the Settings screen: a ui/shell.Screen implementation. The
// zero value is not usable; construct with NewSettings.
type Settings struct {
	cfg              *config.Config
	hotkeyMgr        *hotkeys.Manager
	notifier         *notify.Notifier
	onSaveDirChanged func(string)

	saveDir          string
	saveDirBrowseBtn widget.Clickable

	hotkeyOrder []hotkeys.Action
	hotkeyRows  map[hotkeys.Action]*hotkeyRow

	maxSnapshotsEditor widget.Editor
	maxSnapshotsFocus  bool

	confirmRestore      widget.Bool
	allowRestoreRunning widget.Bool
	soundEnabled        widget.Bool

	openSnapshotFolderBtn widget.Clickable
	openLogFolderBtn      widget.Clickable

	list widget.List

	modal *settingsModal
}

// NewSettings builds a Settings screen from deps.
func NewSettings(deps SettingsDeps) *Settings {
	s := &Settings{
		cfg:              deps.Config,
		hotkeyMgr:        deps.HotkeyMgr,
		notifier:         deps.Notifier,
		saveDir:          deps.SaveDir,
		onSaveDirChanged: deps.OnSaveDirChanged,
		hotkeyRows:       make(map[hotkeys.Action]*hotkeyRow, len(deps.HotkeyEntries)),
	}
	for _, entry := range deps.HotkeyEntries {
		initial := deps.Config.Hotkeys[entry.CfgKey]
		if initial == "" {
			initial = defaultHotkeyBindingText(entry.CfgKey)
		}
		s.hotkeyRows[entry.Action] = newHotkeyRow(entry, initial)
		s.hotkeyOrder = append(s.hotkeyOrder, entry.Action)
	}

	maxSnapshots := deps.Config.MaxSnapshots
	if maxSnapshots <= 0 {
		maxSnapshots = 50
	}
	s.maxSnapshotsEditor.SingleLine = true
	s.maxSnapshotsEditor.Submit = true
	s.maxSnapshotsEditor.SetText(strconv.Itoa(maxSnapshots))

	s.confirmRestore.Value = deps.Config.ConfirmOnRestore
	s.allowRestoreRunning.Value = deps.Config.AllowRestoreWhileGameRunning
	s.soundEnabled.Value = deps.Config.SoundEnabled

	s.list.Axis = layout.Vertical
	return s
}

// Title implements ui/shell.Screen.
func (s *Settings) Title() string { return "Settings" }

func (s *Settings) saveConfig() {
	if err := s.cfg.Save(); err != nil {
		s.showError("Settings", "Could not save settings: "+err.Error())
	}
}

func (s *Settings) showError(title, body string) {
	s.modal = &settingsModal{title: title, body: body}
}

// --- Save directory ---

func (s *Settings) onBrowseSaveDirClicked() {
	picked, ok := folderpicker.Browse("Select your Sephiria save folder (contains SLOT1.sav, SLOT2.sav, or SLOT3.sav)", s.saveDir)
	if !ok {
		return
	}
	if err := profile.Validate(picked); err != nil {
		s.showError("That doesn't look like a Sephiria save folder",
			fmt.Sprintf("%v\n\nPick the folder that directly contains SLOT1.sav, SLOT2.sav, or SLOT3.sav.", err))
		return
	}
	s.saveDir = picked
	s.cfg.SaveDirOverride = picked
	s.saveConfig()
	s.notifier.Info("Save directory updated", "Now using "+picked)
	if s.onSaveDirChanged != nil {
		s.onSaveDirChanged(picked)
	}
}

// --- Snapshots ---

func (s *Settings) commitMaxSnapshots(text string) {
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 {
		// Reject silently back to the last valid value rather than
		// surfacing an error modal for what is, in practice, a typo
		// mid-edit.
		s.maxSnapshotsEditor.SetText(strconv.Itoa(s.cfg.MaxSnapshots))
		return
	}
	s.cfg.MaxSnapshots = n
	s.saveConfig()
}

// --- Safety / Notifications ---

func (s *Settings) onConfirmRestoreChanged() {
	s.cfg.ConfirmOnRestore = s.confirmRestore.Value
	s.saveConfig()
}

func (s *Settings) onAllowRestoreWhileRunningChanged() {
	s.cfg.AllowRestoreWhileGameRunning = s.allowRestoreRunning.Value
	s.saveConfig()
}

func (s *Settings) onSoundEnabledChanged() {
	s.cfg.SoundEnabled = s.soundEnabled.Value
	s.notifier.SetSoundEnabled(s.soundEnabled.Value)
	s.saveConfig()
}

// --- Folders ---

func (s *Settings) onOpenSnapshotFolderClicked() {
	dir, err := snapshot.DefaultRoot()
	if err != nil {
		s.showError("Open snapshot folder", err.Error())
		return
	}
	openInExplorer(dir)
}

func (s *Settings) onOpenLogFolderClicked() {
	dir, err := applog.DefaultDir()
	if err != nil {
		s.showError("Open log folder", err.Error())
		return
	}
	openInExplorer(dir)
}

// --- Layout ---

// Layout implements ui/shell.Screen.
func (s *Settings) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	s.handleInput(gtx)
	return layout.Stack{}.Layout(gtx,
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return s.layoutBody(gtx, th)
		}),
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			if s.modal == nil {
				return layout.Dimensions{}
			}
			return s.layoutModal(gtx, th)
		}),
	)
}

func (s *Settings) handleInput(gtx layout.Context) {
	if s.saveDirBrowseBtn.Clicked(gtx) {
		s.onBrowseSaveDirClicked()
	}
	for _, action := range s.hotkeyOrder {
		row := s.hotkeyRows[action]
		if row.changeBtn.Clicked(gtx) {
			s.armHotkeyCapture(gtx, row)
		}
		s.pollHotkeyCapture(gtx, row)
	}
	commitOnBlurOrSubmit(gtx, &s.maxSnapshotsEditor, &s.maxSnapshotsFocus, s.commitMaxSnapshots)
	if s.confirmRestore.Update(gtx) {
		s.onConfirmRestoreChanged()
	}
	if s.allowRestoreRunning.Update(gtx) {
		s.onAllowRestoreWhileRunningChanged()
	}
	if s.soundEnabled.Update(gtx) {
		s.onSoundEnabledChanged()
	}
	if s.openSnapshotFolderBtn.Clicked(gtx) {
		s.onOpenSnapshotFolderClicked()
	}
	if s.openLogFolderBtn.Clicked(gtx) {
		s.onOpenLogFolderClicked()
	}
	s.handleModalInput(gtx)
}

func (s *Settings) layoutBody(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	sections := []func(layout.Context, *theme.Theme) layout.Dimensions{
		s.layoutSaveDirCard,
		s.layoutHotkeysCard,
		s.layoutSnapshotsCard,
		s.layoutSafetyCard,
		s.layoutNotificationsCard,
		s.layoutFoldersCard,
	}
	return material.List(th.Material, &s.list).Layout(gtx, len(sections), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Bottom: theme.CardGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return sections[i](gtx, th)
		})
	})
}

func cardHeading(th *theme.Theme, text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		lbl := material.Label(th.Material, th.Tokens.Heading.Size, text)
		lbl.Font.Weight = th.Tokens.Heading.Weight
		lbl.Font.Typeface = th.Tokens.Heading.Typeface
		lbl.Color = th.Tokens.Ink
		return lbl.Layout(gtx)
	}
}

func (s *Settings) layoutSaveDirCard(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	return components.Card(gtx, th, 0, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(cardHeading(th, "Save directory")),
			layout.Rigid(layout.Spacer{Height: theme.Space12}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						lbl := material.Label(th.Material, th.Tokens.Body.Size, s.saveDir)
						lbl.Color = th.Tokens.Ink
						return lbl.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return components.Button(gtx, th, &s.saveDirBrowseBtn, components.Secondary, "Browse...", true)
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Height: theme.Space8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Label(th.Material, th.Tokens.Caption.Size,
					"The folder that directly contains SLOT1.sav, SLOT2.sav, or SLOT3.sav (usually Documents\\Saved Games\\Sephiria).")
				lbl.Color = th.Tokens.InkFaint
				return lbl.Layout(gtx)
			}),
		)
	})
}

func (s *Settings) layoutHotkeysCard(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	return components.Card(gtx, th, 0, func(gtx layout.Context) layout.Dimensions {
		var rows []layout.FlexChild
		rows = append(rows, layout.Rigid(cardHeading(th, "Hotkeys")))
		for _, action := range s.hotkeyOrder {
			row := s.hotkeyRows[action]
			rows = append(rows,
				layout.Rigid(layout.Spacer{Height: theme.Space12}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.layoutHotkeyRow(gtx, th, row) }),
			)
		}
		rows = append(rows,
			layout.Rigid(layout.Spacer{Height: theme.Space12}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Label(th.Material, th.Tokens.Caption.Size,
					"Click Change..., then press the new key combination. Press Esc to cancel a capture in progress.")
				lbl.Color = th.Tokens.InkFaint
				return lbl.Layout(gtx)
			}),
		)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (s *Settings) layoutHotkeyRow(gtx layout.Context, th *theme.Theme, row *hotkeyRow) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(140)
			lbl := material.Label(th.Material, th.Tokens.Body.Size, row.entry.Label)
			lbl.Color = th.Tokens.Ink
			return lbl.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return layoutKeyCaptureBox(gtx, th, row) }),
		layout.Rigid(layout.Spacer{Width: theme.Space8}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return components.Button(gtx, th, &row.changeBtn, components.Secondary, "Change...", true)
		}),
	)
}

func (s *Settings) layoutSnapshotsCard(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	return components.Card(gtx, th, 0, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(cardHeading(th, "Snapshots")),
			layout.Rigid(layout.Spacer{Height: theme.Space12}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return components.Field(gtx, th, "Max snapshots per profile", "", func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = gtx.Dp(120)
					return boxedTextFieldNoLabel(gtx, th, &s.maxSnapshotsEditor)
				})
			}),
			layout.Rigid(layout.Spacer{Height: theme.Space8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Label(th.Material, th.Tokens.Caption.Size,
					"Pinned snapshots and pre-restore snapshots are never pruned, even beyond this limit.")
				lbl.Color = th.Tokens.InkFaint
				return lbl.Layout(gtx)
			}),
		)
	})
}

func (s *Settings) layoutSafetyCard(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	return components.Card(gtx, th, 0, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(cardHeading(th, "Safety")),
			layout.Rigid(layout.Spacer{Height: theme.Space12}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return material.CheckBox(th.Material, &s.confirmRestore, "Confirm before restoring").Layout(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: theme.Space8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return material.CheckBox(th.Material, &s.allowRestoreRunning, "Allow restore while the game is running").Layout(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: theme.Space8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return components.Banner(gtx, th, components.BannerWarning,
					"Warning: a restore while Sephiria is running will be overwritten by the game's next autosave. Leave this off unless you know what you're doing - close the game first instead.",
					nil)
			}),
		)
	})
}

func (s *Settings) layoutNotificationsCard(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	return components.Card(gtx, th, 0, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(cardHeading(th, "Notifications")),
			layout.Rigid(layout.Spacer{Height: theme.Space12}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return material.CheckBox(th.Material, &s.soundEnabled, "Play a sound on snapshot, restore, and error").Layout(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: theme.Space8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Label(th.Material, th.Tokens.Caption.Size,
					"Exclusive fullscreen games suppress Windows balloon notifications entirely, so the sound cue is the only channel you can rely on while actually playing. Keep this on.")
				lbl.Color = th.Tokens.InkFaint
				return lbl.Layout(gtx)
			}),
		)
	})
}

func (s *Settings) layoutFoldersCard(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	return components.Card(gtx, th, 0, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(cardHeading(th, "Folders")),
			layout.Rigid(layout.Spacer{Height: theme.Space12}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return components.Button(gtx, th, &s.openSnapshotFolderBtn, components.Secondary, "Open snapshot folder", true)
					}),
					layout.Rigid(layout.Spacer{Width: theme.Space8}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return components.Button(gtx, th, &s.openLogFolderBtn, components.Secondary, "Open log folder", true)
					}),
				)
			}),
		)
	})
}

// openInExplorer opens dir in Windows Explorer, creating it first
// (best-effort) so there's something to open even before this app has
// taken a single snapshot or written a single log line yet. Mirrors
// ui/screens/actions.go's onRevealClicked: explorer.exe launched off the
// UI thread, since Start (unlike Run) doesn't block waiting for it to
// exit, but there's no reason to risk it on the UI thread regardless.
func openInExplorer(dir string) {
	_ = os.MkdirAll(dir, 0o755)
	go func() {
		_ = exec.Command("explorer.exe", filepath.Clean(dir)).Start()
	}()
}

// --- modal (a plain single-button error dialog; Settings needs nothing
// fancier than that) ---

type settingsModal struct {
	title   string
	body    string
	btn     widget.Clickable
	blocker widget.Clickable
}

func (s *Settings) handleModalInput(gtx layout.Context) {
	if s.modal == nil {
		return
	}
	if s.modal.btn.Clicked(gtx) {
		s.modal = nil
	}
}

func (s *Settings) layoutModal(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	m := s.modal
	return components.Modal(gtx, th, &m.blocker, m.title, modalBodyLabel(th, m.body), []components.ModalButton{
		{Label: "OK", Button: &m.btn, Kind: components.DangerFill, Enabled: true},
	})
}
