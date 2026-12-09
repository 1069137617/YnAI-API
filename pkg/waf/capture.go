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
package waf

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/waf_setting"
)

// 正文采集解决的是「拦截记录里看不到正文」：请求在读到正文之前就被封禁、
// CC 限制或头部规则拦下，此时正文还在连接里没读，所以记录里只能是空。
// 采集会在写响应之前把正文读出来落盘，记录只留文件名，数据库里依旧只有
// 打码后的前 2KB 片段。
const (
	// captureDirName 是正文目录相对日志目录的子目录名。
	captureDirName = "waf-bodies"
	// captureFileSuffix 是正文文件后缀，清理只认这个后缀。
	captureFileSuffix = ".body"
	// captureTempSuffix 是写入中的临时文件后缀，读取与清理都会跳过。
	captureTempSuffix = ".tmp"
	// captureReadTimeout 是采集正文时给连接读侧设的超时，避免慢速客户端
	// 长期占住 goroutine；超时后按已读到的部分落盘并标记截断。
	captureReadTimeout = 15 * time.Second
	// captureMinuteFiles / captureMinuteBytes 是每分钟采集预算。被拦截的
	// 攻击流量同样会触发采集，没有预算就等于给磁盘写放大开了口子。
	captureMinuteFiles = 60
	captureMinuteBytes = 64 << 20
	// capturePruneInterval 是两次清理检查之间的最小间隔。
	capturePruneInterval = 5 * time.Minute
)

// capturePathPrefixes 是允许采集正文的路径前缀。中继正文（/v1、/v1beta、
// /mj、/pg）是用户 prompt、代码与图片，单个可达数 MB，而且走的正是首字
// 延迟敏感路径，所以永远不采集。
var capturePathPrefixes = []string{"/api/"}

// CaptureConfig 是正文采集的有效参数，全部来自持久化配置。
type CaptureConfig struct {
	Enabled       bool
	Dir           string
	MaxBytes      int64
	RetentionDays int
	MaxTotalBytes int64
}

// CapturedBody 是一次落盘的结果，中间件把它写进拦截记录。
type CapturedBody struct {
	File      string // 纯文件名，不含目录
	Bytes     int    // 实际落盘字节数
	Truncated bool   // 是否因为超过上限或读取超时而截断
}

// CaptureDir 返回正文落盘目录；日志目录不可用时返回空串。
func CaptureDir() string {
	if common.LogDir == nil || strings.TrimSpace(*common.LogDir) == "" {
		return ""
	}
	return filepath.Join(*common.LogDir, captureDirName)
}

// CurrentCaptureConfig 读取持久化配置并解析出有效参数。配置项缺省时取
// setting 里的默认值，取值范围由管理接口校验。
func CurrentCaptureConfig() CaptureConfig {
	setting := waf_setting.GetWAFSetting()
	return CaptureConfig{
		Enabled:       setting.CaptureBodyEnabled,
		Dir:           CaptureDir(),
		MaxBytes:      max(int64(setting.CaptureBodyMaxKB)*1024, 0),
		RetentionDays: max(setting.CaptureBodyRetentionDays, 1),
		MaxTotalBytes: max(int64(setting.CaptureBodyMaxTotalMB)<<20, 0),
	}
}

// ShouldCapture 表示这次请求的正文需要落盘：只采集控制面写请求，压缩正文
// 不再补读（读出来也是二进制，存下来无法核对）。
func ShouldCapture(req *http.Request) bool {
	if req == nil || req.Body == nil || req.Body == http.NoBody {
		return false
	}
	switch req.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch:
	default:
		return false
	}
	if req.ContentLength == 0 || req.Header.Get("Content-Encoding") != "" {
		return false
	}
	path := req.URL.Path
	return slices.ContainsFunc(capturePathPrefixes, func(prefix string) bool {
		return strings.HasPrefix(path, prefix)
	})
}

// CaptureBody 在被拦截的请求上把正文读出并落盘，返回落盘结果；不采集时
// 返回 nil。读取发生在写响应之前，此时客户端还没收到 403，正文仍然完整。
func CaptureBody(w http.ResponseWriter, req *http.Request) *CapturedBody {
	if !ShouldCapture(req) {
		return nil
	}
	cfg := captureConfigProvider()
	if !cfg.Enabled || cfg.Dir == "" || cfg.MaxBytes <= 0 {
		return nil
	}
	if !captureLimits.allow() {
		return nil
	}
	if err := os.MkdirAll(cfg.Dir, 0o700); err != nil {
		common.SysError(common.LogText("failed to create WAF body capture directory: %s", err.Error()))
		return nil
	}
	// 客户端可能一直不发完正文：给读侧设一个超时，读完就返回。
	if w != nil {
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(captureReadTimeout))
	}
	data, truncated, err := readCapturedBody(req.Body, cfg.MaxBytes)
	if err != nil {
		truncated = true
	}
	if len(data) == 0 {
		return nil
	}
	// 按内容寻址：同一份正文只存一个文件。CC 洪峰里成百上千个请求往往带着
	// 完全相同的正文，逐个落盘除了把磁盘写满没有任何信息量。
	sum := sha256.Sum256(data)
	name := hex.EncodeToString(sum[:16]) + captureFileSuffix
	path := filepath.Join(cfg.Dir, name)
	if info, err := os.Stat(path); err == nil && info.Size() == int64(len(data)) {
		// 命中已有文件：刷新 mtime，让保留期从最近一次命中算起。
		now := time.Now()
		_ = os.Chtimes(path, now, now)
		return &CapturedBody{File: name, Bytes: len(data), Truncated: truncated}
	}
	if err := writeCapturedBody(cfg.Dir, name, data); err != nil {
		common.SysError(common.LogText("failed to write WAF body capture: %s", err.Error()))
		return nil
	}
	captureLimits.charge(len(data))
	if captureLimits.duePrune(time.Now()) {
		PruneCapturedBodies(cfg)
	}
	return &CapturedBody{File: name, Bytes: len(data), Truncated: truncated}
}

