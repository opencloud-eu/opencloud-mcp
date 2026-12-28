package document

import (
	"bytes"
	"cmp"
	"encoding/hex"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
)

// pageText is the text a page shows. The library's own GetPlainText takes a font's ToUnicode only
// for Identity-H, so the other fonts lose what their encoding does not name.
func pageText(p pdf.Page, fonts *fonts) (text string, err error) {
	defer func() {
		if recover() != nil {
			text, err = "", ErrNoText
		}
	}()

	content := p.V.Key("Contents")
	if content.IsNull() {
		return "", nil
	}

	var b strings.Builder

	current, err := fonts.of(pdf.Font{})
	named := map[string]*font{}

	pdf.Interpret(content, func(stk *pdf.Stack, op string) {
		if err != nil {
			return
		}

		last := stk.Pop()

		switch op {
		case "BT", "T*":
			b.WriteByte('\n')
		case "Tf":
			name := stk.Pop().Name()
			if named[name] == nil {
				named[name], err = fonts.of(p.Font(name))
			}

			current = named[name]
		case "'", "\"":
			b.WriteByte('\n')
			err = current.show(&b, last)
		case "Tj", "TJ":
			err = current.show(&b, last)
		}

		for stk.Len() > 0 {
			stk.Pop()
		}
	})

	return b.String(), err
}

// fonts are the fonts of a document, each read once however many pages share it.
type fonts struct {
	read map[string]*font
	// what the ToUnicode streams not read yet may inflate to
	left int64
}

// of reads a font; its dictionary tells it apart, as a name is only the page's own.
func (fs *fonts) of(pf pdf.Font) (*font, error) {
	key := pf.V.String()
	if f, ok := fs.read[key]; ok {
		return f, nil
	}

	f := &font{twoByte: pf.V.Key("Subtype").Name() == "Type0", known: map[string]string{}}

	if m := pf.V.Key("ToUnicode"); m.Kind() == pdf.Stream {
		data := inflate(m, fs.left+1)
		if fs.left -= int64(len(data)); fs.left < 0 {
			return nil, ErrTooLarge
		}

		f.parse(data)
	}

	mapped := len(f.chars)+len(f.ranges) > 0
	encoding := pf.V.Key("Encoding")

	switch {
	case !encoding.IsNull() && encoding.Name() != "Identity-H":
		// with a ToUnicode, a two-byte code has no text in its encoding
		if !mapped || !f.twoByte {
			f.encoding = pf.Encoder()
		}
	case !mapped:
		// the library would read the ToUnicode again; without a font it takes PDFDocEncoding
		f.encoding = (&pdf.Font{}).Encoder()
	}

	// without a ToUnicode the encoding splits the codes itself
	f.whole = f.twoByte && !mapped

	fs.read[key] = f

	return f, nil
}

// inflate reads a stream up to limit; one that breaks off, or in a filter the library does not
// know, gives what could be read.
func inflate(stream pdf.Value, limit int64) (data []byte) {
	defer func() { _ = recover() }()

	data, _ = io.ReadAll(io.LimitReader(stream.Reader(), limit))

	return data
}

// font says what text the codes of a font are: by its ToUnicode, and by its encoding for the codes
// the ToUnicode leaves out.
type font struct {
	twoByte bool
	whole   bool
	// the code lengths a ToUnicode of a Type0 font declares, by range
	spaces []codeRange
	chars  map[uint32]string
	// sorted by lo
	ranges   []codeRange
	encoding pdf.TextEncoding
	// the text of each code shown so far
	known map[string]string
}

// codeRange maps the codes from lo to hi to list, or to the text dst counted up.
type codeRange struct {
	bytes  int
	lo, hi uint32
	dst    []uint16
	list   []string
}

const (
	// a real ToUnicode declares a handful of code lengths
	maxSpaces = 100
	noText    = string(utf8.RuneError)
)

var (
	cmapBlock = regexp.MustCompile(`(?s)begin(codespacerange|bfchar|bfrange)(.*?)end(?:codespacerange|bfchar|bfrange)`)
	cmapPair  = regexp.MustCompile(`<([^<>]*)>\s*<([^<>]*)>`)
	cmapRange = regexp.MustCompile(`<([^<>]*)>\s*<([^<>]*)>\s*(?:<([^<>]*)>|\[([^\]]*)\])`)
	cmapText  = regexp.MustCompile(`<([^<>]*)>`)
)

