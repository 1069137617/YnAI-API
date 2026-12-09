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
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// useCaptureDir 把采集配置指向临时目录，并在测试结束后还原全局状态。
func useCaptureDir(t *testing.T) CaptureConfig {
	t.Helper()
	previousProvider := captureConfigProvider
	captureLimits.reset()
	t.Cleanup(func() {
		captureConfigProvider = previousProvider
		captureLimits.reset()
	})
	cfg := CaptureConfig{
		Enabled:       true,
		Dir:           t.TempDir(),
		MaxBytes:      8192,
		RetentionDays: 7,
		MaxTotalBytes: 1 << 20,
	}
	captureConfigProvider = func() CaptureConfig { return cfg }
	return cfg
}

// 被拦截的控制面 POST 要把正文落盘，超过上限的部分截断但保留上限字节。
func TestCaptureBodyWritesTruncatedControlPlaneBody(t *testing.T) {
	cfg := useCaptureDir(t)
	body := strings.Repeat("a", int(cfg.MaxBytes)+100)
	request := httptest.NewRequest(http.MethodPost, "/api/user/manage", strings.NewReader(body))

	captured := CaptureBody(httptest.NewRecorder(), request)

	require.NotNil(t, captured)
	assert.Equal(t, int(cfg.MaxBytes), captured.Bytes)
	assert.True(t, captured.Truncated)
	assert.NotEmpty(t, captured.File)

	data, err := os.ReadFile(filepath.Join(cfg.Dir, captured.File))
	require.NoError(t, err)
	assert.Len(t, data, int(cfg.MaxBytes))

	info, err := os.Stat(filepath.Join(cfg.Dir, captured.File))
	require.NoError(t, err)
	if runtime.GOOS != "windows" {
		// Windows 的权限位由 Go 合成，只有非 Windows 才能验证 0600。
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
}

// 同一份正文只落一个文件：CC 洪峰里成百上千个相同请求不该各占一个文件。
func TestCaptureBodyDeduplicatesIdenticalContent(t *testing.T) {
	cfg := useCaptureDir(t)
	body := `{"language":"zhCN"}`

	first := CaptureBody(httptest.NewRecorder(), httptest.NewRequest(http.MethodPut, "/api/user/self", strings.NewReader(body)))
	second := CaptureBody(httptest.NewRecorder(), httptest.NewRequest(http.MethodPut, "/api/user/self", strings.NewReader(body)))
	other := CaptureBody(httptest.NewRecorder(), httptest.NewRequest(http.MethodPut, "/api/user/self", strings.NewReader(`{"language":"en"}`)))

	require.NotNil(t, first)
	require.NotNil(t, second)
	require.NotNil(t, other)
	assert.Equal(t, first.File, second.File, "相同正文复用同一个文件")
	assert.NotEqual(t, first.File, other.File, "不同正文各自一个文件")

	entries, err := os.ReadDir(cfg.Dir)
	require.NoError(t, err)
	assert.Len(t, entries, 2, "目录里只应有两个正文文件")
}

// 中继正文、压缩正文与读请求都不采集。
func TestShouldCaptureOnlyPlainControlPlaneWrites(t *testing.T) {
	relay := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader("{}"))
	assert.False(t, ShouldCapture(relay), "中继正文永远不采集")

	compressed := httptest.NewRequest(http.MethodPost, "/api/user/manage", strings.NewReader("{}"))
	compressed.Header.Set("Content-Encoding", "gzip")
	assert.False(t, ShouldCapture(compressed))

	read := httptest.NewRequest(http.MethodGet, "/api/user/manage", strings.NewReader("{}"))
	assert.False(t, ShouldCapture(read))

	empty := httptest.NewRequest(http.MethodPost, "/api/user/manage", strings.NewReader(""))
	assert.False(t, ShouldCapture(empty))

	control := httptest.NewRequest(http.MethodPost, "/api/user/manage", strings.NewReader("{}"))
	assert.True(t, ShouldCapture(control))
}

// 采集开关关闭时直接跳过，不建目录也不写文件。
func TestCaptureBodySkipsWhenDisabled(t *testing.T) {
	cfg := useCaptureDir(t)
	captureConfigProvider = func() CaptureConfig {
		disabled := cfg
		disabled.Enabled = false
		return disabled
	}
	request := httptest.NewRequest(http.MethodPost, "/api/user/manage", strings.NewReader("{}"))

	assert.Nil(t, CaptureBody(httptest.NewRecorder(), request))
	entries, err := os.ReadDir(cfg.Dir)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

// 清理先按保留期删过期文件，再按总量从最旧的删起。
func TestPruneCapturedBodiesByRetentionAndTotal(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	files := map[string]struct {
		age  time.Duration
		size int
	}{
		"expired.body":  {age: 8 * 24 * time.Hour, size: 100},
		"oldest.body":   {age: 2 * time.Hour, size: 700},
		"middle.body":   {age: time.Hour, size: 700},
		"newest.body":   {age: time.Minute, size: 700},
		"unrelated.txt": {age: 30 * 24 * time.Hour, size: 100},
	}
	for name, file := range files {
		path := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(path, make([]byte, file.size), 0o600))
		stamp := now.Add(-file.age)
		require.NoError(t, os.Chtimes(path, stamp, stamp))
	}

	removed := PruneCapturedBodies(CaptureConfig{Dir: dir, RetentionDays: 7, MaxTotalBytes: 1500})

	assert.Equal(t, 2, removed, "过期文件与最旧的正文文件各删一个")
	assert.NoFileExists(t, filepath.Join(dir, "expired.body"))
	assert.NoFileExists(t, filepath.Join(dir, "oldest.body"))
	assert.FileExists(t, filepath.Join(dir, "middle.body"))
	assert.FileExists(t, filepath.Join(dir, "newest.body"))
	assert.FileExists(t, filepath.Join(dir, "unrelated.txt"), "非正文文件不归采集目录管理")
}

// 数据库里存的文件名只允许纯文件名，避免越权读到日志目录里的其他文件。
func TestReadCapturedBodyRejectsPathTraversal(t *testing.T) {
	previous := *common.LogDir
	*common.LogDir = t.TempDir()
	t.Cleanup(func() { *common.LogDir = previous })

	require.NoError(t, os.MkdirAll(CaptureDir(), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(CaptureDir(), "ok.body"), []byte("ok"), 0o600))

	data, err := ReadCapturedBody("ok.body")
	require.NoError(t, err)
	assert.Equal(t, "ok", string(data))

	for _, name := range []string{"../ok.body", "sub/ok.body", `sub\ok.body`, ""} {
		_, err := ReadCapturedBody(name)
		assert.ErrorIs(t, err, os.ErrNotExist, name)
	}
}

// 清空记录时要把正文文件一起删掉，不能留孤儿文件。
func TestClearCapturedBodiesRemovesBodyFiles(t *testing.T) {
	previous := *common.LogDir
	*common.LogDir = t.TempDir()
	t.Cleanup(func() { *common.LogDir = previous })

	require.NoError(t, os.MkdirAll(CaptureDir(), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(CaptureDir(), "a.body"), []byte("a"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(CaptureDir(), "b.body.tmp"), []byte("b"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(CaptureDir(), "keep.txt"), []byte("k"), 0o600))

	assert.Equal(t, 2, ClearCapturedBodies())
	entries, err := os.ReadDir(CaptureDir())
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "keep.txt", entries[0].Name())
}