// readCapturedBody 最多读取 limit 字节，超出部分丢弃并标记截断。
func readCapturedBody(body io.Reader, limit int64) ([]byte, bool, error) {
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	truncated := int64(len(data)) > limit
	if truncated {
		data = data[:limit]
	}
	return data, truncated, err
}

// writeCapturedBody 先写临时文件再改名，避免读到写了一半的正文。临时名带
// 纳秒后缀，同一份正文被并发写入时不会互相踩到对方的临时文件。
func writeCapturedBody(dir, name string, data []byte) error {
	temp := filepath.Join(dir, fmt.Sprintf("%s.%d%s", name, time.Now().UnixNano(), captureTempSuffix))
	if err := os.WriteFile(temp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(temp, filepath.Join(dir, name))
}

// ReadCapturedBody 读取一条记录对应的正文。文件名来自数据库，仍然只接受
// 纯文件名，杜绝目录穿越。
func ReadCapturedBody(name string) ([]byte, error) {
	dir := CaptureDir()
	if dir == "" || name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `/\`) {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(filepath.Join(dir, name))
}

// PruneCapturedBodies 先按保留期删除过期正文，再按总容量从最旧的删起，
// 返回删除的文件数。
func PruneCapturedBodies(cfg CaptureConfig) int {
	if cfg.Dir == "" {
		return 0
	}
	entries, err := os.ReadDir(cfg.Dir)
	if err != nil {
		return 0
	}
	files := make([]capturedFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), captureFileSuffix) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, capturedFile{
			path:    filepath.Join(cfg.Dir, entry.Name()),
			modTime: info.ModTime(),
			size:    info.Size(),
		})
	}
	expiredBefore := time.Now().AddDate(0, 0, -cfg.RetentionDays)
	removed := 0
	var total int64
	kept := files[:0]
	for _, file := range files {
		if file.modTime.Before(expiredBefore) {
			if os.Remove(file.path) == nil {
				removed++
			}
			continue
		}
		kept = append(kept, file)
		total += file.size
	}
	if cfg.MaxTotalBytes > 0 && total > cfg.MaxTotalBytes {
		slices.SortFunc(kept, func(a, b capturedFile) int {
			return a.modTime.Compare(b.modTime)
		})
		for _, file := range kept {
			if total <= cfg.MaxTotalBytes {
				break
			}
			if os.Remove(file.path) == nil {
				total -= file.size
				removed++
			}
		}
	}
	return removed
}

// ClearCapturedBodies 删除全部正文文件，供「清空拦截记录」使用。
func ClearCapturedBodies() int {
	dir := CaptureDir()
	if dir == "" {
		return 0
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	removed := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !(strings.HasSuffix(name, captureFileSuffix) || strings.HasSuffix(name, captureTempSuffix)) {
			continue
		}
		if os.Remove(filepath.Join(dir, name)) == nil {
			removed++
		}
	}
	return removed
}

// capturedFile 是清理时用的文件元信息。
type capturedFile struct {
	path    string
	modTime time.Time
	size    int64
}

// captureBudget 是分钟级采集预算，命中上限后只跳过本次采集，不影响请求处理。
type captureBudget struct {
	mu         sync.Mutex
	minute     int64
	files      int
	bytes      int64
	lastPruned time.Time
}

var (
	captureLimits captureBudget
	// captureConfigProvider 是测试替换点；生产环境每次从持久化配置解析。
	captureConfigProvider = CurrentCaptureConfig
)

// allow 在预算内预留一个文件名额。
func (b *captureBudget) allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	minute := time.Now().Unix() / 60
	if minute != b.minute {
		b.minute = minute
		b.files = 0
		b.bytes = 0
	}
	if b.files >= captureMinuteFiles || b.bytes >= captureMinuteBytes {
		return false
	}
	b.files++
	return true
}

// charge 记账本次落盘字节数。
func (b *captureBudget) charge(size int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.bytes += int64(size)
}

// reset 清空分钟窗口与记账，供测试隔离使用。
func (b *captureBudget) reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.minute = 0
	b.files = 0
	b.bytes = 0
	b.lastPruned = time.Time{}
}

// duePrune 报告是否到了做一次清理检查的时间。
func (b *captureBudget) duePrune(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if now.Sub(b.lastPruned) < capturePruneInterval {
		return false
	}
	b.lastPruned = now
	return true
}
