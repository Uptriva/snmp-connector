package collector

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/uptriva/snmp-connector/internal/config"
	"github.com/uptriva/snmp-connector/internal/model"
	"github.com/uptriva/snmp-connector/internal/snmp"
)

const (
	inventoryMaxItems = 2000
	ifWalkMaxRows     = 64
)

type Collector struct {
	cfg *config.Config

	mu       sync.Mutex
	lastSeen map[string]string
}

func New(cfg *config.Config) *Collector {
	return &Collector{
		cfg:      cfg,
		lastSeen: map[string]string{},
	}
}

func (c *Collector) Start(ctx context.Context, out chan<- model.Item) error {
	reachable := 0
	var lastErr error
	for _, d := range c.cfg.Devices {
		if err := probe(d); err != nil {
			log.Printf("device %s unreachable at startup: %v", d.Host, err)
			lastErr = err
			continue
		}
		reachable++
	}
	if reachable == 0 && lastErr != nil {
		return fmt.Errorf("no device reachable at startup: %w", lastErr)
	}
	log.Printf("snmp devices reachable: %d/%d", reachable, len(c.cfg.Devices))

	type loop struct {
		name    string
		section config.SectionCollect
		run     func(context.Context, chan<- model.Item)
	}
	var loops []loop
	if c.cfg.Collect.Inventory.Enabled {
		loops = append(loops, loop{"inventory", c.cfg.Collect.Inventory, c.runInventory})
	}
	if c.cfg.Collect.Metrics.Enabled {
		loops = append(loops, loop{"metrics", c.cfg.Collect.Metrics, c.runMetrics})
	}
	if c.cfg.Collect.Events.Enabled {
		loops = append(loops, loop{"events", c.cfg.Collect.Events, c.runEvents})
	}
	if len(loops) == 0 {
		return fmt.Errorf("all collectors disabled")
	}
	for _, l := range loops {
		interval := time.Duration(l.section.IntervalSeconds) * time.Second
		if interval < 10*time.Second {
			interval = 10 * time.Second
		}
		go func(run func(context.Context, chan<- model.Item), iv time.Duration) {
			run(ctx, out)
			ticker := time.NewTicker(iv)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					run(ctx, out)
				}
			}
		}(l.run, interval)
		log.Printf("collector %s every %s", l.name, interval)
	}
	return nil
}

func probe(d snmp.Device) error {
	gs, err := snmp.Connect(d)
	if err != nil {
		return err
	}
	defer gs.Conn.Close()
	_, err = snmp.ReadSystem(gs, d.Name)
	return err
}

func (c *Collector) snapshot() ([]map[string]any, map[string]map[string]any) {
	items := []map[string]any{}
	states := map[string]map[string]any{}
	for _, d := range c.cfg.Devices {
		gs, err := snmp.Connect(d)
		if err != nil {
			item := map[string]any{
				"itype": "device",
				"name":  deviceName(d),
				"host":  d.Host,
				"state": "unreachable",
				"error": err.Error(),
			}
			items = append(items, item)
			states["device/"+d.Host] = item
			continue
		}
		info, err := snmp.ReadSystem(gs, d.Name)
		if err != nil {
			gs.Conn.Close()
			item := map[string]any{
				"itype": "device",
				"name":  deviceName(d),
				"host":  d.Host,
				"state": "unreachable",
				"error": err.Error(),
			}
			items = append(items, item)
			states["device/"+d.Host] = item
			continue
		}
		name := info.Name
		if name == "" {
			name = deviceName(d)
		}
		item := map[string]any{
			"itype":  "device",
			"name":   name,
			"host":   d.Host,
			"state":  "up",
			"descr":  info.Descr,
			"uptime": info.UpTime,
		}
		items = append(items, item)
		states["device/"+d.Host] = item

		rows := snmp.InterfaceRows(gs)
		gs.Conn.Close()
		count := 0
		for idx, row := range rows {
			ifName := snmp.Str(row["if_name"])
			if ifName == "" {
				ifName = "if" + idx
			}
			ifItem := map[string]any{
				"itype":      "interface",
				"name":       d.Host + ":" + ifName,
				"host":       d.Host,
				"if_name":    ifName,
				"if_index":   idx,
				"alias":      snmp.Str(row["alias"]),
				"state":      snmp.OperStatusString(row["oper_status"]),
				"speed":      snmp.Uint(row["speed"]),
				"in_octets":  snmp.Uint(row["in_octets"]),
				"out_octets": snmp.Uint(row["out_octets"]),
			}
			items = append(items, ifItem)
			states["interface/"+d.Host+":"+ifName] = ifItem
			count++
			if count >= ifWalkMaxRows || len(items) >= inventoryMaxItems {
				break
			}
		}
		if len(items) >= inventoryMaxItems {
			break
		}
	}
	return items, states
}

