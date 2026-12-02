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
package middleware

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 命中记录里的请求体必须先打码再截断，任何凭据都不允许落明文。
func TestSanitizeWAFBody(t *testing.T) {
	tests := []struct {
		name        string
		head        []byte
		contentType string
		want        string
		contains    []string
		excludes    []string
	}{
		{
			name:        "JSON 里的 key 与 password 打码",
			head:        []byte(`{"name":"demo","key":"sk-abcdef","password":"p@ssw0rd"}`),
			contentType: "application/json; charset=utf-8",
			contains:    []string{`"key":"***"`, `"password":"***"`, `"name":"demo"`},
			excludes:    []string{"sk-abcdef", "p@ssw0rd"},
		},
		{
			name:        "表单正文复用查询串打码",
			head:        []byte("name=demo&api_key=sk-abcdef&token=t0ken"),
			contentType: "application/x-www-form-urlencoded",
			contains:    []string{"name=demo", "api_key=%2A%2A%2A", "token=%2A%2A%2A"},
			excludes:    []string{"sk-abcdef", "t0ken"},
		},
		{
			name:        "空正文不产生记录内容",
			head:        nil,
			contentType: "application/json",
			want:        "",
		},
		{
			name:        "二进制正文被清理成合法 UTF-8",
			head:        []byte{0x7b, 0x22, 0xff, 0xfe, 0x22, 0x3a, 0x31, 0x7d},
			contentType: "application/octet-stream",
			want:        `{"":1}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := sanitizeWAFBody(test.head, test.contentType)
			if test.want != "" || len(test.head) == 0 {
				assert.Equal(t, test.want, got)
			}
			for _, want := range test.contains {
				assert.Contains(t, got, want)
			}
			for _, exclude := range test.excludes {
				assert.NotContains(t, got, exclude)
			}
		})
	}
}

// 超长正文按字节截断时必须退回完整字符边界，否则 MySQL 的 utf8mb4 会拒绝写入。
func TestSanitizeWAFBodyTruncatesOnRuneBoundary(t *testing.T) {
	head := []byte(strings.Repeat("a", wafBodyRecordLimit-1) + "中文")
	got := sanitizeWAFBody(head, "application/json")

	require.NotEmpty(t, got)
	assert.LessOrEqual(t, len(got), wafBodyRecordLimit)
	assert.True(t, utf8.ValidString(got))
}
