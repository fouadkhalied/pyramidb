package bloom

import (
	"testing"
)

func TestMarshalUnmarshal(t *testing.T) {
	original := New(100, 10)
	original.Add([]byte("hello"))
	original.Add([]byte("world"))

	data := original.Marshal()

	restored, err := Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}

	if !restored.MayContain([]byte("hello")) {
		t.Fatal("restored filter should contain hello")
	}

	if !restored.MayContain([]byte("world")) {
		t.Fatal("restored filter should contain world")
	}

	if restored.m != original.m || restored.k != original.k {
		t.Fatal("restored filter has different dimensions")
	}
}

func TestUnmarshalCorruptChecksum(t *testing.T) {
	bf := New(10, 10)
	data := bf.Marshal()

	data[5] ^= 0xFF

	_, err := Unmarshal(data)
	if err == nil {
		t.Fatal("expected checksum error")
	}
}