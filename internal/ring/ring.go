package ring

import (
	"hash/fnv"
	"sort"
	"strconv"
	"sync"
)

const defaultVirtualNodes = 150

type Node struct {
	ID      string `json:"id"`
	Address string `json:"address"`
}

type Ring struct {
	mu           sync.RWMutex
	nodes        map[string]*Node
	sortedHashes []uint32
	hashToNodeID map[uint32]string
	virtualNodes int
}

func NewRing() *Ring {
	return &Ring{
		nodes:        make(map[string]*Node),
		hashToNodeID: make(map[uint32]string),
		virtualNodes: defaultVirtualNodes,
	}
}

func (r *Ring) Add(node *Node) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.nodes[node.ID]; exists {
		r.nodes[node.ID] = node
		return
	}

	r.nodes[node.ID] = node

	for i := 0; i < r.virtualNodes; i++ {
		hash := r.hash(node.ID + "-" + strconv.Itoa(i))
		r.hashToNodeID[hash] = node.ID
		r.sortedHashes = append(r.sortedHashes, hash)
	}

	sort.Slice(r.sortedHashes, func(i, j int) bool {
		return r.sortedHashes[i] < r.sortedHashes[j]
	})
}

func (r *Ring) Remove(nodeID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.nodes, nodeID)

	newHashes := make([]uint32, 0, len(r.sortedHashes))
	for _, h := range r.sortedHashes {
		if r.hashToNodeID[h] != nodeID {
			newHashes = append(newHashes, h)
		}
	}
	r.sortedHashes = newHashes

	for h, nid := range r.hashToNodeID {
		if nid == nodeID {
			delete(r.hashToNodeID, h)
		}
	}
}

func (r *Ring) Get(key string) *Node {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if len(r.sortedHashes) == 0 {
		return nil
	}

	hash := r.hash(key)
	idx := sort.Search(len(r.sortedHashes), func(i int) bool {
		return r.sortedHashes[i] >= hash
	})

	if idx >= len(r.sortedHashes) {
		idx = 0
	}

	nodeID := r.hashToNodeID[r.sortedHashes[idx]]
	return r.nodes[nodeID]
}

func (r *Ring) Nodes() []*Node {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]*Node, 0, len(r.nodes))
	for _, n := range r.nodes {
		out = append(out, n)
	}
	return out
}

func (r *Ring) hash(key string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(key))
	return h.Sum32()
}
