package bloom

import (
	"encoding/binary"
	"hash/crc32"
	"math"
)

const (
	magic        uint32 = 0x424C4D31 // "BLM1"
	headerSize          = 4 + 8 + 4
	checksumSize        = 4
)

// Marshal serializes the Bloom filter with a CRC32 checksum.
func (bf *BloomFilter) Marshal() []byte {
	size := headerSize + len(bf.bits)*8 + checksumSize
	buf := make([]byte, 0, size)

	buf = binary.LittleEndian.AppendUint32(buf, magic)
	buf = binary.LittleEndian.AppendUint64(buf, bf.m)
	buf = binary.LittleEndian.AppendUint32(buf, bf.k)

	for _, word := range bf.bits {
		buf = binary.LittleEndian.AppendUint64(buf, word)
	}

	checksum := crc32.ChecksumIEEE(buf)
	buf = binary.LittleEndian.AppendUint32(buf, checksum)

	return buf
}

// Unmarshal reconstructs a Bloom filter and verifies its checksum.
func Unmarshal(data []byte) (*BloomFilter, error) {
	if len(data) < headerSize+checksumSize {
		return nil, ErrCorrupt
	}

	// Separate the stored checksum from the data.
	payload := data[:len(data)-checksumSize]
	storedCRC := binary.LittleEndian.Uint32(data[len(data)-checksumSize:])

	// Verify the checksum.
	if crc32.ChecksumIEEE(payload) != storedCRC {
		return nil, ErrCorrupt
	}

	// Verify the format.
	if binary.LittleEndian.Uint32(payload[:4]) != magic {
		return nil, ErrCorrupt
	}

	m := binary.LittleEndian.Uint64(payload[4:12])
	k := binary.LittleEndian.Uint32(payload[12:16])

	// Validate the filter dimensions.
	if m < minBits || m%64 != 0 || k < 1 || k > maxK {
		return nil, ErrCorrupt
	}

	wordCount := m / 64
	if wordCount > uint64((math.MaxInt-headerSize)/8) {
		return nil, ErrCorrupt
	}

	expectedSize := headerSize + int(wordCount)*8
	if len(payload) != expectedSize {
		return nil, ErrCorrupt
	}

	bits := make([]uint64, int(wordCount))
	offset := headerSize

	for i := range bits {
		bits[i] = binary.LittleEndian.Uint64(payload[offset:])
		offset += 8
	}

	return &BloomFilter{
		bits: bits,
		m:    m,
		k:    k,
	}, nil
}
