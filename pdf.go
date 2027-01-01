package main

// A small reader for the text of a PDF, so that no outside library is needed.
// It follows pages, their fonts and the ToUnicode table of each font. Scanned
// pages, locked files and fonts without a table give an error, not garbage.

import (
	"bytes"
	"compress/zlib"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
)

type pdfName string
type pdfRef int
type pdfDict map[pdfName]any
type pdfOp string // an operator or keyword

type pdfObject struct {
	value  any
	stream []byte // still compressed
}

type pdfLexer struct {
	data  []byte
	at    int
	depth int
}

const pdfDelimiters = "()<>[]{}/%"

func pdfSpace(c byte) bool { return c == 0 || c == 9 || c == 10 || c == 12 || c == 13 || c == 32 }

func (l *pdfLexer) skip() {
	for l.at < len(l.data) {
		if c := l.data[l.at]; pdfSpace(c) {
			l.at++
		} else if c == '%' {
			for l.at < len(l.data) && l.data[l.at] != '\n' && l.data[l.at] != '\r' {
				l.at++
			}
		} else {
			return
		}
	}
}

func (l *pdfLexer) word() string {
	from := l.at
	for l.at < len(l.data) && !pdfSpace(l.data[l.at]) && !strings.ContainsRune(pdfDelimiters, rune(l.data[l.at])) {
		l.at++
	}
	return string(l.data[from:l.at])
}

// next reads one value; ok is false at the end.
func (l *pdfLexer) next() (any, bool) {
	l.skip()
	if l.at >= len(l.data) {
		return nil, false
	}
	switch c := l.data[l.at]; c {
	case '/':
		l.at++
		return pdfName(l.word()), true
	case '(':
		return l.text(), true
	case '[':
		l.at++
		return l.list("]"), true
	case '<':
		if l.at+1 < len(l.data) && l.data[l.at+1] == '<' {
			l.at += 2
			items := l.list(">>")
			d := pdfDict{}
			for i := 0; i+1 < len(items); i += 2 {
				if k, ok := items[i].(pdfName); ok {
					d[k] = items[i+1]
				}
			}
			return d, true
		}
		l.at++
		digits := []byte{}
		for l.at < len(l.data) && l.data[l.at] != '>' {
			if !pdfSpace(l.data[l.at]) {
				digits = append(digits, l.data[l.at])
			}
			l.at++
		}
		l.at++
		if len(digits)%2 == 1 {
			digits = append(digits, '0')
		}
		out := make([]byte, 0, len(digits)/2)
		for i := 0; i+1 < len(digits); i += 2 {
			v, _ := strconv.ParseUint(string(digits[i:i+2]), 16, 8)
			out = append(out, byte(v))
		}
		return out, true
	case ']', '{', '}', ')':
		l.at++
		return pdfOp(c), true
	case '>':
		if l.at+1 < len(l.data) && l.data[l.at+1] == '>' {
			l.at += 2
			return pdfOp(">>"), true
		}
		l.at++
		return pdfOp(">"), true
	}
	w := l.word()
	if w == "" {
		l.at++
		return pdfOp(""), true
	}
	if n, err := strconv.ParseFloat(w, 64); err == nil {
		return n, true
	}
	return pdfOp(w), true
}

// list reads values up to its end mark and folds "n 0 R" into a reference.
func (l *pdfLexer) list(end string) []any {
	out := []any{}
	if l.depth++; l.depth > 40 {
		l.at = len(l.data)
	}
	defer func() { l.depth-- }()
	for {
		v, ok := l.next()
		if !ok || v == pdfOp(end) {
			return out
		}
		if v == pdfOp("R") && len(out) >= 2 {
			if n, ok := out[len(out)-2].(float64); ok {
				out = append(out[:len(out)-2], pdfRef(int(n)))
				continue
			}
		}
		out = append(out, v)
	}
}

// text reads a literal string with its escapes.
func (l *pdfLexer) text() []byte {
	out, open := []byte{}, 0
	for l.at < len(l.data) {
		c := l.data[l.at]
		l.at++
		switch c {
		case '(':
			if open++; open == 1 {
				continue
			}
		case ')':
			if open--; open == 0 {
				return out
			}
		case '\\':
			if l.at >= len(l.data) {
				return out
			}
			c = l.data[l.at]
			l.at++
			switch {
			case c == 'n':
				c = '\n'
			case c == 'r':
				c = '\r'
			case c == 't':
				c = '\t'
			case c == '\r' || c == '\n':
				if c == '\r' && l.at < len(l.data) && l.data[l.at] == '\n' {
					l.at++
				}
				continue
			case c >= '0' && c <= '7':
				v := int(c - '0')
				for range 2 {
					if l.at < len(l.data) && l.data[l.at] >= '0' && l.data[l.at] <= '7' {
						v = v*8 + int(l.data[l.at]-'0')
						l.at++
					}
				}
				c = byte(v)
			}
		}
		out = append(out, c)
	}
	return out
}

