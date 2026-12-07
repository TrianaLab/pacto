package boundedmap

import "testing"

func TestMap(t *testing.T) {
	var nilMap *Map[string, int]
	nilMap.Put("a", 1, 2)
	if _, ok := nilMap.Get("a"); ok {
		t.Fatal("a nil map kept a value")
	}
	var m Map[string, int]
	if _, ok := m.Get("a"); ok {
		t.Fatal("an empty map has a value")
	}
	m.Put("a", 1, 2)
	m.Put("a", 2, 2) // a replaced key does not grow the map
	m.Put("b", 3, 2)
	if v, ok := m.Get("a"); !ok || v != 2 {
		t.Fatalf("a = %d %v", v, ok)
	}
	m.Put("c", 4, 2) // full: cleared whole first
	if _, ok := m.Get("a"); ok {
		t.Fatal("a full map kept its entries")
	}
	if v, ok := m.Get("c"); !ok || v != 4 {
		t.Fatalf("c = %d %v", v, ok)
	}
}
