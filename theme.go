// Copyright (C) by Ubaldo Porcheddu <ubaldo@eja.it>

package tai

import "github.com/gdamore/tcell/v2"

type segment struct {
	text  string
	style tcell.Style
}

type theme struct {
	plain          tcell.Style
	userLabel      tcell.Style
	assistantLabel tcell.Style
	system         tcell.Style
	errorText      tcell.Style
	headings       [4]tcell.Style
	boldFg         tcell.Color
	italicFg       tcell.Color
	strike         tcell.Style
	inlineCode     tcell.Style
	codeText       tcell.Style
	codeBorder     tcell.Style
	codeLang       tcell.Style
	bullet         tcell.Style
	quoteBar       tcell.Style
	quoteText      tcell.Style
	rule           tcell.Style
	link           tcell.Style
	linkURL        tcell.Style
	tableBorder    tcell.Style
	tableHeader    tcell.Style
	prompt         tcell.Style
	statusBar      tcell.Style
	statusBusy     tcell.Style
	menuBorder     tcell.Style
	menuTitle      tcell.Style
	menuItem       tcell.Style
	menuSelected   tcell.Style
	menuHint       tcell.Style
	menuError      tcell.Style
}

func makeTheme() theme {
	def := tcell.StyleDefault
	return theme{
		plain:          def,
		userLabel:      def.Bold(true).Foreground(tcell.ColorNavy),
		assistantLabel: def.Bold(true).Foreground(tcell.ColorGreen),
		system:         def.Dim(true).Italic(true),
		errorText:      def.Bold(true).Foreground(tcell.ColorMaroon),
		headings: [4]tcell.Style{
			def.Bold(true).Underline(true).Foreground(tcell.ColorPurple),
			def.Bold(true).Foreground(tcell.ColorPurple),
			def.Bold(true).Foreground(tcell.ColorTeal),
			def.Bold(true).Foreground(tcell.ColorNavy),
		},
		boldFg:       tcell.ColorOlive,
		italicFg:     tcell.ColorTeal,
		strike:       def.StrikeThrough(true).Dim(true),
		inlineCode:   def.Foreground(tcell.ColorBlack).Background(tcell.ColorSilver),
		codeText:     def.Foreground(tcell.ColorSilver).Background(tcell.ColorBlack),
		codeBorder:   def.Dim(true).Foreground(tcell.ColorSilver).Background(tcell.ColorBlack),
		codeLang:     def.Bold(true).Foreground(tcell.ColorTeal).Background(tcell.ColorBlack),
		bullet:       def.Bold(true).Foreground(tcell.ColorTeal),
		quoteBar:     def.Foreground(tcell.ColorNavy),
		quoteText:    def.Italic(true).Dim(true),
		rule:         def.Dim(true),
		link:         def.Underline(true).Foreground(tcell.ColorNavy),
		linkURL:      def.Dim(true),
		tableBorder:  def.Dim(true),
		tableHeader:  def.Bold(true).Foreground(tcell.ColorOlive),
		prompt:       def.Bold(true).Foreground(tcell.ColorGreen),
		statusBar:    def.Reverse(true),
		statusBusy:   def.Reverse(true),
		menuBorder:   def.Foreground(tcell.ColorSilver).Background(tcell.ColorBlack),
		menuTitle:    def.Bold(true).Foreground(tcell.ColorSilver).Background(tcell.ColorBlack),
		menuItem:     def.Foreground(tcell.ColorSilver).Background(tcell.ColorBlack),
		menuSelected: def.Bold(true).Foreground(tcell.ColorBlack).Background(tcell.ColorSilver),
		menuHint:     def.Dim(true).Foreground(tcell.ColorSilver).Background(tcell.ColorBlack),
		menuError:    def.Bold(true).Foreground(tcell.ColorMaroon).Background(tcell.ColorBlack),
	}
}
