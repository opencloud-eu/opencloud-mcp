package document

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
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
	return pdfFile(append(objects, more...))
}

// pdfFile numbers the objects from 1 0 R, the catalog, and adds the cross-reference table.
func pdfFile(objects []string) []byte {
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

	for _, code := range slices.Sorted(maps.Keys(codes)) {
		fmt.Fprintf(&m, "<%02X> <", code)
		for _, r := range codes[code] {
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
	for _, code := range slices.Sorted(maps.Keys(page)) {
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

func TestEachPageOfAPDFHasItsOwnFonts(t *testing.T) {
	page := "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 5 0 R /Resources << /Font << /F1 %d 0 R >> >> >>"
	font := "<< /Type /Font /Subtype /Type1 /BaseFont /ABCDEF+Vendor /ToUnicode %d 0 R >>"
	content := "BT /F1 12 Tf 72 712 Td <010203> Tj ET"

	text, err := Text("pages.pdf", pdfFile([]string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>",
		fmt.Sprintf(page, 6),
		fmt.Sprintf(page, 7),
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		fmt.Sprintf(font, 8),
		fmt.Sprintf(font, 9),
		toUnicode(map[byte]string{1: "o", 2: "n", 3: "e"}),
		toUnicode(map[byte]string{1: "t", 2: "w", 3: "o"}),
	}))
	if err != nil || text != "one\ntwo" {
		t.Errorf("text %q, err %v", text, err)
	}
}

func TestAPDFsCodesMissingInToUnicodeFollowTheEncoding(t *testing.T) {
	partial := pdfWith(t, []byte("BT /F1 12 Tf 72 712 Td <016E64> Tj ET"), false, 1,
		"<< /Type /Font /Subtype /Type1 /BaseFont /ABCDEF+Vendor /Encoding /WinAnsiEncoding /ToUnicode 6 0 R >>",
		toUnicode(map[byte]string{1: "fi"}))

	if text, err := Text("partial.pdf", partial); err != nil || text != "find" {
		t.Errorf("text %q, err %v", text, err)
	}
}

// stream is a stream object of the given content.
func stream(content string) string {
	return fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content)
}

func TestATwoByteFontIsReadByTheRangesOfItsToUnicode(t *testing.T) {
	// counted up, listed, a pair of surrogates, and a code no range holds
	text, err := Text("ranges.pdf", pdfWith(t, []byte("BT /F1 12 Tf [<00010003> -20 <0010>] TJ T* <00110021> Tj <0099> Tj ET"), false, 1,
		"<< /Type /Font /Subtype /Type0 /BaseFont /ABCDEF+Vendor /Encoding /Identity-H /ToUnicode 6 0 R >>",
		stream("1 begincodespacerange <0000> <FFFF> endcodespacerange\n"+
			"3 beginbfrange\n<0020> <0021> <D83DDE00>\n<0001> <0003> <0041>\n<0010> <0011> [<00660069> <0078>]\nendbfrange")))
	if err != nil || text != "ACfi\nx\U0001F601"+string(utf8.RuneError) {
		t.Errorf("text %q, err %v", text, err)
	}
}

func TestAPDFWithAnEndlessToUnicodeEndsQuickly(t *testing.T) {
	const font = "<< /Type /Font /Subtype /Type1 /BaseFont /ABCDEF+Vendor /Encoding /WinAnsiEncoding /ToUnicode 6 0 R >>"

	content := []byte("BT /F1 12 Tf 72 712 Td (" + strings.Repeat("a", 1<<20) + ") Tj ET")
	entries := "10000 beginbfchar\n" + strings.Repeat("<0001> <0041>\n", 10_000) + "endbfchar\n"

	start := time.Now()

	text, err := Text("cmap.pdf", pdfWith(t, content, true, 1, font, stream(entries)))
	if err != nil || len(text) != 1<<20 {
		t.Errorf("read %d bytes, err %v", len(text), err)
	}

	// looking each code up entry by entry takes three times as long
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("it took %s", took)
	}

	endless := stream(strings.Repeat(entries, maxToUnicodeBytes/len(entries)+1))
	if _, err := Text("bomb.pdf", pdfWith(t, content, true, 1, font, endless)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a ToUnicode past the limit was read: %v", err)
	}

	// each code a text of its own
	long := stream("1 beginbfchar <61> <" + strings.Repeat("0041", 1000) + "> endbfchar")
	if _, err := Text("long.pdf", pdfWith(t, content, true, 1, font, long)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a page past the limit was read: %v", err)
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
