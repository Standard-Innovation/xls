package xls

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

// strictSeeker refuses a seek past end-of-stream and leaves the offset where
// it was, the way the container reader under this package does.
type strictSeeker struct {
	*bytes.Reader
}

func (s strictSeeker) Seek(offset int64, whence int) (int64, error) {
	cur, _ := s.Reader.Seek(0, io.SeekCurrent)
	var target int64
	switch whence {
	case io.SeekStart:
		target = offset
	case io.SeekCurrent:
		target = cur + offset
	case io.SeekEnd:
		target = s.Reader.Size() + offset
	}
	if target < 0 || target > s.Reader.Size() {
		return cur, errors.New("seek out of range")
	}
	return s.Reader.Seek(target, io.SeekStart)
}

func appendRecord(buf *bytes.Buffer, id uint16, size uint16, payload ...interface{}) {
	binary.Write(buf, binary.LittleEndian, bof{Id: id, Size: size})
	for _, p := range payload {
		binary.Write(buf, binary.LittleEndian, p)
	}
}

func appendNumber(buf *bytes.Buffer, row uint16) {
	appendRecord(buf, 0x203, 14, NumberCol{Col: Col{RowB: row}, Float: 1})
}

// TestParse_SkipPastEndOfStream_EndsTheSheet covers a record whose declared
// size overruns the stream. The skip over it fails and leaves the offset in
// place; the records after it must not be read as if the skip had happened.
func TestParse_SkipPastEndOfStream_EndsTheSheet(t *testing.T) {
	var buf bytes.Buffer
	appendNumber(&buf, 1)

	var tail bytes.Buffer
	appendNumber(&tail, 3)
	appendRecord(&tail, 0xa, 0)

	// A record the sheet parser does not handle, declaring one byte more
	// than the stream holds after its header.
	appendRecord(&buf, 0x200, uint16(tail.Len()+1))
	buf.Write(tail.Bytes())

	ws := &WorkSheet{wb: new(WorkBook)}
	ws.parse(strictSeeker{bytes.NewReader(buf.Bytes())})

	if _, ok := ws.rows[1]; !ok {
		t.Errorf("the row parsed before the failed skip was dropped")
	}
	if _, ok := ws.rows[3]; ok {
		t.Errorf("a row was read from inside a record whose skip failed")
	}
	if ws.MaxRow != 1 {
		t.Errorf("max row %d, want 1", ws.MaxRow)
	}
	if !ws.parsed {
		t.Error("the sheet was left unparsed")
	}
}
