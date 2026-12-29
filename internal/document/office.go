package document

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// the parts of an office document inflated past this together are a bomb, not a document
	maxPartBytes = 64 << 20
	// the columns a sheet of Excel and LibreOffice has
	maxColumns = 16384
	// elements inside each other past this are no document, and each one open costs memory
	maxDepth = 1000
)

// elements of ODF
const (
	odfBody    = "body"
	odfTable   = "table"
	odfRow     = "table-row"
	odfCell    = "table-cell"
	odfCovered = "covered-table-cell"
)

var (
	// errSkip leaves an element out with all it holds.
	errSkip = errors.New("skip the element")
	// errFull ends the reading once maxChars are in hand.
	errFull = errors.New("enough text")
)

// archive is an office document: a zip of XML parts, all inflated from one budget.
type archive struct {
	parts map[string]*zip.File
	left  int64
}

// officeText is the text of a docx, xlsx, odt or ods: the headings, lists and tables of a text
// document as markdown, a spreadsheet as a heading and CSV per sheet. Its parts inflate to limit
// bytes at most.
func officeText(data []byte, limit int64) (string, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", ErrNotOffice
	}

	a := &archive{parts: map[string]*zip.File{}, left: limit}
	for _, f := range z.File {
		a.parts[f.Name] = f
	}

	var text string

	// OOXML names its main part in the relations of the package, it is not always word/document.xml
	if a.has("_rels/.rels") {
		text, err = a.ooxml()
	} else if a.has("content.xml") {
		text, err = a.odf()
	} else {
		return "", ErrNotText
	}

	switch {
	case errors.Is(err, errFull):
		return text + "\n\n(Read in part: the document goes on.)", nil
	case errors.Is(err, ErrTooLarge), errors.Is(err, ErrNotText):
		return "", err
	case err != nil:
		return "", ErrNotOffice
	}

	return text, nil
}

func (a *archive) has(part string) bool {
	_, ok := a.parts[part]

	return ok
}

// metered reads a part from the archive's budget.
type metered struct {
	from io.Reader
	left *int64
}

func (m metered) Read(p []byte) (int, error) {
	n, err := m.from.Read(p)

	*m.left -= int64(n)
	if *m.left < 0 {
		return 0, ErrTooLarge
	}

	return n, err
}

// walk hands the tokens of a part to visit; an error of visit ends it, but errSkip.
func (a *archive) walk(part string, visit func(xml.Token) error) error {
	f, ok := a.parts[part]
	if !ok {
		return zip.ErrFormat
	}

	rc, err := f.Open()
	if err != nil {
		return err
	}

	defer rc.Close()

	d := xml.NewDecoder(metered{rc, &a.left})
	depth, skipped := 0, 0

	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return err
		}

		switch tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		}

		if depth > maxDepth {
			return ErrTooLarge
		}

		// skipped is the depth of the element left out, up to its end
		if skipped > 0 {
			if depth < skipped {
				skipped = 0
			}

			continue
		}

		err = visit(tok)
		if errors.Is(err, errSkip) {
			skipped = depth
		} else if err != nil {
			return err
		}
	}
}

// attr is an attribute by its local name, "" when it is not there.
func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}

	return ""
}

// relation is a part another one names, by its id and the last word of its type.
type relation struct{ id, kind, part string }

// relations are the parts a part of an OOXML document names, those of the package for "".
func (a *archive) relations(of string) ([]relation, error) {
	from := path.Join(path.Dir(of), "_rels", path.Base(of)+".rels")
	if of == "" {
		from = "_rels/.rels"
	}

	if !a.has(from) {
		return nil, nil
	}

	var out []relation

	err := a.walk(from, func(tok xml.Token) error {
		if e, ok := tok.(xml.StartElement); ok && e.Name.Local == "Relationship" {
			target := attr(e, "Target")
			if !strings.HasPrefix(target, "/") {
				target = path.Join(path.Dir(of), target)
			}

			out = append(out, relation{attr(e, "Id"), path.Base(attr(e, "Type")), strings.TrimPrefix(target, "/")})
		}

		return nil
	})

	return out, err
}

// ooxml is the text of a docx or xlsx, told apart by the root of the main part.
func (a *archive) ooxml() (string, error) {
	rels, err := a.relations("")
	if err != nil {
		return "", err
	}

	for _, r := range rels {
		if r.kind != "officeDocument" {
			continue
		}

		root := ""

		err := a.walk(r.part, func(tok xml.Token) error {
			if e, ok := tok.(xml.StartElement); ok {
				root = e.Name.Local

				return io.EOF
			}

			return nil
		})
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}

		switch root {
		case "document":
			return a.docx(r.part)
		case "workbook":
			return a.xlsx(r.part)
		}
	}

	return "", ErrNotText
}

