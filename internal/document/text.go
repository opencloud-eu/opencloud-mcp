// Package document turns a file into the text a model reads and finds its sections by heading.
package document

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
)

var (
	// ErrNotText is a file that is neither text nor a PDF.
	ErrNotText = errors.New("not text")
	// ErrNotPDF is a PDF the reader cannot open.
	ErrNotPDF = errors.New("not a readable PDF")
	// ErrNoText is a PDF without a text layer.
	ErrNoText = errors.New("a PDF without text")
	// ErrTooLarge is a PDF with a page that inflates past what a document holds.
	ErrTooLarge = errors.New("a page too large to read")
)

const (
	// a PDF may declare any page count; past this many pages the rest is not read
	maxPages = 300
	// a page's content inflated past this is a bomb, not a document
	maxPageBytes = 8 << 20
	// reading stops once this much text is in hand
	maxChars = 1 << 20
	// the reader looks each code up in its font's ToUnicode entry by entry, about 2 ns each;
	// past this many the rest is not read
	maxLookups = 4 << 30
	// reading a byte of a ToUnicode takes about as long as this many lookups
	lookupsPerByte = 64
)

// Text is the text of a file: text as written, the text layer of a PDF.
func Text(name string, data []byte) (string, error) {
	if strings.EqualFold(path.Ext(name), ".pdf") || bytes.HasPrefix(data, []byte("%PDF-")) {
		return pdfText(data)
	}

	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", ErrNotText
	}

	return strings.TrimSpace(string(data)), nil
}

// pdfText reads a PDF's text layer page by page; the reader panics on some broken files, which
// count as unreadable.
func pdfText(data []byte) (text string, err error) {
	defer func() {
		if recover() != nil {
			text, err = "", ErrNotPDF
		}
	}()

	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", ErrNotPDF
	}

	var b strings.Builder

	fonts := map[string]*pdfFont{}
	lookups := int64(maxLookups)
	read := 0

	for i := 1; i <= min(r.NumPage(), maxPages) && b.Len() <= maxChars; i++ {
		p := r.Page(i)
		if p.V.IsNull() {
			read = i
			continue
		}

		if !pageFits(p.V.Key("Contents")) {
			return "", ErrTooLarge
		}

		// a name is the page's own, the font behind it may be shared
		named, onPage := map[string]*pdfFont{}, map[string]*pdf.Font{}
		for _, name := range p.Fonts() {
			font := p.Font(name)

			key := font.V.String()
			if fonts[key] == nil {
				fonts[key] = &pdfFont{Font: font}
			}

			named[name], onPage[name] = fonts[key], &fonts[key].Font
		}

		lookups -= pageLookups(p.V.Key("Contents"), named)
		if lookups < 0 {
			if read == 0 {
				return "", ErrTooLarge
			}

			break
		}

		text, err := p.GetPlainText(onPage)
		if err != nil {
			return "", ErrNoText
		}

		b.WriteString(text)

		read = i
	}

	// whoever reads a PDF in part knows the rest was not read
	if read < r.NumPage() {
		return strings.TrimSpace(b.String()) + fmt.Sprintf("\n\n(Read in part: the first %d of %d pages.)", read, r.NumPage()), nil
	}

	return strings.TrimSpace(b.String()), nil
}

// pdfFont is a font with the size of its ToUnicode, once a page shows text in it.
type pdfFont struct {
	pdf.Font

	measured bool
	entries  int64
}

// measure bounds the entries of the font's ToUnicode, two tokens each at least, and returns what
// reading it costs in lookups.
func (f *pdfFont) measure() (cost int64) {
	m := f.V.Key("ToUnicode")
	if f.measured || m.Kind() != pdf.Stream {
		return 0
	}

	f.measured = true

	// the reader drops a ToUnicode in a filter it does not know, and looks nothing up in it
	defer func() { _ = recover() }()

	// one that breaks off counts as far as it reads
	data, _ := io.ReadAll(io.LimitReader(m.Reader(), maxPageBytes+1))
	if len(data) > maxPageBytes {
		return maxLookups + 1
	}

	tokens, inToken := int64(0), false

	for _, c := range data {
		switch c {
		case 0, '\t', '\n', '\f', '\r', ' ', '>', ')', ']':
			inToken = false
		case '<', '(', '[', '{', '}', '/':
			tokens++
			inToken = true
		default:
			if !inToken {
				tokens++
				inToken = true
			}
		}
	}

	f.entries = tokens / 2

	return int64(len(data)) * lookupsPerByte
}

// pageLookups is what the text of a page costs in lookups, at most one per byte shown and entry of
// its font.
func pageLookups(content pdf.Value, fonts map[string]*pdfFont) (lookups int64) {
	if content.IsNull() {
		return 0
	}

	// the reader stops at the same broken operator and reports it
	defer func() { _ = recover() }()

	var font *pdfFont

	pdf.Interpret(content, func(stk *pdf.Stack, op string) {
		last := stk.Pop()

		switch op {
		case "Tf":
			if font = fonts[stk.Pop().Name()]; font != nil {
				lookups += font.measure()
			}
		case "Tj", "TJ", "'", "\"":
			if font == nil {
				break
			}

			shown := len(last.RawString())
			for i := range last.Len() {
				shown += len(last.Index(i).RawString())
			}

			lookups += int64(shown) * font.entries
		}

		for stk.Len() > 0 {
			stk.Pop()
		}
	})

	return lookups
}

// pageFits measures a page's content through a capped reader before the library inflates it whole.
func pageFits(content pdf.Value) bool {
	streams := []pdf.Value{content}
	if content.Kind() == pdf.Array {
		streams = streams[:0]
		for i := range content.Len() {
			streams = append(streams, content.Index(i))
		}
	}

	left := int64(maxPageBytes)

	for _, s := range streams {
		if s.Kind() != pdf.Stream {
			continue
		}

		rc := s.Reader()
		n, err := io.Copy(io.Discard, io.LimitReader(rc, left+1))
		_ = rc.Close() // the stream is in memory; closing reports nothing worth acting on

		if err != nil || n > left {
			return false
		}

		left -= n
	}

	return true
}
