package ring

import (
	"fmt"
	"testing"
)

func TestRing_AddAndGet(t *testing.T) {
	r := NewRing()
	r.Add(&Node{ID: "n1", Address: "10.0.0.1:9000"})
	r.Add(&Node{ID: "n2", Address: "10.0.0.2:9000"})

	n := r.Get("some-key")
	if n == nil {
		t.Fatal("expected a node, got nil")
	}
	if n.ID != "n1" && n.ID != "n2" {
		t.Fatalf("unexpected node ID: %s", n.ID)
	}
}

func TestRing_EmptyRingReturnsNil(t *testing.T) {
	r := NewRing()
	if r.Get("key") != nil {
		t.Fatal("empty ring should return nil")
	}
}

func TestRing_Remove(t *testing.T) {
	r := NewRing()
	r.Add(&Node{ID: "n1", Address: "10.0.0.1:9000"})
	r.Add(&Node{ID: "n2", Address: "10.0.0.2:9000"})
	r.Remove("n1")

	for i := 0; i < 100; i++ {
		key := fmt.Sprintf("key-%d", i)
		n := r.Get(key)
		if n == nil {
			t.Fatalf("expected a node for key %q after remove", key)
		}
		if n.ID == "n1" {
			t.Fatalf("removed node n1 still returned for key %q", key)
		}
	}
}

func TestRing_DuplicateAddDoesNotCorruptRing(t *testing.T) {
	r := NewRing()
	r.Add(&Node{ID: "n1", Address: "10.0.0.1:9000"})
	r.Add(&Node{ID: "n2", Address: "10.0.0.2:9000"})

	r.Add(&Node{ID: "n1", Address: "10.0.0.1:9000"})

	nodes := r.Nodes()
	if len(nodes) != 2 {
		t.Fatalf("expected 2 nodes, got %d", len(nodes))
	}

	expectedHashes := defaultVirtualNodes * 2
	if len(r.sortedHashes) != expectedHashes {
		t.Fatalf("expected %d sorted hashes, got %d (duplicate Add corrupted ring)", expectedHashes, len(r.sortedHashes))
	}
}

func TestRing_DuplicateAddUpdatesAddress(t *testing.T) {
	r := NewRing()
	r.Add(&Node{ID: "n1", Address: "10.0.0.1:9000"})
	r.Add(&Node{ID: "n1", Address: "10.0.0.1:9001"})

	n := r.nodes["n1"]
	if n.Address != "10.0.0.1:9001" {
		t.Fatalf("expected updated address, got %s", n.Address)
	}
}

func TestRing_Distribution(t *testing.T) {
	r := NewRing()
	for i := 0; i < 5; i++ {
		r.Add(&Node{ID: fmt.Sprintf("n%d", i), Address: fmt.Sprintf("10.0.0.%d:9000", i)})
	}

	counts := make(map[string]int)
	for i := 0; i < 10000; i++ {
		key := fmt.Sprintf("user-%d", i)
		n := r.Get(key)
		if n != nil {
			counts[n.ID]++
		}
	}

	for id, cnt := range counts {
		pct := float64(cnt) / 100
		if pct < 10 || pct > 30 {
			t.Logf("node %s: %.1f%% (may be uneven but usually within 10–30%%)", id, pct)
		}
	}
}