// page writes the blocks of a text document as markdown.
type page struct {
	b     strings.Builder
	paras []*para
	// tables is how deep in tables the text is; an inner table is text of its cell
	tables int
	cell   strings.Builder
	row    []string
	rows   int
	inList bool
}

// para is an open paragraph; a text box puts one inside another.
type para struct {
	text strings.Builder
	mark string
}

func (p *page) open(mark string) { p.paras = append(p.paras, &para{mark: mark}) }

func (p *page) write(s string) {
	if n := len(p.paras); n > 0 {
		p.paras[n-1].text.WriteString(s)
	}
}

// mark makes the open paragraph a heading or a list item.
func (p *page) mark(m string) {
	if n := len(p.paras); n > 0 {
		p.paras[n-1].mark = m
	}
}

// close ends the open paragraph.
func (p *page) close() error {
	n := len(p.paras)
	if n == 0 {
		return nil
	}

	last := p.paras[n-1]
	p.paras = p.paras[:n-1]

	text := strings.TrimSpace(last.text.String())
	if text == "" {
		return nil
	}

	if p.tables > 0 {
		p.cell.WriteString(text + " ")

		return nil
	}

	if last.mark != "" {
		text = last.mark + strings.Join(strings.Fields(text), " ")
	}

	item := strings.HasSuffix(last.mark, "- ")
	if p.b.Len() > 0 && item && p.inList {
		p.b.WriteString("\n")
	} else if p.b.Len() > 0 {
		p.b.WriteString("\n\n")
	}

	p.inList = item
	p.b.WriteString(text)

	return p.full()
}

func (p *page) full() error {
	if p.b.Len() > maxChars {
		return errFull
	}

	return nil
}

func (p *page) openTable() {
	p.tables++
	if p.tables == 1 {
		p.rows, p.inList = 0, false
	}
}

func (p *page) closeTable() { p.tables-- }

// closeCell ends a cell that spans so many columns.
func (p *page) closeCell(span int) {
	if p.tables != 1 || len(p.row) >= maxColumns {
		return
	}

	text := strings.Join(strings.Fields(p.cell.String()), " ")
	p.cell.Reset()
	p.row = append(p.row, strings.ReplaceAll(text, "|", "\\|"))

	for range min(span, 64) - 1 {
		p.row = append(p.row, "")
	}
}

func (p *page) closeRow() error {
	if p.tables != 1 {
		return nil
	}

	if len(p.row) > 0 {
		if p.rows == 0 && p.b.Len() > 0 {
			p.b.WriteString("\n")
		}

		p.b.WriteString("\n| " + strings.Join(p.row, " | ") + " |")

		if p.rows == 0 {
			p.b.WriteString("\n|" + strings.Repeat(" --- |", len(p.row)))
		}

		p.rows++
		p.row = nil
	}

	return p.full()
}

func (p *page) String() string { return strings.TrimSpace(p.b.String()) }

func headingMark(level int) string { return strings.Repeat("#", min(max(level, 1), 6)) + " " }

func itemMark(level int) string { return strings.Repeat("  ", min(max(level, 0), 8)) + "- " }

// number is the integer s is, or otherwise.
func number(s string, otherwise int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}

	return otherwise
}

// docxHeadings are the marks of the paragraph styles that are headings. A style's id is in the
// language of the Word that wrote it, its name is always English.
func (a *archive) docxHeadings(part string) (map[string]string, error) {
	out := map[string]string{}
	id := ""

	err := a.walk(part, func(tok xml.Token) error {
		e, ok := tok.(xml.StartElement)
		if !ok {
			return nil
		}

		switch e.Name.Local {
		case "style":
			id = attr(e, "styleId")
		case "name":
			name := strings.ToLower(attr(e, "val"))
			if name == "title" {
				out[id] = headingMark(1)
			} else if n, ok := strings.CutPrefix(name, "heading "); ok && number(n, 0) > 0 {
				out[id] = headingMark(number(n, 0))
			}
		case "outlineLvl":
			// the levels count from 0, 9 is body text
			if n := number(attr(e, "val"), 9); n < 9 && id != "" {
				out[id] = headingMark(n + 1)
			}
		}

		return nil
	})

	return out, err
}

