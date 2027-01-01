package main

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"strings"
	"testing"
)

func flate(s string) string {
	var b bytes.Buffer
	w := zlib.NewWriter(&b)
	w.Write([]byte(s))
	w.Close()
	return b.String()
}

func testPDF(font, content string) []byte {
	cmap := "1 begincodespacerange <0000> <ffff> endcodespacerange\n2 beginbfchar <0001> <C5F0> <0002> <CC28> endbfchar\n1 beginbfrange <0010> <0012> <0041> endbfrange"
	stream := func(n int, body string) string {
		z := flate(body)
		return fmt.Sprintf("%d 0 obj\n<< /Length %d /Filter /FlateDecode >>\nstream\n%s\nendstream\nendobj\n", n, len(z), z)
	}
	return []byte("%PDF-1.7\n1 0 obj << /Type /Catalog /Pages 2 0 R >> endobj\n" +
		"2 0 obj << /Type /Pages /Kids [3 0 R] /Count 1 /Resources << /Font << /F1 4 0 R >> >> >> endobj\n" +
		"3 0 obj << /Type /Page /Parent 2 0 R /Contents 5 0 R >> endobj\n" +
		"4 0 obj " + font + " endobj\n" + stream(5, content) + stream(6, cmap))
}

func TestPDFText(t *testing.T) {
	pages, err := pdfPages(testPDF("<< /Type /Font /Subtype /Type0 /ToUnicode 6 0 R >>", "BT /F1 12 Tf 10 700 Td <00010002> Tj 0 -14 Td [<0010> -300 <00110012>] TJ ET"))
	if err != nil || len(pages) != 1 || pages[0] != "연차\nA BC" {
		t.Fatalf("%q %v", pages, err)
	}
	pages, err = pdfPages(testPDF("<< /Type /Font /Subtype /Type1 >>", `BT /F1 12 Tf 1 0 0 1 10 700 Tm (Hello \(PDF\)) Tj T* (next) Tj ET`))
	if err != nil || pages[0] != "Hello (PDF)\nnext" {
		t.Fatalf("%q %v", pages, err)
	}
}

func TestPDFRefuses(t *testing.T) {
	for name, data := range map[string][]byte{
		"not a pdf": []byte("hello"),
		"locked":    append(testPDF("<< >>", ""), "trailer << /Encrypt 9 0 R >>"...),
		"scan":      testPDF("<< >>", "q 1 0 0 1 0 0 cm /Im1 Do Q"),
		"no table":  testPDF("<< /Type /Font /Subtype /Type0 >>", "BT /F1 12 Tf <00010002> Tj ET"),
	} {
		if pages, err := pdfPages(data); err == nil {
			t.Error(name, pages)
		}
	}
	// A cut file is an error or less text, never a crash.
	whole := testPDF("<< /Type /Font /Subtype /Type1 >>", "BT /F1 1 Tf (x) Tj ET")
	for n := range len(whole) {
		pdfPages(whole[:n])
	}
	pdfPages([]byte("%PDF " + strings.Repeat("1 0 obj [", 5000)))
}