// parse reads the mappings of a ToUnicode CMap; what is malformed is left out.
func (f *font) parse(cmap []byte) {
	f.chars = map[uint32]string{}

	for _, block := range cmapBlock.FindAllSubmatch(cmap, -1) {
		switch string(block[1]) {
		case "codespacerange":
			for _, m := range cmapPair.FindAllSubmatch(block[2], maxSpaces) {
				lo, n, ok := code(m[1])
				hi, _, okHi := code(m[2])
				if ok && okHi && len(f.spaces) < maxSpaces {
					f.spaces = append(f.spaces, codeRange{bytes: n, lo: lo, hi: hi})
				}
			}
		case "bfchar":
			for _, m := range cmapPair.FindAllSubmatch(block[2], -1) {
				if c, _, ok := code(m[1]); ok {
					f.chars[c] = string(utf16.Decode(units(m[2])))
				}
			}
		case "bfrange":
			for _, m := range cmapRange.FindAllSubmatch(block[2], -1) {
				lo, _, ok := code(m[1])
				hi, _, okHi := code(m[2])
				if !ok || !okHi {
					continue
				}

				r := codeRange{lo: lo, hi: hi, dst: units(m[3])}
				for _, text := range cmapText.FindAllSubmatch(m[4], -1) {
					r.list = append(r.list, string(utf16.Decode(units(text[1]))))
				}

				f.ranges = append(f.ranges, r)
			}
		}
	}

	slices.SortStableFunc(f.ranges, func(a, b codeRange) int { return cmp.Compare(a.lo, b.lo) })
}

// code is a code written in hex, with its length in bytes.
func code(digits []byte) (c uint32, n int, ok bool) {
	b := unhex(digits)
	if len(b) == 0 || len(b) > 4 {
		return 0, 0, false
	}

	return number(string(b)), len(b), true
}

func number(raw string) (n uint32) {
	for i := range len(raw) {
		n = n<<8 | uint32(raw[i])
	}

	return n
}

// units are the UTF-16 units written in hex.
func units(digits []byte) []uint16 {
	b := unhex(digits)
	// some producers write a character of one byte
	if len(b) == 1 {
		return []uint16{uint16(b[0])}
	}

	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
	}

	return u
}

func unhex(digits []byte) []byte {
	digits = bytes.Join(bytes.Fields(digits), nil)
	b := make([]byte, hex.DecodedLen(len(digits)))

	n, err := hex.Decode(b, digits)
	if err != nil {
		return nil
	}

	return b[:n]
}

// show writes the text of a string, or of the strings in an array.
func (f *font) show(b *strings.Builder, v pdf.Value) error {
	for i := range v.Len() {
		if err := f.show(b, v.Index(i)); err != nil {
			return err
		}
	}

	raw := v.RawString()

	if f.whole {
		b.WriteString(strings.ToValidUTF8(f.encoding.Decode(raw), noText))
		return nil
	}

	for len(raw) > 0 {
		n := f.next(raw)

		text, ok := f.known[raw[:n]]
		if !ok {
			text = f.text(raw[:n])
			f.known[raw[:n]] = text
		}

		b.WriteString(text)
		raw = raw[n:]

		// a code may stand for a text of any length
		if b.Len() > maxPageBytes {
			return ErrTooLarge
		}
	}

	return nil
}

// next is the length of the first code: one byte, or in a Type0 font what its ToUnicode declares.
func (f *font) next(raw string) int {
	if !f.twoByte {
		return 1
	}

	for n := 1; n <= min(4, len(raw)); n++ {
		c := number(raw[:n])
		for _, s := range f.spaces {
			if s.bytes == n && s.lo <= c && c <= s.hi {
				return n
			}
		}
	}

	return min(2, len(raw))
}

func (f *font) text(raw string) string {
	c := number(raw)
	if text, ok := f.chars[c]; ok {
		return text
	}

	// the last range that starts at or before the code
	i, _ := slices.BinarySearchFunc(f.ranges, c, func(r codeRange, c uint32) int {
		if r.lo <= c {
			return -1
		}

		return 1
	})
	if i > 0 && c <= f.ranges[i-1].hi {
		r, off := f.ranges[i-1], c-f.ranges[i-1].lo
		if int64(off) < int64(len(r.list)) {
			return r.list[off]
		}

		if len(r.dst) > 0 {
			dst := slices.Clone(r.dst)
			dst[len(dst)-1] += uint16(off & 0xFFFF)

			return string(utf16.Decode(dst))
		}
	}

	if f.encoding == nil {
		return noText
	}

	return strings.ToValidUTF8(f.encoding.Decode(raw), noText)
}