func (a *archive) docx(part string) (string, error) {
	rels, err := a.relations(part)
	if err != nil {
		return "", err
	}

	headings := map[string]string{}

	for _, r := range rels {
		if r.kind == "styles" && a.has(r.part) {
			if headings, err = a.docxHeadings(r.part); err != nil {
				return "", err
			}
		}
	}

	var (
		p       page
		inText  bool
		inProps bool
		span    = 1
	)

	err = a.walk(part, func(tok xml.Token) error {
		switch e := tok.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "Fallback", "sectPr", "moveFrom":
				// a text box is there twice, moved text at its old place too
				return errSkip
			case "p":
				p.open("")
			case "pPr":
				inProps = true
			case "pStyle":
				if m, ok := headings[attr(e, "val")]; ok {
					p.mark(m)
				}
			case "outlineLvl":
				if n := number(attr(e, "val"), 9); n < 9 {
					p.mark(headingMark(n + 1))
				}
			case "ilvl":
				if n := len(p.paras); n > 0 && p.paras[n-1].mark == "" {
					p.mark(itemMark(number(attr(e, "val"), 0)))
				}
			case "t":
				inText = true
			case "tab":
				// a paragraph's tab stops have the same name
				if !inProps {
					p.write("\t")
				}
			case "br", "cr":
				p.write("\n")
			case "noBreakHyphen":
				p.write("-")
			case "tbl":
				p.openTable()
			case "gridSpan":
				span = number(attr(e, "val"), 1)
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "p":
				return p.close()
			case "pPr":
				inProps = false
			case "t":
				inText = false
			case "tc":
				p.closeCell(span)
				span = 1
			case "tr":
				return p.closeRow()
			case "tbl":
				p.closeTable()
			}
		case xml.CharData:
			if inText {
				p.write(string(e))
			}
		}

		return nil
	})

	return p.String(), err
}

// sheets writes the sheets of a spreadsheet, each a heading and its rows as CSV.
type sheets struct {
	b    strings.Builder
	open bool
	row  []string
	size int
}

func (s *sheets) sheet(name string) {
	s.end()

	if s.b.Len() > 0 {
		s.b.WriteString("\n\n")
	}

	s.b.WriteString("## " + strings.Join(strings.Fields(name), " "))
}

// end closes the CSV of a sheet that had rows.
func (s *sheets) end() {
	if s.open {
		s.b.WriteString("```")
	}

	s.open = false
}

// cell puts a value into a column, counting from 0.
func (s *sheets) cell(column int, value string) {
	s.size += len(value)
	if value == "" || column < 0 || column >= maxColumns || s.size > maxChars {
		return
	}

	for len(s.row) <= column {
		s.row = append(s.row, "")
	}

	s.row[column] = value
}

// endRow writes the row so many times, an empty one not at all.
func (s *sheets) endRow(times int) error {
	row, size := s.row, s.size
	s.row, s.size = nil, 0

	if len(row) == 0 {
		return nil
	}

	if !s.open {
		s.b.WriteString("\n\n```csv\n")
		s.open = true
	}

	w := csv.NewWriter(&s.b)

	for range times {
		if err := w.Write(row); err != nil {
			return err
		}

		w.Flush()

		if s.b.Len() > maxChars {
			return errFull
		}
	}

	// values were left out of the row
	if size > maxChars {
		return errFull
	}

	return w.Error()
}

func (s *sheets) String() string {
	s.end()

	return s.b.String()
}

// workbook is what the sheets of an xlsx share.
type workbook struct {
	strings []string
	// dates are the cell styles that show a number as a date
	dates map[int]bool
	// first is the day the dates count from
	first time.Time
}

func (a *archive) xlsx(part string) (string, error) {
	rels, err := a.relations(part)
	if err != nil {
		return "", err
	}

	w := workbook{first: time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)}
	parts := map[string]string{}

	for _, r := range rels {
		parts[r.id] = r.part

		switch {
		case r.kind == "sharedStrings" && a.has(r.part):
			w.strings, err = a.sharedStrings(r.part)
		case r.kind == "styles" && a.has(r.part):
			w.dates, err = a.dateStyles(r.part)
		}

		if err != nil {
			return "", err
		}
	}

	type sheet struct{ name, part string }

	var all []sheet

	err = a.walk(part, func(tok xml.Token) error {
		e, ok := tok.(xml.StartElement)
		if !ok {
			return nil
		}

		switch e.Name.Local {
		case "workbookPr":
			if v := attr(e, "date1904"); v == "1" || v == "true" {
				w.first = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
			}
		case "sheet":
			all = append(all, sheet{attr(e, "name"), parts[attr(e, "id")]})
		}

		return nil
	})
	if err != nil {
		return "", err
	}

	var s sheets

	for _, sh := range all {
		s.sheet(sh.name)

		if err := a.xlsxSheet(sh.part, w, &s); err != nil {
			return s.String(), err
		}
	}

	return s.String(), nil
}

