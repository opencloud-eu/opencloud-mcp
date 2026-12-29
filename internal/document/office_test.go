package document

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"
)

// zipOf is an office document of the given parts.
func zipOf(t *testing.T, parts map[string]string) []byte {
	t.Helper()

	var b bytes.Buffer

	w := zip.NewWriter(&b)

	for name, content := range parts {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := f.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	return b.Bytes()
}

// rels are the relations of an OOXML part, each a kind, an id and a target.
func rels(all ...[3]string) string {
	var b strings.Builder

	b.WriteString("<Relationships>")

	for _, r := range all {
		b.WriteString(`<Relationship Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/` + r[0] + `" Id="` + r[1] + `" Target="` + r[2] + `"/>`)
	}

	b.WriteString("</Relationships>")

	return b.String()
}

// docxOf has its main part under the name some Word on the web gives it.
func docxOf(t *testing.T, body string) []byte {
	t.Helper()

	return zipOf(t, map[string]string{
		"_rels/.rels":                   rels([3]string{"officeDocument", "a", "word/document2.xml"}),
		"word/_rels/document2.xml.rels": rels([3]string{"styles", "b", "styles.xml"}),
		"word/styles.xml": `<w:styles xmlns:w="w"><w:style w:styleId="berschrift2"><w:name w:val="heading 2"/></w:style>` +
			`<w:style w:styleId="Titel"><w:name w:val="Title"/></w:style></w:styles>`,
		"word/document2.xml": `<w:document xmlns:w="w" xmlns:mc="mc"><w:body>` + body + `</w:body></w:document>`,
	})
}

func xlsxOf(t *testing.T, rows string) []byte {
	t.Helper()

	return zipOf(t, map[string]string{
		"_rels/.rels": rels([3]string{"officeDocument", "a", "/xl/workbook.xml"}),
		"xl/_rels/workbook.xml.rels": rels([3]string{"worksheet", "r1", "worksheets/sheet1.xml"},
			[3]string{"sharedStrings", "r2", "sharedStrings.xml"}, [3]string{"styles", "r3", "styles.xml"}),
		"xl/workbook.xml":      `<workbook xmlns:r="r"><sheets><sheet name="Costs" r:id="r1"/></sheets></workbook>`,
		"xl/sharedStrings.xml": `<sst><si><t>Day</t></si><si><r><t>Sum, </t></r><r><t>net</t></r><rPh><t>x</t></rPh></si></sst>`,
		"xl/styles.xml": `<styleSheet><numFmts><numFmt numFmtId="164" formatCode="[Red]dd/mm/yyyy&quot;h&quot;"/>` +
			`<numFmt numFmtId="165" formatCode="[h]:mm"/><numFmt numFmtId="166" formatCode="0 &quot;days&quot;"/></numFmts>` +
			`<cellStyleXfs><xf numFmtId="14"/></cellStyleXfs><cellXfs><xf numFmtId="0"/><xf numFmtId="164"/><xf numFmtId="165"/>` +
			`<xf numFmtId="166"/><xf numFmtId="22"/></cellXfs></styleSheet>`,
		"xl/worksheets/sheet1.xml": "<worksheet><sheetData>" + rows + "</sheetData></worksheet>",
	})
}

func odfOf(t *testing.T, kind, body string) []byte {
	t.Helper()

	return zipOf(t, map[string]string{"content.xml": `<o:document-content xmlns:o="o" xmlns:t="t" xmlns:b="b" xmlns:svg="urn:svg"><o:body><o:` +
		kind + ">" + body + "</o:" + kind + "></o:body></o:document-content>"})
}

func TestAnOfficeDocumentIsReadAsMarkdown(t *testing.T) {
	const table = "| Name | Size |\n| --- | --- |\n| a\\|b |  |"

	for name, c := range map[string]struct {
		data []byte
		want string
	}{
		"text.docx": {
			docxOf(t, `<w:p><w:pPr><w:pStyle w:val="Titel"/></w:pPr><w:r><w:t>Guide</w:t></w:r></w:p>`+
				`<w:p><w:pPr><w:tabs><w:tab/></w:tabs></w:pPr><w:r><w:t>One</w:t><w:tab/><w:t>two</w:t><w:br/><w:delText>gone</w:delText><w:t>three</w:t></w:r></w:p>`+
				`<w:p><w:pPr><w:pStyle w:val="berschrift2"/></w:pPr><w:r><w:t>Restore</w:t></w:r></w:p>`+
				`<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/></w:numPr></w:pPr><w:r><w:t>first</w:t></w:r></w:p>`+
				`<w:p><w:pPr><w:numPr><w:ilvl w:val="1"/></w:numPr></w:pPr><w:r><w:t>inner</w:t></w:r></w:p>`+
				`<w:tbl><w:tr><w:tc><w:p><w:r><w:t>Name</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Size</w:t></w:r></w:p></w:tc></w:tr>`+
				`<w:tr><w:tc><w:tcPr><w:gridSpan w:val="2"/></w:tcPr><w:p><w:r><w:t>a|b</w:t></w:r></w:p></w:tc></w:tr></w:tbl>`+
				`<w:p><w:r><mc:AlternateContent><mc:Choice><w:p><w:r><w:t>Box</w:t></w:r></w:p></mc:Choice>`+
				`<mc:Fallback><w:p><w:r><w:t>Box</w:t></w:r></w:p></mc:Fallback></mc:AlternateContent></w:r></w:p>`),
			"# Guide\n\nOne\ttwo\nthree\n\n## Restore\n\n- first\n  - inner\n\n" + table + "\n\nBox",
		},
		"text.odt": {
			odfOf(t, "text", `<t:tracked-changes><t:p>gone</t:p></t:tracked-changes><t:h t:outline-level="1">Guide</t:h>`+
				"<t:p>One<t:tab/>two<t:line-break/>three\n  four<t:s t:c=\"2\"/>five<o:annotation><t:p>aside</t:p></o:annotation>"+
				"<svg:title>a picture</svg:title></t:p>"+
				`<t:h t:outline-level="2">Restore</t:h><t:list><t:list-item><t:p>first</t:p><t:list><t:list-item><t:p>inner</t:p></t:list-item></t:list></t:list-item></t:list>`+
				`<b:table><b:table-row><b:table-cell><t:p>Name</t:p></b:table-cell><b:table-cell><t:p>Size</t:p></b:table-cell></b:table-row>`+
				`<b:table-row><b:table-cell><t:p>a|b</t:p></b:table-cell><b:covered-table-cell/></b:table-row></b:table>`),
			"# Guide\n\nOne\ttwo\nthree four  five\n\n## Restore\n\n- first\n  - inner\n\n" + table,
		},
		"sheet.xlsx": {
			xlsxOf(t, `<row><c r="A1" t="s"><v>0</v></c><c r="C1" t="s"><v>1</v></c></row><row/>`+
				`<row><c r="A3" s="1"><v>46082</v></c><c r="B3" s="4"><v>46082.5</v></c><c r="C3"><f>1+1</f><v>2</v></c></row>`+
				`<row><c s="2"><v>1.5</v></c><c s="3"><v>3</v></c><c t="b"><v>1</v></c><c t="inlineStr"><is><t>in</t></is></c></row>`),
			"## Costs\n\n```csv\nDay,,\"Sum, net\"\n2026-03-01,2026-03-01 12:00:00,2\n1.5,3,TRUE,in\n```",
		},
		"sheet.ods": {
			odfOf(t, "spreadsheet", `<b:table b:name="Costs"><b:table-row><b:table-cell><t:p>Day</t:p></b:table-cell><b:table-cell/>`+
				`<b:table-cell><t:p>Sum, net</t:p></b:table-cell><b:table-cell b:number-columns-repeated="16381"/></b:table-row>`+
				`<b:table-row b:number-rows-repeated="2"><b:table-cell o:date-value="2026-03-01"><t:p>01.03.2026</t:p></b:table-cell>`+
				`<b:table-cell b:number-columns-repeated="2" o:value="1234.5"><t:p>1.234,50</t:p></b:table-cell></b:table-row>`+
				`<b:table-row b:number-rows-repeated="1048573"><b:table-cell b:number-columns-repeated="16384"/></b:table-row></b:table>`+
				`<b:table b:name="Empty"/>`),
			"## Costs\n\n```csv\nDay,,\"Sum, net\"\n2026-03-01,1234.5,1234.5\n2026-03-01,1234.5,1234.5\n```\n\n## Empty",
		},
	} {
		if got, err := Text(name, c.data); err != nil || got != c.want {
			t.Errorf("%s: %v\n%q, want\n%q", name, err, got, c.want)
		}
	}
}

func TestASectionOfAnOfficeDocumentIsFound(t *testing.T) {
	text, err := Text("costs.xlsx", xlsxOf(t, `<row><c t="str"><v># no heading</v></c></row>`))
	if err != nil {
		t.Fatal(err)
	}

	if got := Outline(text); len(got) != 1 || got[0] != "## Costs" {
		t.Errorf("outline %q", got)
	}
}

func TestAnOfficeDocumentThatInflatesIsNotReadWhole(t *testing.T) {
	if _, err := officeText(docxOf(t, "<w:p><w:r><w:t>"+strings.Repeat(" ", 1<<16)+"</w:t></w:r></w:p>"), 1<<16); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a bomb: %v", err)
	}

	if _, err := Text("deep.docx", docxOf(t, strings.Repeat("<w:p>", maxDepth))); !errors.Is(err, ErrTooLarge) {
		t.Errorf("elements inside each other: %v", err)
	}

	// what is left out nests too
	if _, err := Text("skip.docx", docxOf(t, "<mc:Fallback>"+strings.Repeat("<w:p>", maxDepth))); !errors.Is(err, ErrTooLarge) {
		t.Errorf("elements inside one left out: %v", err)
	}

	for name, data := range map[string][]byte{
		"long.docx": docxOf(t, strings.Repeat("<w:p><w:r><w:t>"+strings.Repeat("word ", 1000)+"</w:t></w:r></w:p>", 300)),
		"rows.ods": odfOf(t, "spreadsheet", `<b:table b:name="A"><b:table-row b:number-rows-repeated="1048576">`+
			`<b:table-cell b:number-columns-repeated="16384" o:value="1"/></b:table-row></b:table>`),
		"wide.ods": odfOf(t, "spreadsheet", `<b:table b:name="A"><b:table-row><b:table-cell b:number-columns-repeated="16384"><t:p>`+
			strings.Repeat("x", 1000)+`</t:p></b:table-cell></b:table-row></b:table>`),
	} {
		text, err := Text(name, data)
		if err != nil || !strings.HasSuffix(text, "(Read in part: the document goes on.)") || len(text) > 2*maxChars {
			t.Errorf("%s: %v, %d bytes", name, err, len(text))
		}
	}
}

func TestAnotherZipIsNoText(t *testing.T) {
	for name, c := range map[string]struct {
		data []byte
		want error
	}{
		"files.zip": {zipOf(t, map[string]string{"a.txt": "text"}), ErrNotText},
		"slides.pptx": {zipOf(t, map[string]string{
			"_rels/.rels": rels([3]string{"officeDocument", "a", "ppt/presentation.xml"}), "ppt/presentation.xml": "<p:presentation/>",
		}), ErrNotText},
		"slides.odp": {odfOf(t, "presentation", ""), ErrNotText},
		// an ODF document with a password has its parts encrypted
		"secret.odt":  {zipOf(t, map[string]string{"content.xml": "\x8f\x01<\x02"}), ErrNotOffice},
		"broken.docx": {[]byte("PK\x03\x04 cut off"), ErrNotOffice},
	} {
		if _, err := Text(name, c.data); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}
