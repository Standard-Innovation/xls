package xls

import (
	"bytes"
	"encoding/binary"
	"unicode/utf16"
)

type SstInfo struct {
	Total uint32
	Count uint32
}

const (
	sstFlagUTF16    = 0x1
	sstFlagPhonetic = 0x4
	sstFlagRichText = 0x8
	// minSSTEntrySize is the smallest an entry can be: a count and a flag byte.
	minSSTEntrySize = 3
)

// sstReader reads across the SST record and the CONTINUE records that follow
// it as one byte stream, while still seeing the record boundaries: a string
// whose characters carry on in the next record opens that record with a fresh
// width flag, but rich-text runs and phonetic data carry on with no flag.
type sstReader struct {
	records [][]byte
	index   int
	pos     int
}

func (r *sstReader) available() int {
	for r.index < len(r.records) && r.pos >= len(r.records[r.index]) {
		r.index++
		r.pos = 0
	}
	if r.index >= len(r.records) {
		return 0
	}
	return len(r.records[r.index]) - r.pos
}

func (r *sstReader) remaining() uint64 {
	var n uint64
	for i := r.index; i < len(r.records); i++ {
		n += uint64(len(r.records[i]))
	}
	return n - uint64(r.pos)
}

func (r *sstReader) take(n int) []byte {
	out := r.records[r.index][r.pos : r.pos+n]
	r.pos += n
	return out
}

func (r *sstReader) readByte() (byte, bool) {
	if r.available() == 0 {
		return 0, false
	}
	return r.take(1)[0], true
}

func (r *sstReader) readUint16() (uint16, bool) {
	lo, ok := r.readByte()
	if !ok {
		return 0, false
	}
	hi, ok := r.readByte()
	if !ok {
		return 0, false
	}
	return uint16(lo) | uint16(hi)<<8, true
}

func (r *sstReader) readUint32() (uint32, bool) {
	lo, ok := r.readUint16()
	if !ok {
		return 0, false
	}
	hi, ok := r.readUint16()
	if !ok {
		return 0, false
	}
	return uint32(lo) | uint32(hi)<<16, true
}

func (r *sstReader) skip(n uint64) bool {
	for n > 0 {
		avail := r.available()
		if avail == 0 {
			return false
		}
		step := uint64(avail)
		if n < step {
			step = n
		}
		r.take(int(step))
		n -= step
	}
	return true
}

func (r *sstReader) readChars(count int, wide bool) ([]uint16, bool) {
	units := make([]uint16, 0, count)
	for len(units) < count {
		record := r.index
		avail := r.available()
		if avail == 0 {
			return units, false
		}
		if r.index != record {
			flag, _ := r.readByte()
			wide = flag&sstFlagUTF16 != 0
			continue
		}
		width := 1
		if wide {
			width = 2
		}
		n := avail / width
		if n > count-len(units) {
			n = count - len(units)
		}
		if n == 0 {
			return units, false
		}
		chunk := r.take(n * width)
		for i := 0; i < n; i++ {
			if wide {
				units = append(units, binary.LittleEndian.Uint16(chunk[2*i:]))
			} else {
				units = append(units, uint16(chunk[i]))
			}
		}
	}
	return units, true
}

func (r *sstReader) readString() (string, bool) {
	count, ok := r.readUint16()
	if !ok {
		return "", false
	}
	flags, ok := r.readByte()
	if !ok {
		return "", false
	}
	var runs uint16
	var phoneticSize uint32
	if flags&sstFlagRichText != 0 {
		if runs, ok = r.readUint16(); !ok {
			return "", false
		}
	}
	if flags&sstFlagPhonetic != 0 {
		if phoneticSize, ok = r.readUint32(); !ok {
			return "", false
		}
	}
	units, ok := r.readChars(int(count), flags&sstFlagUTF16 != 0)
	text := string(utf16.Decode(units))
	if !ok {
		return text, false
	}
	return text, r.skip(uint64(runs)*4 + uint64(phoneticSize))
}

func (w *WorkBook) decodeSST() {
	headerSize := binary.Size(SstInfo{})
	if len(w.sstRecords) == 0 || len(w.sstRecords[0]) < headerSize {
		return
	}
	var info SstInfo
	binary.Read(bytes.NewReader(w.sstRecords[0]), binary.LittleEndian, &info)
	r := &sstReader{records: w.sstRecords}
	r.take(headerSize)
	w.sst = make([]string, min(uint64(info.Count), r.remaining()/minSSTEntrySize))
	for i := range w.sst {
		text, ok := r.readString()
		w.sst[i] = text
		if !ok {
			break
		}
	}
	w.sstRecords = nil
}
