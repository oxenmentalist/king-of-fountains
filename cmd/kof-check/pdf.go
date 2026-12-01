package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/oxenmentalist/king-of-fountains/internal/native"
)

// checkPDF exercises the actual WebKit-to-CoreGraphics export, rather than
// inferring PDF correctness from the HTML used to request it.
func (s *suite) checkPDF() {
	source := "Title: A Finished Draft\nAuthor: A. Writer\n\n# PRIVATE OUTLINE\n= PRIVATE SYNOPSIS\n[[PRIVATE NOTE]]\n/* PRIVATE BONEYARD */\n\nINT. FOUNTAIN - DAY #12#\n\nCafé, 日本語, and water. **Bold**, *italic*, and _underlined_.\n\nMARA\n(unfinished thought\nA final beginning.\n\n===\n\nEXT. GARDEN - NIGHT\n\nMARA\n" + strings.Repeat("The water carries our words through the garden. ", 140) + "\n\nELI ^\n" + strings.Repeat("I can hear every word beside the fountain. ", 140) + "\n\n!THE END OF THE FINISHED DRAFT.\n"
	geometry := s.load("PDF export fixture", source)
	s.evaluate(`KOF.command('theme','dark'); KOF.command('zoom-in'); KOF.command('issues'); KOF.command('find'); document.getElementById('find-query').value='water'; document.getElementById('find-query').dispatchEvent(new Event('input')); true`)
	before := s.inspect()
	dir, err := os.MkdirTemp("", "kof-pdf-check-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "Finished draft – café.pdf")
	if output := os.Getenv("KOF_CHECK_PDF_OUTPUT"); output != "" {
		path, err = filepath.Abs(output)
		if err != nil {
			panic(err)
		}
	}
	export := func(destination string) native.Event {
		s.token++
		native.ExportPDF(1, s.token, destination)
		return s.wait("pdf", 1, s.token)
	}
	result := export(path)
	s.check("PDF export completes", result.Value == path, result.Value)
	if result.Value != path {
		return
	}
	s.token++
	native.InspectPDF(s.token, path)
	result = s.wait("pdf-inspected", 0, s.token)
	var pdf struct {
		Pages           int         `json:"pages"`
		Sizes           [][]float64 `json:"sizes"`
		Texts           []string    `json:"texts"`
		NormalizedTexts []string    `json:"normalizedTexts"`
		Error           string      `json:"error"`
	}
	if err := json.Unmarshal([]byte(result.Value), &pdf); err != nil {
		panic(err)
	}
	s.check("PDF preserves title and screenplay page count", pdf.Error == "" && pdf.Pages == int(number(geometry["pages"])) && pdf.Pages > 3, map[string]any{"expected": geometry["pages"], "actual": pdf.Pages, "error": pdf.Error})
	letter := len(pdf.Sizes) == pdf.Pages
	for _, size := range pdf.Sizes {
		letter = letter && len(size) == 2 && size[0] == 612 && size[1] == 792
	}
	s.check("every PDF page is US Letter", letter, pdf.Sizes)
	text := strings.Join(pdf.Texts, "\n")
	// macOS glyph fallback may map a CJK glyph to its compatibility radical
	// (for example U+2F47 instead of U+65E5). Preserve raw evidence above and
	// compare the equivalent characters after Unicode compatibility normalization.
	normalizedText := strings.Join(pdf.NormalizedTexts, "\n")
	s.check("PDF text remains extractable with Unicode normalization", strings.Contains(normalizedText, "Café") && strings.Contains(normalizedText, "日本語") && strings.Contains(normalizedText, "Bold") && strings.Contains(normalizedText, "italic") && strings.Contains(normalizedText, "underlined"), nil)
	s.check("PDF preserves first and final page order", len(pdf.Texts) > 0 && strings.Contains(strings.ToUpper(pdf.Texts[0]), "A FINISHED DRAFT") && strings.Contains(pdf.Texts[len(pdf.Texts)-1], "THE END OF THE FINISHED DRAFT."), nil)
	flat := strings.Join(strings.Fields(text), " ")
	s.check("PDF retains both long dialogue columns completely", strings.Count(flat, "carries") == 140 && strings.Count(flat, "beside") == 140, nil)
	s.check("PDF excludes source-only material and UI", !strings.Contains(text, "PRIVATE") && !strings.Contains(text, "Copy location") && !strings.Contains(text, "Find in screenplay") && !strings.Contains(text, "Show source inspector"), nil)
	after := s.inspect()
	s.check("PDF export preserves reader theme, zoom, and pagination", before["pages"] == after["pages"] && before["textHash"] == after["textHash"] && before["zoom"] == after["zoom"] && s.evaluate(`document.documentElement.dataset.theme === 'dark' && !document.getElementById('inspector').hidden && !document.getElementById('findbar').hidden && !!document.querySelector('#pages .find-match')`) == true, nil)

	result = export("/tmp/native-check.fountain")
	s.check("PDF export cannot replace the screenplay source", strings.Contains(result.Value, "cannot be replaced"), result.Value)
	result = export(filepath.Join(dir, "missing-directory", "draft.pdf"))
	s.check("PDF save failures are reported", result.Value != filepath.Join(dir, "missing-directory", "draft.pdf"), result.Value)
	s.revision++
	native.Begin(1, s.revision)
	result = export(filepath.Join(dir, "pending.pdf"))
	_, statErr := os.Stat(filepath.Join(dir, "pending.pdf"))
	s.check("PDF export waits for a complete current revision", strings.Contains(result.Value, "finish updating") && os.IsNotExist(statErr), result.Value)
	native.Unchanged(1, s.revision)
	result = export(filepath.Join(dir, "unchanged.pdf"))
	s.check("PDF remains available after unchanged reload", result.Value == filepath.Join(dir, "unchanged.pdf"), result.Value)
	s.evaluate(`KOF.command('theme','system'); KOF.command('zoom-fit'); document.getElementById('find-query').value=''; document.getElementById('find-query').dispatchEvent(new Event('input')); document.getElementById('find-close').click(); document.getElementById('inspector-close').click(); true`)
}
