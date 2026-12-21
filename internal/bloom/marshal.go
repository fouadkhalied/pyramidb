package bloom

import (
	"encoding/binary"
	"hash/crc32"
)

// Byte layout, little-endian:
//
//	| 4B k | 8B m | m/8 bytes: the bit array as 64-bit words | 4B crc32 of everything before it |
//
// The checksum is part of the encoding because one flipped bit could turn a
// "maybe" into a "no" and make a key that exists look missing, with no error
// anywhere. Unmarshal therefore refuses any bytes that do not match it.
const (
	headerLen = 4 + 8
	crcLen    = 4
)

// Marshal encodes the filter.
func (bf *BloomFilter) Marshal() []byte {
	b := make([]byte, 0, headerLen+len(bf.bits)*8+crcLen)
	b = binary.LittleEndian.AppendUint32(b, bf.k)
	b = binary.LittleEndian.AppendUint64(b, bf.m)
	for _, w := range bf.bits {
		b = binary.LittleEndian.AppendUint64(b, w)
	}
	return binary.LittleEndian.AppendUint32(b, crc32.ChecksumIEEE(b))
}

// Unmarshal decodes a filter. It validates every field BEFORE allocating, so
// damaged input is an error and never a panic or a huge allocation.
func Unmarshal(data []byte) (*BloomFilter, error) {
	if len(data) < headerLen+crcLen {
		return nil, ErrCorrupt
	}
	payload := data[:len(data)-crcLen]
	if crc32.ChecksumIEEE(payload) != binary.LittleEndian.Uint32(data[len(data)-crcLen:]) {
		return nil, ErrCorrupt
	}

	k := binary.LittleEndian.Uint32(payload)
	m := binary.LittleEndian.Uint64(payload[4:])
	if k < 1 || k > maxK || m < minBits || m%64 != 0 {
		return nil, ErrCorrupt
	}
	body := payload[headerLen:]
	// The array size comes from the real input length, never from m alone: a damaged
	// m cannot make us allocate more than we were given.
	if uint64(len(body)) != m/8 {
		return nil, ErrCorrupt
	}
	words := make([]uint64, m/64)
	for i := range words {
		words[i] = binary.LittleEndian.Uint64(body[i*8:])
	}
	return &BloomFilter{bits: words, m: m, k: k}, nil
}
