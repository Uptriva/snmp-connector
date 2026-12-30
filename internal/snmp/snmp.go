package snmp

import (
	"fmt"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
)

const (
	OIDSysDescr  = "1.3.6.1.2.1.1.1.0"
	OIDSysName   = "1.3.6.1.2.1.1.5.0"
	OIDSysUpTime = "1.3.6.1.2.1.1.3.0"
	OIDIfDescr   = "1.3.6.1.2.1.2.2.1.2"
	OIDIfSpeed   = "1.3.6.1.2.1.2.2.1.5"
	OIDIfOperSt  = "1.3.6.1.2.1.2.2.1.8"
	OIDIfAlias   = "1.3.6.1.2.1.31.1.1.1.18"
	OIDIfHCIn    = "1.3.6.1.2.1.31.1.1.1.6"
	OIDIfHCOut   = "1.3.6.1.2.1.31.1.1.1.10"
)

type Device struct {
	Host      string `yaml:"host"`
	Name      string `yaml:"name"`
	Community string `yaml:"community"`
	Version   string `yaml:"version"`
	Port      int    `yaml:"port"`
}

func versionOf(raw string) gosnmp.SnmpVersion {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1":
		return gosnmp.Version1
	}
	return gosnmp.Version2c
}

func Connect(d Device) (*gosnmp.GoSNMP, error) {
	host := strings.TrimSpace(d.Host)
	if host == "" {
		return nil, fmt.Errorf("empty device host")
	}
	port := d.Port
	if port <= 0 {
		port = 161
	}
	community := d.Community
	if community == "" {
		community = "public"
	}
	if strings.ToLower(strings.TrimSpace(d.Version)) == "3" {
		return nil, fmt.Errorf("snmpv3 requires USM credentials — use v1 or v2c for now")
	}
	gs := &gosnmp.GoSNMP{
		Target:    host,
		Port:      uint16(port),
		Community: community,
		Version:   versionOf(d.Version),
		Timeout:   4 * time.Second,
		Retries:   1,
	}
	if err := gs.Connect(); err != nil {
		return nil, err
	}
	return gs, nil
}

type SystemInfo struct {
	Name   string
	Descr  string
	UpTime any
}

func ReadSystem(gs *gosnmp.GoSNMP, fallbackName string) (SystemInfo, error) {
	res, err := gs.Get([]string{OIDSysName, OIDSysDescr, OIDSysUpTime})
	if err != nil || len(res.Variables) == 0 {
		return SystemInfo{}, fmt.Errorf("system group GET failed: %v", err)
	}
	info := SystemInfo{Name: fallbackName}
	for _, v := range res.Variables {
		switch strings.TrimPrefix(v.Name, ".") {
		case OIDSysName:
			if b, ok := v.Value.([]byte); ok && len(b) > 0 && info.Name == "" {
				info.Name = string(b)
			}
		case OIDSysDescr:
			if b, ok := v.Value.([]byte); ok {
				info.Descr = strings.TrimSpace(string(b))
				if len(info.Descr) > 160 {
					info.Descr = info.Descr[:160]
				}
			}
		case OIDSysUpTime:
			info.UpTime = v.Value
		}
	}
	return info, nil
}

func InterfaceRows(gs *gosnmp.GoSNMP) map[string]map[string]any {
	rows := map[string]map[string]any{}
	get := func(oid, field string) {
		pdus, err := gs.BulkWalkAll(oid)
		if err != nil {
			return
		}
		for _, pdu := range pdus {
			idx := strings.TrimPrefix(strings.TrimPrefix(pdu.Name, "."), oid+".")
			if idx == strings.TrimPrefix(pdu.Name, ".") || idx == "" {
				continue
			}
			row := rows[idx]
			if row == nil {
				row = map[string]any{}
				rows[idx] = row
			}
			row[field] = pdu.Value
		}
	}
	get(OIDIfDescr, "if_name")
	get(OIDIfAlias, "alias")
	get(OIDIfSpeed, "speed")
	get(OIDIfOperSt, "oper_status")
	get(OIDIfHCIn, "in_octets")
	get(OIDIfHCOut, "out_octets")
	return rows
}

func OperStatusString(v any) string {
	n := gosnmp.ToBigInt(v)
	if n == nil {
		return "unknown"
	}
	switch n.Int64() {
	case 1:
		return "up"
	case 2:
		return "down"
	case 3:
		return "testing"
	case 5:
		return "dormant"
	case 6:
		return "notPresent"
	case 7:
		return "lowerLayerDown"
	}
	return "unknown"
}

func Str(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []byte:
		return string(t)
	case nil:
		return ""
	default:
		return fmt.Sprintf("%v", t)
	}
}

func Uint(v any) uint64 {
	n := gosnmp.ToBigInt(v)
	if n == nil {
		return 0
	}
	return uint64(n.Int64())
}
