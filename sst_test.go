package xls

import (
	"bytes"
	"reflect"
	"testing"
	"unicode/utf16"
)

func sstWide(s string) []byte {
	var out []byte
	for _, u := range utf16.Encode([]rune(s)) {
		out = append(out, byte(u), byte(u>>8))
	}
	return out
}

func sstEntry(cch byte, flags byte, parts ...[]byte) []byte {
	out := []byte{cch, 0, flags}
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func decodeRecords(count uint32, records ...[]byte) []string {
	head := []byte{byte(count), 0, 0, 0, byte(count), 0, 0, 0}
	withHead := append([][]byte{append(head, records[0]...)}, records[1:]...)
	wb := &WorkBook{sstRecords: withHead}
	wb.decodeSST()
	return wb.sst
}

func TestDecodeSSTWidthSwitchesAtContinue(t *testing.T) {
	got := decodeRecords(2,
		sstEntry(7, 0, []byte("Test-")),
		append(append([]byte{1}, sstWide("\u03a9\u03a8")...), sstEntry(7, 1, sstWide("\u03a9\u03a8"))...),
		append([]byte{0}, []byte("-Test")...),
	)
	assertStrings(t, got, []string{"Test-\u03a9\u03a8", "\u03a9\u03a8-Test"})
}

func TestDecodeSSTRunsAndPhoneticCarryOnWithoutFlag(t *testing.T) {
	got := decodeRecords(2,
		sstEntry(4, 0x8, []byte{2, 0}, []byte("Test"), []byte{1, 2}),
		append([]byte{3, 4, 5, 6, 7, 8}, sstEntry(4, 0, []byte("Next"))...),
	)
	assertStrings(t, got, []string{"Test", "Next"})

	got = decodeRecords(2,
		sstEntry(4, 0x4, []byte{6, 0, 0, 0}, []byte("Test"), []byte{1, 2, 3}),
		append([]byte{4, 5, 6}, sstEntry(4, 0, []byte("Next"))...),
	)
	assertStrings(t, got, []string{"Test", "Next"})
}

func TestDecodeSSTBoundaryAfterHeaderStartsWithFlag(t *testing.T) {
	got := decodeRecords(1,
		sstEntry(4, 0),
		append([]byte{0}, []byte("Test")...),
	)
	assertStrings(t, got, []string{"Test"})
}

func assertStrings(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestParse_ExtSSTContinueIsNotCollectedAsSST(t *testing.T) {
	var stream bytes.Buffer
	sst := append([]byte{3, 0, 0, 0, 3, 0, 0, 0}, sstEntry(3, 0, []byte("One"))...)
	sst = append(sst, sstEntry(9, 0, []byte("Test-"))...)
	appendRecord(&stream, 0xfc, uint16(len(sst)), sst)
	appendRecord(&stream, 0x3c, 5, append([]byte{0}, []byte("-Two")...))
	appendRecord(&stream, 0xff, 4, []byte{0, 0, 0, 0})
	appendRecord(&stream, 0x3c, 7, sstEntry(4, 0, []byte("Leak"))[:7])

	wb := new(WorkBook)
	wb.Parse(bytes.NewReader(stream.Bytes()))

	assertStrings(t, wb.sst, []string{"One", "Test--Two", ""})
}

func TestDecodeSSTForgedCountIsCappedByRecordSize(t *testing.T) {
	head := []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	wb := &WorkBook{sstRecords: [][]byte{append(head, sstEntry(4, 0, []byte("Test"))...)}}
	wb.decodeSST()
	assertStrings(t, wb.sst, []string{"Test", ""})
}

func TestLabelsstCol_IndexBeyondTheTable_ReadsEmpty(t *testing.T) {
	head := []byte{3, 0, 0, 0, 3, 0, 0, 0}
	wb := &WorkBook{sstRecords: [][]byte{append(head, sstEntry(1, 0, []byte("A"))...)}}
	wb.decodeSST()

	for index, want := range map[uint32]string{0: "A", 2: "", 9: ""} {
		got := (&LabelsstCol{Sst: index}).String(wb)
		if len(got) != 1 || got[0] != want {
			t.Errorf("index %d: got %q, want %q", index, got, want)
		}
	}
	if got := (&LabelsstCol{Sst: 0}).String(new(WorkBook)); got[0] != "" {
		t.Errorf("no SST: got %q", got)
	}
}
