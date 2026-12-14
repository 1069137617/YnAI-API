package service

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"

	"github.com/bytedance/gopkg/util/gopool"
)

// 心跳只负责把节点登记进数据库：10 秒一次写入对单机 MySQL 是 0.1 QPS，stale 判定仍按
// model.SystemInstanceStaleAfterSeconds（90 秒），容得下 9 次丢心跳。控制台的秒级新值
// 来自推送层对本机采样的实时叠加，不靠提高心跳频率换。
const systemInstanceReportInterval = 10 * time.Second

var systemInstanceReporterOnce sync.Once

// systemInstanceReportMu orders the heartbeat and the writes after a sync, so
// an older snapshot never lands after a newer one.
var systemInstanceReportMu sync.Mutex

type SystemInstanceInfo struct {
	SchemaVersion int                       `json:"schema_version"`
	Node          common.NodeIdentity       `json:"node"`
	Role          SystemInstanceRoleInfo    `json:"role"`
	Runtime       SystemInstanceRuntimeInfo `json:"runtime"`
	Host          SystemInstanceHostInfo    `json:"host"`
	Resources     SystemInstanceResources   `json:"resources"`
	// Sync is what this node has applied of each sync topic.
	Sync  map[string]NodeSyncTopicState `json:"sync,omitempty"`
	Extra map[string]any                `json:"extra,omitempty"`
}

type SystemInstanceRoleInfo struct {
	IsMaster bool `json:"is_master"`
}

type SystemInstanceRuntimeInfo struct {
	Version   string `json:"version"`
	GOOS      string `json:"goos"`
	GOARCH    string `json:"goarch"`
	StartedAt int64  `json:"started_at"`
}

type SystemInstanceHostInfo struct {
	Hostname string `json:"hostname"`
}

type SystemInstanceResources struct {
	CPU     SystemInstanceResourceUsage  `json:"cpu"`
	Memory  SystemInstanceResourceUsage  `json:"memory"`
	Storage SystemInstanceStorageMetrics `json:"storage"`
	Network SystemInstanceNetworkMetrics `json:"network"`
}

// SystemInstanceNetworkMetrics 区分上行（本机发出，Tx）与下行（本机接收，Rx）。
type SystemInstanceNetworkMetrics struct {
	UpstreamBytesPerSecond   float64 `json:"upstream_bytes_per_second"`
	DownstreamBytesPerSecond float64 `json:"downstream_bytes_per_second"`
	UpstreamBytesTotal       uint64  `json:"upstream_bytes_total"`
	DownstreamBytesTotal     uint64  `json:"downstream_bytes_total"`
}

type SystemInstanceResourceUsage struct {
	UsagePercent float64 `json:"usage_percent"`
}

type SystemInstanceStorageMetrics struct {
	TotalBytes  uint64  `json:"total_bytes"`
	UsedBytes   uint64  `json:"used_bytes"`
	FreeBytes   uint64  `json:"free_bytes"`
	UsedPercent float64 `json:"used_percent"`
}

func StartSystemInstanceReporter() {
	systemInstanceReporterOnce.Do(func() {
		gopool.Go(func() {
			reportSystemInstanceWithLog()

			ticker := time.NewTicker(systemInstanceReportInterval)
			defer ticker.Stop()
			for range ticker.C {
				reportSystemInstanceWithLog()
			}
		})
	})
}

func ReportCurrentSystemInstance() error {
	systemInstanceReportMu.Lock()
	defer systemInstanceReportMu.Unlock()
	info, err := BuildCurrentSystemInstanceInfo()
	if err != nil {
		return err
	}
	if err := model.UpsertSystemInstance(info.Node.Name, info, common.StartTime, common.GetTimestamp()); err != nil {
		return err
	}
	// 落库后立刻唤醒推送订阅者，控制台不必等下一次轮询周期。
	NotifySystemInstanceChanged()
	return nil
}

// BuildCurrentSystemInstanceInfo 汇总本节点此刻的身份、版本与资源采样。
// 心跳落库决定集群注册表的更新粒度，控制台推送需要秒级新值；两处共用同一份构造
// 逻辑，避免各自拼字段导致口径漂移。
func BuildCurrentSystemInstanceInfo() (SystemInstanceInfo, error) {
	identity := common.GetNodeIdentity()
	hostname, hostnameErr := os.Hostname()
	if strings.TrimSpace(identity.Name) == "" {
		if hostnameErr != nil || strings.TrimSpace(hostname) == "" {
			return SystemInstanceInfo{}, fmt.Errorf("system instance node name is empty")
		}
		identity.Name = hostname
		identity.Source = common.NodeNameSourceHostname
		identity.ManuallyConfigured = false
		identity.ShouldConfigureManually = true
	}
	systemStatus := common.GetSystemStatus()
	diskInfo := common.GetDiskSpaceInfo()
	throughput := common.GetNetThroughput()
	return SystemInstanceInfo{
		SchemaVersion: 1,
		Node:          identity,
		Role: SystemInstanceRoleInfo{
			IsMaster: common.IsMasterNode,
		},
		Runtime: SystemInstanceRuntimeInfo{
			Version:   common.Version,
			GOOS:      runtime.GOOS,
			GOARCH:    runtime.GOARCH,
			StartedAt: common.StartTime,
		},
		Host: SystemInstanceHostInfo{
			Hostname: hostname,
		},
		Resources: SystemInstanceResources{
			CPU: SystemInstanceResourceUsage{
				UsagePercent: systemStatus.CPUUsage,
			},
			Memory: SystemInstanceResourceUsage{
				UsagePercent: systemStatus.MemoryUsage,
			},
			Storage: SystemInstanceStorageMetrics{
				TotalBytes:  diskInfo.Total,
				UsedBytes:   diskInfo.Used,
				FreeBytes:   diskInfo.Free,
				UsedPercent: diskInfo.UsedPercent,
			},
			Network: SystemInstanceNetworkMetrics{
				UpstreamBytesPerSecond:   throughput.UpstreamBytesPerSecond,
				DownstreamBytesPerSecond: throughput.DownstreamBytesPerSecond,
				UpstreamBytesTotal:       throughput.UpstreamBytesTotal,
				DownstreamBytesTotal:     throughput.DownstreamBytesTotal,
			},
		},
		Sync: NodeSyncStates(),
	}, nil
}

func reportSystemInstanceWithLog() {
	if err := ReportCurrentSystemInstance(); err != nil {
		logger.LogWarn(context.Background(), common.LogText("system instance report failed: %v", err))
	}
}