func (a *archive) xlsxSheet(part string, w workbook, s *sheets) error {
	var (
		cell   xml.StartElement
		value  strings.Builder
		column int
		inside bool
	)

	return a.walk(part, func(tok xml.Token) error {
		switch e := tok.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "row":
				column = 0
			case "c":
				cell = e.Copy()
				value.Reset()

				if ref := attr(e, "r"); ref != "" {
					column = columnOf(ref)
				}
			case "v", "t":
				inside = true
			case "rPh":
				return errSkip
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "v", "t":
				inside = false
			case "c":
				s.cell(column, w.value(attr(cell, "t"), number(attr(cell, "s"), 0), value.String()))
				column++
			case "row":
				return s.endRow(1)
			}
		case xml.CharData:
			if inside {
				value.Write(e)
			}
		}

		return nil
	})
}

// columnOf is the column of a cell like "AB12", counting from 0.
func columnOf(ref string) int {
	n := 0

	for _, r := range ref {
		if r < 'A' || r > 'Z' || n > maxColumns {
			break
		}

		n = n*26 + int(r-'A') + 1
	}

	return n - 1
}

// value is what a cell of the type and style shows, a date as ISO 8601.
func (w workbook) value(kind string, style int, v string) string {
	switch kind {
	case "s":
		if i := number(v, -1); i >= 0 && i < len(w.strings) {
			return w.strings[i]
		}

		return ""
	case "b":
		if v == "1" {
			return "TRUE"
		}

		return "FALSE"
	case "", "n":
		days, err := strconv.ParseFloat(v, 64)
		// the last day Excel knows is 9999-12-31
		if err != nil || !w.dates[style] || days < 0 || days >= 2958466 {
			return v
		}

		whole, part := math.Modf(days)
		at := w.first.AddDate(0, 0, int(whole)).Add(time.Duration(math.Round(part*24*60*60)) * time.Second)

		switch {
		case part == 0:
			return at.Format(time.DateOnly)
		case whole == 0:
			return at.Format(time.TimeOnly)
		}

		return at.Format(time.DateTime)
	}

	return v
}

func (a *archive) sharedStrings(part string) ([]string, error) {
	var (
		out    []string
		one    strings.Builder
		inside bool
	)

	err := a.walk(part, func(tok xml.Token) error {
		switch e := tok.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "t":
				inside = true
			case "rPh":
				// how the text is pronounced, not the text
				return errSkip
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "t":
				inside = false
			case "si":
				out = append(out, one.String())
				one.Reset()
			}
		case xml.CharData:
			if inside {
				one.Write(e)
			}
		}

		return nil
	})

	return out, err
}

var (
	// literal is what a number format shows as written, its colors and its locale
	literal = regexp.MustCompile(`"[^"]*"|\\.|_.|\*.|\[[^\]]*\]`)
	// elapsed is a duration like [h]:mm, which is no date
	elapsed = regexp.MustCompile(`(?i)\[[hms]+\]`)
)

// dateStyles are the cell styles whose number format is a date or a time of day.
func (a *archive) dateStyles(part string) (map[int]bool, error) {
	var (
		// the formats every Excel has without naming them
		dates  = map[int]bool{14: true, 15: true, 16: true, 17: true, 18: true, 19: true, 20: true, 21: true, 22: true}
		out    = map[int]bool{}
		styles = 0
		inside bool
	)

	err := a.walk(part, func(tok xml.Token) error {
		switch e := tok.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "numFmt":
				code := attr(e, "formatCode")
				dates[number(attr(e, "numFmtId"), -1)] = !elapsed.MatchString(code) &&
					strings.ContainsAny(strings.ToLower(literal.ReplaceAllString(code, "")), "ymdhs")
			case "cellXfs":
				inside = true
			case "xf":
				if inside {
					out[styles] = dates[number(attr(e, "numFmtId"), 0)]
					styles++
				}
			}
		case xml.EndElement:
			if e.Name.Local == "cellXfs" {
				inside = false
			}
		}

		return nil
	})

	return out, err
}

