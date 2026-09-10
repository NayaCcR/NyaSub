package source

import (
	"math"
	"testing"
)

func trafficValue(value int64) *int64 { return &value }

func TestTrafficAggregatesOnlyKnownSources(t *testing.T) {
	items := []Summary{
		{Enabled: true, Upload: trafficValue(10), Download: trafficValue(20), Total: trafficValue(100), Remaining: trafficValue(70)},
		{Enabled: true},
		{Enabled: false, Upload: trafficValue(1), Download: trafficValue(1), Total: trafficValue(100), Remaining: trafficValue(98)},
	}
	result := AggregateTraffic(items)
	if result.Complete || result.Known != 1 || result.Unknown != 1 || result.Remaining == nil || *result.Remaining != 70 || result.Total != 100 {
		t.Fatalf("incorrect partial aggregate: %+v", result)
	}
}

func TestTrafficArithmeticDoesNotOverflow(t *testing.T) {
	if value := RemainingBytes(trafficValue(math.MaxInt64), trafficValue(math.MaxInt64), trafficValue(100)); value == nil || *value != 0 {
		t.Fatalf("overuse must clamp to zero: %v", value)
	}
	item := Summary{Enabled: true, Upload: trafficValue(0), Download: trafficValue(0), Total: trafficValue(math.MaxInt64), Remaining: trafficValue(math.MaxInt64)}
	result := AggregateTraffic([]Summary{item, item})
	if !result.Overflow || result.Remaining != nil || result.Complete {
		t.Fatalf("overflow must not advertise an incorrect quota: %+v", result)
	}
}