type pdfFile struct {
	objects map[int]pdfObject
	budget  int // bytes that may still be unpacked
	fonts   map[pdfRef]*pdfFont
}

var pdfObjectStart = regexp.MustCompile(`(\d+)[\x00\t\n\f\r ]+\d+[\x00\t\n\f\r ]+obj\b`)

func (f *pdfFile) resolve(v any) any {
	for range 10 {
		ref, ok := v.(pdfRef)
		if !ok {
			return v
		}
		v = f.objects[int(ref)].value
	}
	return nil
}

func (f *pdfFile) dict(v any) pdfDict {
	d, _ := f.resolve(v).(pdfDict)
	return d
}

func (f *pdfFile) unpack(o pdfObject) []byte {
	data := o.stream
	d, _ := o.value.(pdfDict)
	filters, ok := f.resolve(d["Filter"]).([]any)
	if !ok && d["Filter"] != nil {
		filters = []any{f.resolve(d["Filter"])}
	}
	for _, filter := range filters {
		if f.resolve(filter) != pdfName("FlateDecode") {
			return nil
		}
		r, err := zlib.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil
		}
		// A damaged tail still leaves the text before it.
		data, _ = io.ReadAll(io.LimitReader(r, int64(f.budget)))
		f.budget -= len(data)
	}
	return data
}

func parsePDF(data []byte) (*pdfFile, error) {
	if !bytes.HasPrefix(bytes.TrimLeft(data, "\x00\t\n\r \xef\xbb\xbf"), []byte("%PDF")) {
		return nil, errors.New("PDF 파일이 아닙니다")
	}
	f := &pdfFile{objects: map[int]pdfObject{}, budget: 128 << 20, fonts: map[pdfRef]*pdfFont{}}
	// Objects are found where they stand, so a broken index does not matter, and a
	// later definition replaces an earlier one, as updates to a file do.
	for at := 0; at < len(data); {
		m := pdfObjectStart.FindSubmatchIndex(data[at:])
		if m == nil {
			break
		}
		number, _ := strconv.Atoi(string(data[at+m[2] : at+m[3]]))
		l := &pdfLexer{data: data, at: at + m[1]}
		value, _ := l.next()
		o := pdfObject{value: value}
		l.skip()
		// A cut value can leave the position past the end.
		l.at = min(l.at, len(data))
		if bytes.HasPrefix(data[l.at:], []byte("stream")) {
			from := l.at + len("stream")
			if from < len(data) && data[from] == '\r' {
				from++
			}
			if from < len(data) && data[from] == '\n' {
				from++
			}
			end := bytes.Index(data[from:], []byte("endstream"))
			if end < 0 {
				break
			}
			o.stream, l.at = data[from:from+end], from+end
		}
		f.objects[number] = o
		at = max(l.at, at+m[1])
	}
	if bytes.Contains(data, []byte("/Encrypt")) {
		return nil, errors.New("암호가 걸린 PDF는 읽을 수 없습니다")
	}
	// Newer files pack many objects into one stream.
	packed := []pdfObject{}
	for _, o := range f.objects {
		if d, ok := o.value.(pdfDict); ok && d["Type"] == pdfName("ObjStm") {
			packed = append(packed, o)
		}
	}
	for _, o := range packed {
		d := o.value.(pdfDict)
		body := f.unpack(o)
		count, _ := f.resolve(d["N"]).(float64)
		first, _ := f.resolve(d["First"]).(float64)
		head := &pdfLexer{data: body}
		for range min(int(count), 100000) {
			number, _ := head.next()
			offset, ok := head.next()
			n, a := number.(float64)
			p, b := offset.(float64)
			if !ok || !a || !b || int(first+p) < 0 || int(first+p) >= len(body) {
				break
			}
			if _, exists := f.objects[int(n)]; !exists {
				value, _ := (&pdfLexer{data: body, at: int(first + p)}).next()
				f.objects[int(n)] = pdfObject{value: value}
			}
		}
	}
	return f, nil
}

type pdfFont struct {
	table map[uint32]string
	width int // bytes per character code
}

