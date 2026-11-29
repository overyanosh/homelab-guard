package main

import (
	"strconv"
	"sync"
	"time"

	"github.com/overyanosh/homelab-guard/backend/internal/agenthub"
	"github.com/overyanosh/homelab-guard/backend/internal/proxmox"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
)

const (
	pveHistoryInterval  = 60 * time.Second
	pveHistoryMaxSample = 60 // 60 samples = 60 minutes
)

type pveSample struct {
	Timestamp int64                     `json:"timestamp"`
	VMs       []proxmox.ClusterResource `json:"vms"`
}

// pveHistory keeps a small in-memory ring buffer of Proxmox VM metrics. One
// sample per minute is enough for the dashboard while keeping the load on the
// PVE API and the agent WebSocket negligible.
type pveHistory struct {
	mu   sync.RWMutex
	data map[int64][]pveSample
	max  int
}

func newPVEHistory(max int) *pveHistory {
	if max <= 0 {
		max = pveHistoryMaxSample
	}
	return &pveHistory{data: make(map[int64][]pveSample), max: max}
}

func (h *pveHistory) Add(clusterID int64, vms []proxmox.ClusterResource) {
	sample := pveSample{Timestamp: time.Now().Unix(), VMs: vms}
	h.mu.Lock()
	defer h.mu.Unlock()
	series := append(h.data[clusterID], sample)
	if len(series) > h.max {
		series = series[len(series)-h.max:]
	}
	h.data[clusterID] = series
}

func (h *pveHistory) Get(clusterID int64) []pveSample {
	h.mu.RLock()
	defer h.mu.RUnlock()
	src := h.data[clusterID]
	out := make([]pveSample, len(src))
	copy(out, src)
	return out
}

func (h *pveHistory) Delete(clusterID int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.data, clusterID)
}

func (h *pveHistory) run(db *store.Store, hub *agenthub.Hub) {
	total, sampled := h.sample(db, hub)
	// At startup the agents may still be reconnecting. Retry quickly until at
	// least one cluster answered, then settle on the one-minute cadence.
	for attempt := 0; total > 0 && sampled == 0 && attempt < 6; attempt++ {
		time.Sleep(10 * time.Second)
		total, sampled = h.sample(db, hub)
	}
	ticker := time.NewTicker(pveHistoryInterval)
	defer ticker.Stop()
	for range ticker.C {
		h.sample(db, hub)
	}
}

func (h *pveHistory) sample(db *store.Store, hub *agenthub.Hub) (total, sampled int) {
	clusters, err := db.ListProxmoxClusters()
	if err != nil {
		return 0, 0
	}
	for _, cluster := range clusters {
		if cluster.NodeID <= 0 {
			continue
		}
		total++
		pve, err := getPVEClient(db, hub, strconv.FormatInt(cluster.ID, 10))
		if err != nil {
			continue
		}
		resources, err := pve.GetClusterResources("")
		if err != nil {
			continue
		}
		vms := make([]proxmox.ClusterResource, 0, len(resources))
		for _, resource := range resources {
			if resource.Type == "qemu" || resource.Type == "lxc" {
				vms = append(vms, resource)
			}
		}
		h.Add(cluster.ID, vms)
		sampled++
	}
	return total, sampled
}
