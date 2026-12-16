package xls

import (
	"bytes"
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

var urlMonikerGUID = []byte{0xE0, 0xC9, 0xEA, 0x79, 0xF9, 0xBA, 0xCE, 0x11, 0x8C, 0x82, 0x00, 0xAA, 0x00, 0x4B, 0xA9, 0x0B}

func appendURLHyperlink(buf *bytes.Buffer, moniker []byte) {
	var rec bytes.Buffer
	binary.Write(&rec, binary.LittleEndian, CellRange{})
	rec.Write(make([]byte, 20))
	binary.Write(&rec, binary.LittleEndian, uint32(0x1))
	rec.Write(urlMonikerGUID)
	binary.Write(&rec, binary.LittleEndian, uint32(len(moniker)))
	rec.Write(moniker)
	appendRecord(buf, 0x1b8, uint16(rec.Len()), rec.Bytes())
}

func utf16Z(s string) []byte {
	var out []byte
	for _, u := range utf16.Encode([]rune(s + "\x00")) {
		out = append(out, byte(u), byte(u>>8))
	}
	return out
}

func parsedHyperlink(t *testing.T, moniker []byte) *HyperLink {
	t.Helper()
	var buf bytes.Buffer
	appendURLHyperlink(&buf, moniker)
	appendRecord(&buf, 0xa, 0)

	ws := &WorkSheet{wb: new(WorkBook)}
	ws.parse(bytes.NewReader(buf.Bytes()))

	hy, ok := ws.rows[0].cols[0].(*HyperLink)
	if !ok {
		t.Fatalf("no hyperlink parsed")
	}
	return hy
}

func TestParse_URLHyperlinkStopsAtItsTerminator(t *testing.T) {
	moniker := append(utf16Z("http://test.example/a"), utf16Z("trailing")...)
	if got := parsedHyperlink(t, moniker).Url; got != "http://test.example/a" {
		t.Errorf("url %q", got)
	}
}

func TestParse_URLHyperlinkWithShortMonikerDoesNotPanic(t *testing.T) {
	for _, moniker := range [][]byte{nil, {0}} {
		if got := parsedHyperlink(t, moniker).Url; got != "" {
			t.Errorf("url %q, want empty", got)
		}
	}
}