func pdfCode(b []byte) uint32 {
	var v uint32
	for _, c := range b {
		v = v<<8 | uint32(c)
	}
	return v
}

func pdfUnicode(b []byte) string {
	u := []uint16{}
	for i := 0; i+1 < len(b); i += 2 {
		u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
	}
	return string(utf16.Decode(u))
}

// readCMap takes the code-to-text pairs of a ToUnicode table.
func readCMap(data []byte, font *pdfFont) {
	l := &pdfLexer{data: data}
	items := []any{}
	for {
		v, ok := l.next()
		if !ok || len(font.table) > 200000 {
			return
		}
		op, isOp := v.(pdfOp)
		if !isOp {
			items = append(items, v)
			continue
		}
		switch op {
		case "endcodespacerange":
			if len(items) > 0 {
				if b, ok := items[0].([]byte); ok && len(b) > 0 {
					font.width = min(len(b), 2)
				}
			}
		case "endbfchar":
			for i := 0; i+1 < len(items); i += 2 {
				from, a := items[i].([]byte)
				to, b := items[i+1].([]byte)
				if a && b {
					font.table[pdfCode(from)] = pdfUnicode(to)
				}
			}
		case "endbfrange":
			for i := 0; i+2 < len(items); i += 3 {
				lo, a := items[i].([]byte)
				hi, b := items[i+1].([]byte)
				if !a || !b || pdfCode(hi) < pdfCode(lo) || pdfCode(hi)-pdfCode(lo) > 65535 {
					continue
				}
				for n := range pdfCode(hi) - pdfCode(lo) + 1 {
					switch to := items[i+2].(type) {
					case []byte:
						r := []rune(pdfUnicode(to))
						if len(r) > 0 {
							r[len(r)-1] += rune(n)
							font.table[pdfCode(lo)+n] = string(r)
						}
					case []any:
						if int(n) < len(to) {
							if b, ok := to[n].([]byte); ok {
								font.table[pdfCode(lo)+n] = pdfUnicode(b)
							}
						}
					}
				}
			}
		}
		items = items[:0]
	}
}

func (f *pdfFile) font(v any) *pdfFont {
	ref, isRef := v.(pdfRef)
	if known := f.fonts[ref]; isRef && known != nil {
		return known
	}
	d := f.dict(v)
	font := &pdfFont{width: 1}
	if d["Subtype"] == pdfName("Type0") {
		font.width = 2
	}
	if to, ok := d["ToUnicode"].(pdfRef); ok {
		font.table = map[uint32]string{}
		readCMap(f.unpack(f.objects[int(to)]), font)
	}
	if isRef {
		f.fonts[ref] = font
	}
	return font
}

func (font *pdfFont) decode(b []byte, out *strings.Builder) {
	width := 1
	if font != nil {
		width = font.width
	}
	for i := 0; i+width <= len(b); i += width {
		code := pdfCode(b[i : i+width])
		switch {
		case font != nil && font.table != nil:
			if s, ok := font.table[code]; ok {
				out.WriteString(s)
			} else {
				out.WriteRune(unicode.ReplacementChar)
			}
		case width == 1 && code >= 32:
			// A simple font without a table is read as Latin text.
			out.WriteRune(rune(code))
		default:
			out.WriteRune(unicode.ReplacementChar)
		}
	}
}

func newline(out *strings.Builder) {
	if s := out.String(); s != "" && !strings.HasSuffix(s, "\n") {
		out.WriteByte('\n')
	}
}

