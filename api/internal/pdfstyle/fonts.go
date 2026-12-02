package pdfstyle

import (
	"os"
	"sync"

	"codeberg.org/go-pdf/fpdf"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/goregular"
)

// FontFamily ist die einheitliche Dokumentenschriftart für alle Manduo-PDFs.
const FontFamily = "Arial"

type fontSet struct {
	regular    []byte
	bold       []byte
	italic     []byte
	boldItalic []byte
}

var (
	cachedFontsOnce sync.Once
	cachedFonts     fontSet
)

func loadFirstExisting(paths []string, fallback []byte) []byte {
	for _, path := range paths {
		if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
			return data
		}
	}
	return fallback
}

func documentFonts() fontSet {
	cachedFontsOnce.Do(func() {
		cachedFonts = fontSet{
			regular: loadFirstExisting([]string{
				"/System/Library/Fonts/Supplemental/Arial.ttf",
				"/Library/Fonts/Arial.ttf",
				"/usr/share/fonts/truetype/msttcorefonts/Arial.ttf",
				"/usr/share/fonts/truetype/msttcorefonts/arial.ttf",
				"/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf",
				"/usr/share/fonts/truetype/liberation2/LiberationSans-Regular.ttf",
				"/usr/share/fonts/truetype/arimo/Arimo-Regular.ttf",
			}, goregular.TTF),
			bold: loadFirstExisting([]string{
				"/System/Library/Fonts/Supplemental/Arial Bold.ttf",
				"/Library/Fonts/Arial Bold.ttf",
				"/usr/share/fonts/truetype/msttcorefonts/Arial_Bold.ttf",
				"/usr/share/fonts/truetype/msttcorefonts/arialbd.ttf",
				"/usr/share/fonts/truetype/liberation/LiberationSans-Bold.ttf",
				"/usr/share/fonts/truetype/liberation2/LiberationSans-Bold.ttf",
				"/usr/share/fonts/truetype/arimo/Arimo-Bold.ttf",
			}, gobold.TTF),
			italic: loadFirstExisting([]string{
				"/System/Library/Fonts/Supplemental/Arial Italic.ttf",
				"/Library/Fonts/Arial Italic.ttf",
				"/usr/share/fonts/truetype/msttcorefonts/Arial_Italic.ttf",
				"/usr/share/fonts/truetype/msttcorefonts/ariali.ttf",
				"/usr/share/fonts/truetype/liberation/LiberationSans-Italic.ttf",
				"/usr/share/fonts/truetype/liberation2/LiberationSans-Italic.ttf",
				"/usr/share/fonts/truetype/arimo/Arimo-Italic.ttf",
			}, goitalic.TTF),
			boldItalic: loadFirstExisting([]string{
				"/System/Library/Fonts/Supplemental/Arial Bold Italic.ttf",
				"/Library/Fonts/Arial Bold Italic.ttf",
				"/usr/share/fonts/truetype/msttcorefonts/Arial_Bold_Italic.ttf",
				"/usr/share/fonts/truetype/msttcorefonts/arialbi.ttf",
				"/usr/share/fonts/truetype/liberation/LiberationSans-BoldItalic.ttf",
				"/usr/share/fonts/truetype/liberation2/LiberationSans-BoldItalic.ttf",
				"/usr/share/fonts/truetype/arimo/Arimo-BoldItalic.ttf",
			}, gobolditalic.TTF),
		}
	})
	return cachedFonts
}

// RegisterDocumentFonts registriert Arial (Regular, Bold, Italic, BoldItalic) als UTF-8-TrueType-Schrift
// für fpdf (inkl. Umlaute, €-Zeichen und PDF/A-3-Einbettung).
func RegisterDocumentFonts(p *fpdf.Fpdf) {
	f := documentFonts()
	p.AddUTF8FontFromBytes(FontFamily, "", f.regular)
	p.AddUTF8FontFromBytes(FontFamily, "B", f.bold)
	p.AddUTF8FontFromBytes(FontFamily, "I", f.italic)
	p.AddUTF8FontFromBytes(FontFamily, "BI", f.boldItalic)
}