func deviceName(d snmp.Device) string {
	if d.Name != "" {
		return d.Name
	}
	return d.Host
}

func (c *Collector) runInventory(ctx context.Context, out chan<- model.Item) {
	items, _ := c.snapshot()
	select {
	case out <- model.InventoryReport{Ts: time.Now().UTC(), Items: items}:
	case <-ctx.Done():
	}
}

func (c *Collector) runMetrics(ctx context.Context, out chan<- model.Item) {
	_, states := c.snapshot()
	now := time.Now().UTC()
	emit := func(name string, labels map[string]string, value float64) {
		select {
		case out <- model.MetricSample{Ts: now, Name: name, Labels: labels, Value: value}:
		case <-ctx.Done():
		}
	}
	for _, item := range states {
		switch snmp.Str(item["itype"]) {
		case "device":
			labels := map[string]string{"device": snmp.Str(item["name"]), "host": snmp.Str(item["host"])}
			up := 0.0
			if snmp.Str(item["state"]) == "up" {
				up = 1
			}
			emit("snmp_device_up", labels, up)
		case "interface":
			labels := map[string]string{"host": snmp.Str(item["host"]), "if_name": snmp.Str(item["if_name"])}
			up := 0.0
			if snmp.Str(item["state"]) == "up" {
				up = 1
			}
			emit("snmp_interface_up", labels, up)
			if v, ok := item["speed"].(uint64); ok {
				emit("snmp_interface_speed_bps", labels, float64(v))
			}
			if v, ok := item["in_octets"].(uint64); ok {
				emit("snmp_interface_in_octets_total", labels, float64(v))
			}
			if v, ok := item["out_octets"].(uint64); ok {
				emit("snmp_interface_out_octets_total", labels, float64(v))
			}
		}
	}
}

func (c *Collector) runEvents(ctx context.Context, out chan<- model.Item) {
	_, states := c.snapshot()
	now := time.Now().UTC()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.lastSeen) == 0 {
		c.lastSeen = map[string]string{}
		for key, item := range states {
			c.lastSeen[key] = snmp.Str(item["state"])
		}
		return
	}
	emit := func(kind, severity, target, detail string) {
		select {
		case out <- model.Event{Ts: now, Kind: kind, Severity: severity, Target: target, Detail: detail}:
		case <-ctx.Done():
		}
	}
	current := map[string]string{}
	for key, item := range states {
		state := snmp.Str(item["state"])
		current[key] = state
		prev, seen := c.lastSeen[key]
		if seen && prev != state {
			name := snmp.Str(item["name"])
			severity := "info"
			if degraded(state) && !degraded(prev) {
				severity = "warning"
			}
			emit("state_change", severity, key, fmt.Sprintf("%s changed from %s to %s", name, prev, state))
		}
		if !seen {
			emit("discovered", "info", key, fmt.Sprintf("%s %s discovered (%s)", snmp.Str(item["itype"]), snmp.Str(item["name"]), state))
		}
	}
	for key, prev := range c.lastSeen {
		if _, ok := current[key]; !ok {
			severity := "info"
			if !degraded(prev) {
				severity = "warning"
			}
			emit("vanished", severity, key, fmt.Sprintf("%s vanished from inventory (was %s)", key, prev))
		}
	}
	c.lastSeen = current
}

func degraded(state string) bool {
	switch state {
	case "down", "unreachable", "unknown", "lowerLayerDown", "notPresent":
		return true
	}
	return false
}