// draw follows the text operators of a content stream.
func (f *pdfFile) draw(content []byte, resources pdfDict, out *strings.Builder, depth int) {
	l := &pdfLexer{data: content}
	args := []any{}
	var font *pdfFont
	y := 0.0
	number := func(i int) float64 {
		if i >= 0 && i < len(args) {
			n, _ := args[i].(float64)
			return n
		}
		return 0
	}
	last := func() []byte {
		if len(args) == 0 {
			return nil
		}
		b, _ := args[len(args)-1].([]byte)
		return b
	}
	for out.Len() < 2<<20 {
		v, ok := l.next()
		if !ok {
			return
		}
		op, isOp := v.(pdfOp)
		if !isOp {
			if len(args) < 64 {
				args = append(args, v)
			}
			continue
		}
		switch op {
		case "Tf":
			if len(args) >= 2 {
				name, _ := args[len(args)-2].(pdfName)
				font = f.font(f.dict(resources["Font"])[name])
			}
		case "Tj":
			font.decode(last(), out)
		case "'", "\"":
			newline(out)
			font.decode(last(), out)
		case "TJ":
			if len(args) > 0 {
				items, _ := args[len(args)-1].([]any)
				for _, item := range items {
					switch item := item.(type) {
					case []byte:
						font.decode(item, out)
					case float64:
						// A wide gap stands for a space.
						if item < -200 && !strings.HasSuffix(out.String(), " ") {
							out.WriteByte(' ')
						}
					}
				}
			}
		case "Td", "TD":
			if number(len(args)-1) != 0 {
				y += number(len(args) - 1)
				newline(out)
			}
		case "T*":
			newline(out)
		case "Tm":
			if next := number(len(args) - 1); next != y {
				y = next
				newline(out)
			}
		case "BT":
			y = 0
		case "ET":
			newline(out)
		case "BI":
			// Skip the bytes of a picture placed inside the stream.
			if end := bytes.Index(content[l.at:], []byte("\nEI")); end >= 0 {
				l.at += end + 3
			}
		case "Do":
			if len(args) > 0 && depth < 4 {
				name, _ := args[len(args)-1].(pdfName)
				if ref, ok := f.dict(resources["XObject"])[name].(pdfRef); ok {
					o := f.objects[int(ref)]
					d, _ := o.value.(pdfDict)
					if d["Subtype"] == pdfName("Form") {
						inner := f.dict(d["Resources"])
						if inner == nil {
							inner = resources
						}
						f.draw(f.unpack(o), inner, out, depth+1)
					}
				}
			}
		}
		args = args[:0]
	}
}

// pdfPages returns the text of each page in reading order.
func pdfPages(data []byte) ([]string, error) {
	f, err := parsePDF(data)
	if err != nil {
		return nil, err
	}
	var root any
	for _, o := range f.objects {
		if d, ok := o.value.(pdfDict); ok && d["Type"] == pdfName("Catalog") {
			root = d["Pages"]
			break
		}
	}
	pages, total, seen := []string{}, 0, map[pdfRef]bool{}
	var walk func(v any, resources pdfDict, depth int)
	walk = func(v any, resources pdfDict, depth int) {
		if ref, ok := v.(pdfRef); ok {
			if seen[ref] {
				return
			}
			seen[ref] = true
		}
		d := f.dict(v)
		if d == nil || depth > 30 || len(pages) >= 2000 || total > 2<<20 {
			return
		}
		if own := f.dict(d["Resources"]); own != nil {
			resources = own
		}
		if kids, ok := f.resolve(d["Kids"]).([]any); ok {
			for _, kid := range kids {
				walk(kid, resources, depth+1)
			}
			return
		}
		contents, ok := f.resolve(d["Contents"]).([]any)
		if !ok {
			contents = []any{d["Contents"]}
		}
		body := []byte{}
		for _, c := range contents {
			if ref, ok := c.(pdfRef); ok {
				body = append(append(body, f.unpack(f.objects[int(ref)])...), '\n')
			}
		}
		var out strings.Builder
		f.draw(body, resources, &out, 0)
		pages, total = append(pages, strings.TrimSpace(out.String())), total+out.Len()
	}
	walk(root, nil, 0)
	letters, unknown := 0, 0
	for _, page := range pages {
		for _, r := range page {
			switch {
			case r == unicode.ReplacementChar || (unicode.IsControl(r) && r != '\n' && r != '\t'):
				unknown++
			case !unicode.IsSpace(r):
				letters++
			}
		}
	}
	if letters == 0 && unknown == 0 {
		return nil, errors.New("글자가 없는 PDF입니다. 스캔한 그림은 읽지 못합니다")
	}
	if unknown*5 > letters {
		return nil, errors.New("이 PDF의 글꼴은 글자로 바꿀 수 없습니다")
	}
	return pages, nil
}

const pdfLimit = 20 << 20

func pdfAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || r.Header.Get("Content-Type") != "application/pdf" || r.Header.Get("Origin") != "http://"+addr {
		w.WriteHeader(403)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, pdfLimit))
	if err != nil {
		http.Error(w, "20MB 이하의 PDF만 읽습니다", 413)
		return
	}
	pages, err := func() (pages []string, err error) {
		// A damaged file must not take the program down.
		defer func() {
			if recover() != nil {
				err = errors.New("PDF를 읽지 못했습니다")
			}
		}()
		return pdfPages(data)
	}()
	if err != nil {
		http.Error(w, err.Error(), 422)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"pages": pages})
}
