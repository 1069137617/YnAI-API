/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
package service

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 心跳落库即唤醒每个订阅者，未消费前的重复通知只排一个，取消后不再接收。
func TestSystemInstanceChangeWakesSubscribers(t *testing.T) {
	previousHub := instanceStreamHub
	instanceStreamHub = &systemInstanceStreamHub{subs: map[int]chan struct{}{}}
	t.Cleanup(func() { instanceStreamHub = previousHub })

	first, cancelFirst := SubscribeSystemInstanceChanges()
	defer cancelFirst()
	second, cancelSecond := SubscribeSystemInstanceChanges()
	defer cancelSecond()

	expectSignal := func(t *testing.T, name string, ch <-chan struct{}) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(time.Second):
			t.Fatalf("%s subscriber was not woken", name)
		}
	}
	expectQuiet := func(t *testing.T, name string, ch <-chan struct{}) {
		t.Helper()
		select {
		case <-ch:
			t.Fatalf("%s subscriber received an unexpected signal", name)
		case <-time.After(20 * time.Millisecond):
		}
	}

	NotifySystemInstanceChanged()
	expectSignal(t, "first", first)
	expectSignal(t, "second", second)

	// 消费前再通知两次不应排队，否则慢消费者会积压。
	NotifySystemInstanceChanged()
	NotifySystemInstanceChanged()
	expectSignal(t, "first", first)
	expectQuiet(t, "first", first)

	cancelFirst()
	NotifySystemInstanceChanged()
	expectQuiet(t, "first", first)
	expectSignal(t, "second", second)
}

// 快照按最后心跳换算 online/stale，并带上上下行带宽字段供控制台展示。
func TestSystemInstanceSnapshotReportsStatusAndBandwidth(t *testing.T) {
	useNodeSync(t)

	now := common.GetTimestamp()
	require.NoError(t, model.UpsertSystemInstance("node-online", map[string]any{
		"schema_version": 1,
		"resources": map[string]any{
			"network": map[string]any{
				"upstream_bytes_per_second":   1200.0,
				"downstream_bytes_per_second": 3400.0,
				"upstream_bytes_total":        1200,
				"downstream_bytes_total":      3400,
			},
		},
	}, now-30, now-5))
	require.NoError(t, model.UpsertSystemInstance("node-stale", map[string]any{"schema_version": 1},
		now-600, now-model.SystemInstanceStaleAfterSeconds-5))

	responses, err := SystemInstanceSnapshot()
	require.NoError(t, err)
	require.Len(t, responses, 2)

	byNode := map[string]model.SystemInstanceResponse{}
	for _, response := range responses {
		byNode[response.NodeName] = response
	}
	assert.Equal(t, model.SystemInstanceStatusOnline, byNode["node-online"].Status)
	assert.Equal(t, model.SystemInstanceStatusStale, byNode["node-stale"].Status)
	// Info 原样透传，前端按 JSON 键读取网络指标。
	assert.Contains(t, byNode["node-online"].Info, "resources")
}
