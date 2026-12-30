package output

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/uptriva/snmp-connector/internal/config"
	"github.com/uptriva/snmp-connector/internal/model"
)

func TestPrometheusRender(t *testing.T) {
	out := NewPrometheusOutput(config.PrometheusOutput{Listen: ":0"})
	ts := time.Unix(1700000000, 0).UTC()
	err := out.SendBatch(context.Background(), []model.Item{
		model.MetricSample{Ts: ts, Name: "snmp_device_up", Labels: map[string]string{"device": "sw1", "host": "192.168.1.1"}, Value: 1},
		model.MetricSample{Ts: ts, Name: "snmp_device_up", Labels: map[string]string{"device": "sw2", "host": "192.168.1.2"}, Value: 0},
	})
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	rendered := out.render()
	if !strings.Contains(rendered, `snmp_device_up{device="sw1",host="192.168.1.1"} 1`) {
		t.Fatalf("missing first series:\n%s", rendered)
	}
	if !strings.Contains(rendered, `snmp_device_up{device="sw2",host="192.168.1.2"} 0`) {
		t.Fatalf("missing second series:\n%s", rendered)
	}
	if strings.Count(rendered, "# TYPE snmp_device_up") != 1 {
		t.Fatalf("TYPE header should appear once:\n%s", rendered)
	}
}

func TestPrometheusOverwriteSameSeries(t *testing.T) {
	out := NewPrometheusOutput(config.PrometheusOutput{Listen: ":0"})
	ts := time.Now().UTC()
	sample := model.MetricSample{Ts: ts, Name: "snmp_interface_speed_bps", Labels: map[string]string{"host": "192.168.1.1", "if_name": "eth0"}, Value: 10}
	out.SendBatch(context.Background(), []model.Item{sample})
	sample.Value = 42
	out.SendBatch(context.Background(), []model.Item{sample})
	rendered := out.render()
	if !strings.Contains(rendered, "} 42 ") {
		t.Fatalf("series should be overwritten with latest value:\n%s", rendered)
	}
}
