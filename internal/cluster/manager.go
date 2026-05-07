package cluster

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"rate-limiter/internal/domain"
	"rate-limiter/internal/metrics"
	"rate-limiter/internal/ring"

	"github.com/google/uuid"
	"github.com/hashicorp/memberlist"
)

const heartbeatInterval = 5 * time.Second

type NodeInfo struct {
	ID      string
	Address string
}

type RemoteChecker interface {
	Check(ctx context.Context, addr string, key string, rule domain.Rule, cost int64) (domain.CheckResponse, error)
}

type ClusterManager struct {
	memberlist *memberlist.Memberlist
	ring       *ring.Ring
	elector    *LeaderElector
	nodeID     string
	bindAddr   string
	grpcPort   int
	remote     RemoteChecker
	met        *metrics.Metrics
	mu         sync.RWMutex
	nodes      map[string]string
	done       chan struct{}
	stopOnce   sync.Once
}

type Config struct {
	NodeName  string
	BindAddr  string
	BindPort  int
	GRPCPort  int
	JoinAddrs []string
	Metrics   *metrics.Metrics
}

func NewClusterManager(cfg Config, remote RemoteChecker) (*ClusterManager, error) {
	nodeID := cfg.NodeName
	if nodeID == "" {
		nodeID = uuid.New().String()[:8]
	}

	cm := &ClusterManager{
		ring:     ring.NewRing(),
		nodeID:   nodeID,
		bindAddr: cfg.BindAddr,
		grpcPort: cfg.GRPCPort,
		remote:   remote,
		met:      cfg.Metrics,
		nodes:    make(map[string]string),
		done:     make(chan struct{}),
	}

	cm.elector = NewLeaderElector(nodeID, func(leader string) {
		log.Printf("cluster leader changed: %s", leader)
		if cm.met != nil {
			if leader == nodeID {
				cm.met.SetIsLeader(1)
			} else {
				cm.met.SetIsLeader(0)
			}
		}
	})

	mlCfg := memberlist.DefaultLANConfig()
	mlCfg.Name = nodeID
	mlCfg.BindAddr = cfg.BindAddr
	mlCfg.BindPort = cfg.BindPort
	mlCfg.Events = &eventDelegate{
		onJoin:  cm.handleJoin,
		onLeave: cm.handleLeave,
	}

	ml, err := memberlist.Create(mlCfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create memberlist: %w", err)
	}

	cm.memberlist = ml

	if len(cfg.JoinAddrs) > 0 {
		_, err := ml.Join(cfg.JoinAddrs)
		if err != nil {
			log.Printf("warning: failed to join cluster: %v", err)
		}
	}

	cm.syncNodes()
	cm.ring.Add(&ring.Node{ID: nodeID, Address: cm.localGRPCAddr()})
	cm.elector.AddMember(nodeID)

	go cm.runHeartbeats()

	return cm, nil
}

func (c *ClusterManager) runHeartbeats() {
	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			for _, m := range c.memberlist.Members() {
				c.elector.Heartbeat(m.Name)
			}
		case <-c.done:
			return
		}
	}
}

func (c *ClusterManager) Check(ctx context.Context, key string, rule domain.Rule, cost int64) (domain.CheckResponse, error) {
	target := c.ring.Get(key)
	if target == nil || target.ID == c.nodeID {
		return domain.CheckResponse{}, nil
	}

	return c.remote.Check(ctx, target.Address, key, rule, cost)
}

func (c *ClusterManager) IsLocal(key string) bool {
	target := c.ring.Get(key)
	return target == nil || target.ID == c.nodeID
}

func (c *ClusterManager) Leave() error {
	c.stopOnce.Do(func() { close(c.done) })
	return c.memberlist.Leave(time.Second)
}

func (c *ClusterManager) syncNodes() {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, m := range c.memberlist.Members() {
		addr := c.grpcAddrFor(m.Addr.String())
		c.nodes[m.Name] = addr
		c.ring.Add(&ring.Node{ID: m.Name, Address: addr})
	}
	if c.met != nil {
		c.met.SetClusterNodes(len(c.nodes))
	}
}

func (c *ClusterManager) handleJoin(node NodeInfo) {
	addr := c.grpcAddrFor(node.Address)
	c.mu.Lock()
	c.nodes[node.ID] = addr
	c.ring.Add(&ring.Node{ID: node.ID, Address: addr})
	n := len(c.nodes)
	c.mu.Unlock()

	if c.met != nil {
		c.met.SetClusterNodes(n)
	}
	c.elector.AddMember(node.ID)
	log.Printf("node joined: %s (%s)", node.ID, addr)
}

func (c *ClusterManager) handleLeave(node NodeInfo) {
	c.mu.Lock()
	delete(c.nodes, node.ID)
	c.ring.Remove(node.ID)
	n := len(c.nodes)
	c.mu.Unlock()

	if c.met != nil {
		c.met.SetClusterNodes(n)
	}
	c.elector.RemoveMember(node.ID)
	log.Printf("node left: %s (%s)", node.ID, node.Address)
}

func (c *ClusterManager) localGRPCAddr() string {
	return fmt.Sprintf("%s:%d", c.bindAddr, c.grpcPort)
}

func (c *ClusterManager) grpcAddrFor(ip string) string {
	return fmt.Sprintf("%s:%d", ip, c.grpcPort)
}

type eventDelegate struct {
	onJoin  func(NodeInfo)
	onLeave func(NodeInfo)
}

func (e *eventDelegate) NotifyJoin(n *memberlist.Node) {
	if e.onJoin != nil {
		e.onJoin(NodeInfo{ID: n.Name, Address: n.Addr.String()})
	}
}

func (e *eventDelegate) NotifyLeave(n *memberlist.Node) {
	if e.onLeave != nil {
		e.onLeave(NodeInfo{ID: n.Name, Address: n.Addr.String()})
	}
}

func (e *eventDelegate) NotifyUpdate(n *memberlist.Node) {}