// odf is the text of an odt or ods, told apart by the element inside the body.
func (a *archive) odf() (string, error) {
	kind := ""

	err := a.walk("content.xml", func(tok xml.Token) error {
		if e, ok := tok.(xml.StartElement); ok {
			switch {
			case e.Name.Local == "automatic-styles":
				return errSkip
			case kind == odfBody:
				kind = e.Name.Local

				return io.EOF
			case e.Name.Local == odfBody:
				kind = odfBody
			}
		}

		return nil
	})
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}

	switch kind {
	case "text":
		return a.odt()
	case "spreadsheet":
		return a.ods()
	}

	return "", ErrNotText
}

// odfSpace is a run of white space, which ODF counts as one space.
var odfSpace = regexp.MustCompile(`[ \t\r\n]+`)

// odfAside is what holds text beside the document's own: styles, comments, deleted text and the
// description of a picture.
func odfAside(e xml.StartElement) bool {
	switch e.Name.Local {
	case "automatic-styles", "annotation", "tracked-changes", "desc":
		return true
	case "title":
		// a document's title field has the same name
		return strings.Contains(e.Name.Space, "svg")
	}

	return false
}

// odfText is the text an element stands for, like a tab.
func odfText(e xml.StartElement) string {
	switch e.Name.Local {
	case "s":
		return strings.Repeat(" ", min(max(number(attr(e, "c"), 1), 0), 100))
	case "tab":
		return "\t"
	case "line-break":
		return "\n"
	}

	return ""
}

func (a *archive) odt() (string, error) {
	var (
		p     page
		lists int
	)

	err := a.walk("content.xml", func(tok xml.Token) error {
		switch e := tok.(type) {
		case xml.StartElement:
			if odfAside(e) {
				return errSkip
			}

			switch e.Name.Local {
			case "h":
				p.open(headingMark(number(attr(e, "outline-level"), 1)))
			case "p":
				p.open("")

				if lists > 0 {
					p.mark(itemMark(lists - 1))
				}
			case "list":
				lists++
			case odfTable:
				p.openTable()
			default:
				p.write(odfText(e))
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "h", "p":
				return p.close()
			case "list":
				lists--
			case odfTable:
				p.closeTable()
			case odfCell, odfCovered:
				p.closeCell(1)
			case odfRow:
				return p.closeRow()
			}
		case xml.CharData:
			p.write(odfSpace.ReplaceAllString(string(e), " "))
		}

		return nil
	})

	return p.String(), err
}

func (a *archive) ods() (string, error) {
	var (
		s      sheets
		cell   xml.StartElement
		value  strings.Builder
		column int
		times  int
		inside bool
	)

	err := a.walk("content.xml", func(tok xml.Token) error {
		switch e := tok.(type) {
		case xml.StartElement:
			if odfAside(e) {
				return errSkip
			}

			switch e.Name.Local {
			case "shapes":
				return errSkip
			case odfTable:
				s.sheet(attr(e, "name"))
			case odfRow:
				column, times = 0, number(attr(e, "number-rows-repeated"), 1)
			case odfCell, odfCovered:
				cell, inside = e.Copy(), true
				value.Reset()
			case "p":
				if value.Len() > 0 {
					value.WriteString("\n")
				}
			default:
				if inside {
					value.WriteString(odfText(e))
				}
			}
		case xml.EndElement:
			switch e.Name.Local {
			case odfCell, odfCovered:
				inside = false
				shown := odsValue(cell, value.String())

				// the empty rest of a row is one cell repeated up to the last column
				repeated := min(max(number(attr(cell, "number-columns-repeated"), 1), 1), maxColumns)
				if shown != "" {
					for i := range repeated {
						s.cell(column+i, shown)
					}
				}

				column = min(column+repeated, maxColumns)
			case odfRow:
				return s.endRow(times)
			}
		case xml.CharData:
			if inside {
				value.WriteString(odfSpace.ReplaceAllString(string(e), " "))
			}
		}

		return nil
	})

	return s.String(), err
}

// odsValue is a cell's number or date as such, for its text is in the language of the document,
// and the text of any other.
func odsValue(cell xml.StartElement, text string) string {
	if v := attr(cell, "date-value"); v != "" {
		return v
	}

	if v := attr(cell, "value"); v != "" {
		return v
	}

	return strings.TrimSpace(text)
}
