package document

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// pdfOf builds a one-page PDF whose page content is the given stream, declaring pages as its page
// count, so a test can hand the reader a file shaped as it likes.
func pdfOf(t *testing.T, content []byte, deflate bool, pages int) []byte {
	t.Helper()

	return pdfWith(t, content, deflate, pages, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
}

// pdfWith is pdfOf with the font F1 as the given object; more objects follow it as 6 0 R and on.
func pdfWith(t *testing.T, content []byte, deflate bool, pages int, font string, more ...string) []byte {
	t.Helper()

	filter := ""
	if deflate {
		var z bytes.Buffer
		w := zlib.NewWriter(&z)
		if _, err := w.Write(content); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		content, filter = z.Bytes(), " /Filter /FlateDecode"
	}

	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		fmt.Sprintf("<< /Type /Pages /Kids [3 0 R] /Count %d >>", pages),
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d%s >>\nstream\n%s\nendstream", len(content), filter, content),
		font,
	}
	objects = append(objects, more...)

	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")

	offsets := make([]int, len(objects))
	for i, o := range objects {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}

	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)

	return b.Bytes()
}

func TestAPDFsTextIsRead(t *testing.T) {
	text, err := Text("note.pdf", pdfOf(t, []byte("BT /F1 12 Tf 72 712 Td (Restart the agent first) Tj ET"), false, 1))
	if err != nil || !strings.Contains(text, "Restart the agent first") || strings.Contains(text, "Read in part") {
		t.Fatalf("text %q, err %v", text, err)
	}
}

// toUnicode is a ToUnicode CMap stream mapping each one-byte code to its text.
func toUnicode(codes map[byte]string) string {
	var m strings.Builder
	m.WriteString("/CIDInit /ProcSet findresource begin 12 dict begin begincmap /CMapName /Test def\n" +
		"1 begincodespacerange <00> <FF> endcodespacerange\n")
	fmt.Fprintf(&m, "%d beginbfchar\n", len(codes))

	for code, text := range codes {
		fmt.Fprintf(&m, "<%02X> <", code)
		for _, r := range text {
			fmt.Fprintf(&m, "%04X", r)
		}
		m.WriteString(">\n")
	}

	m.WriteString("endbfchar endcmap CMapName currentdict /CMap defineresource pop end end")

	return fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", m.Len(), m.String())
}

func TestAPDFsTextFollowsItsFontsToUnicode(t *testing.T) {
	// a subset font of a printed manual: its own codes, glyph names no table knows, and a ToUnicode
	// that says what they are
	subset := map[byte]string{1: "R", 2: "1", 3: "0", 4: " ", 5: "fi", 6: "n", 7: "d"}
	manual := pdfWith(t, []byte("BT /F1 12 Tf 72 712 Td <0102030304050607> Tj ET"), false, 1,
		"<< /Type /Font /Subtype /Type1 /BaseFont /ABCDEF+Vendor /FirstChar 1 /LastChar 7 /Widths [600 600 600 600 600 600 600]"+
			" /Encoding << /Type /Encoding /Differences [1 /R /one /zero.tf /space /f_i /n /d] >> /ToUnicode 6 0 R >>",
		toUnicode(subset))

	if text, err := Text("manual.pdf", manual); err != nil || text != "R100 find" {
		t.Errorf("the subset font gave %q, err %v", text, err)
	}

	// a Type3 font of a web page printed by a browser: each code 0x1D below its character
	page := map[byte]string{}
	var codes, names, procs strings.Builder
	for _, r := range "Ultimate" {
		page[byte(r-0x1D)] = string(r)
		fmt.Fprintf(&codes, "%02X", r-0x1D)
	}
	for code := range page {
		fmt.Fprintf(&names, " %d /g%d", code, code)
		fmt.Fprintf(&procs, " /g%d 7 0 R", code)
	}

	printed := pdfWith(t, []byte("BT /F1 12 Tf 72 712 Td <"+codes.String()+"> Tj ET"), false, 1,
		"<< /Type /Font /Subtype /Type3 /FontBBox [0 0 1000 1000] /FontMatrix [0.001 0 0 0.001 0 0] /CharProcs <<"+procs.String()+" >>"+
			" /Encoding << /Type /Encoding /Differences ["+names.String()+" ] >> /FirstChar 0 /LastChar 255 /ToUnicode 6 0 R >>",
		toUnicode(page), "<< /Length 37 >>\nstream\n600 0 0 0 500 700 d1 0 0 500 700 re f\nendstream")

	if text, err := Text("page.pdf", printed); err != nil || text != "Ultimate" {
		t.Errorf("the Type3 font gave %q, err %v", text, err)
	}
}

func TestAPDFThatInflatesPastAPageIsRefused(t *testing.T) {
	bomb := bytes.Repeat([]byte{' '}, maxPageBytes+1024)

	if _, err := Text("bomb.pdf", pdfOf(t, bomb, true, 1)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("an inflating page was read: %v", err)
	}
}

func TestAPDFDeclaringEndlessPagesEndsQuickly(t *testing.T) {
	start := time.Now()

	text, err := Text("endless.pdf", pdfOf(t, []byte("BT /F1 12 Tf 72 712 Td (One page) Tj ET"), false, 1_000_000_000))
	if err != nil || !strings.Contains(text, "One page") || !strings.HasSuffix(text, "\n\n(Read in part: the first 300 of 1000000000 pages.)") {
		t.Fatalf("text %q, err %v", text, err)
	}

	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("a declared page count of a billion took %s", took)
	}
}

func TestTextIsReadAsWrittenAndAnythingElseRefused(t *testing.T) {
	if text, err := Text("notes.md", []byte("\xef\xbb\xbf# Notes\n\nRestart first.\n")); err != nil || text != "# Notes\n\nRestart first." {
		t.Errorf("markdown %q, err %v", text, err)
	}

	if _, err := Text("tool.bin", []byte{0x00, 0x01, 0xff}); !errors.Is(err, ErrNotText) {
		t.Errorf("a binary file was read: %v", err)
	}
}
