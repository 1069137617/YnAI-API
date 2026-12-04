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
package requestplugin

import (
	"bytes"
	"container/list"
	"crypto/sha256"
	"encoding/base64"
	"image"
	"image/png"
	"testing"

	"github.com/QuantumNous/new-api/pkg/requestpatch"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 一处媒体字符串的各种写法都要被扫描成占位符，并且路径、mime 与文件名对得上：
// 视图只替换媒体字符串本身，正文其余字节保持原样。
func TestScanMediaReadsEveryMediaShape(t *testing.T) {
	const payload = "QUJD"
	tests := []struct {
		name  string
		body  string
		view  string
		media []inlineMedia
	}{
		{
			name:  "聊天图片的 data URL",
			body:  `{"messages":[{"content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,QUJD"}}]}]}`,
			view:  `{"messages":[{"content":[{"type":"image_url","image_url":{"url":"[media:0]"}}]}]}`,
			media: []inlineMedia{{path: "/messages/0/content/0/image_url/url", mime: "image/png", data: payload}},
		},
		{
			name:  "Claude 的 base64 source，mime 在同级 media_type",
			body:  `{"content":[{"type":"image","source":{"type":"base64","media_type":"image/jpeg","data":"QUJD"}}]}`,
			view:  `{"content":[{"type":"image","source":{"type":"base64","media_type":"image/jpeg","data":"[media:0]"}}]}`,
			media: []inlineMedia{{path: "/content/0/source/data", mimePath: "/content/0/source/media_type", mime: "image/jpeg", data: payload}},
		},
		{
			name:  "Gemini 的 inlineData，mime 在同级 mimeType",
			body:  `{"contents":[{"parts":[{"inlineData":{"mimeType":"image/png","data":"QUJD"}}]}]}`,
			view:  `{"contents":[{"parts":[{"inlineData":{"mimeType":"image/png","data":"[media:0]"}}]}]}`,
			media: []inlineMedia{{path: "/contents/0/parts/0/inlineData/data", mimePath: "/contents/0/parts/0/inlineData/mimeType", mime: "image/png", data: payload}},
		},
		{
			name:  "聊天音频的 input_audio，format 就是 mime",
			body:  `{"messages":[{"content":[{"type":"input_audio","input_audio":{"data":"QUJD","format":"WAV"}}]}]}`,
			view:  `{"messages":[{"content":[{"type":"input_audio","input_audio":{"data":"[media:0]","format":"WAV"}}]}]}`,
			media: []inlineMedia{{path: "/messages/0/content/0/input_audio/data", mime: "audio/wav", data: payload, audio: true}},
		},
		{
			name:  "上传文件的 data URL，文件名取同级 filename",
			body:  `{"file":{"filename":"a.pdf","file_data":"data:application/pdf;base64,QUJD"}}`,
			view:  `{"file":{"filename":"a.pdf","file_data":"[media:0]"}}`,
			media: []inlineMedia{{path: "/file/file_data", mime: "application/pdf", data: payload, filename: "a.pdf"}},
		},
		{
			name: "同一正文的多份媒体按出现顺序编号",
			body: `{"messages":[{"content":[{"image_url":{"url":"data:image/png;base64,QUJD"}},{"image_url":{"url":"data:image/webp;base64,QUJD"}}]}]}`,
			view: `{"messages":[{"content":[{"image_url":{"url":"[media:0]"}},{"image_url":{"url":"[media:1]"}}]}]}`,
			media: []inlineMedia{
				{path: "/messages/0/content/0/image_url/url", mime: "image/png", data: payload},
				{path: "/messages/0/content/1/image_url/url", mime: "image/webp", data: payload},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			view, media := scanMedia([]byte(test.body))
			require.Equal(t, test.view, string(view))
			require.Equal(t, test.media, media)
		})
	}
}

// 没有媒体的正文不复制、不改写：视图就是原切片本身。
func TestScanMediaKeepsBodiesWithoutMedia(t *testing.T) {
	for _, body := range []string{
		`{"model":"gpt","messages":[{"role":"user","content":"hi"}]}`,
		`{"model":"gpt","messages":[{"role":"user","content":"base64 不是媒体本身"}]}`,
		`{"model":"gpt","input_audio":{}}`,
	} {
		raw := []byte(body)
		view, media := scanMedia(raw)
		require.Empty(t, media)
		require.Same(t, &raw[0], &view[0], "无媒体的正文必须原样返回")
	}
}

// 同一阶段的多个实例读同一份正文，扫描只该发生一次；正文被某个实例改过之后
// 才需要重新扫描。
func TestMediaViewScansOncePerBody(t *testing.T) {
	body := []byte(`{"messages":[{"content":[{"image_url":{"url":"data:image/png;base64,QUJD"}}]}]}`)
	var view mediaView
	first, firstMedia := view.of(nil, body)
	second, secondMedia := view.of(nil, body)
	require.Len(t, firstMedia, 1)
	require.Same(t, &first[0], &second[0], "同一份正文应当复用同一次扫描")
	require.Same(t, &firstMedia[0], &secondMedia[0])

	patched := []byte(`{"messages":[{"content":[{"image_url":{"url":"data:image/png;base64,QUJD"}},{"image_url":{"url":"data:image/png;base64,QUJD"}}]}]}`)
	third, thirdMedia := view.of(nil, patched)
	require.Len(t, thirdMedia, 2)
	require.NotSame(t, &first[0], &third[0])

	// 表单正文按文本字段读，没有媒体。
	form := &formBody{}
	formView, formMedia := view.of(form, body)
	require.Empty(t, formMedia)
	require.Equal(t, body, formView)
}

// 重编码缓存按最近最少使用淘汰，并尊重容量上限。
func TestImageEncodeCacheEvictsLeastRecentlyUsed(t *testing.T) {
	cache := &imageEncodeCache{list: list.New(), entries: map[[sha256.Size]byte]*list.Element{}, limit: 8}
	key := func(fill byte) [sha256.Size]byte {
		var value [sha256.Size]byte
		value[0] = fill
		return value
	}
	cache.put(imageEncodeEntry{key: key(1), encoded: []byte("aaaa"), mime: "image/jpeg"})
	cache.put(imageEncodeEntry{key: key(2), encoded: []byte("bbbb"), mime: "image/jpeg"})
	entry, ok := cache.get(key(1))
	require.True(t, ok)
	require.Equal(t, []byte("aaaa"), entry.encoded)

	cache.put(imageEncodeEntry{key: key(3), encoded: []byte("cccc"), mime: "image/jpeg"})
	_, ok = cache.get(key(2))
	assert.False(t, ok, "最久没用的那条应当被淘汰")
	_, ok = cache.get(key(1))
	assert.True(t, ok)
	_, ok = cache.get(key(3))
	assert.True(t, ok)

	// 单条超过容量上限的编码结果不缓存。
	cache.put(imageEncodeEntry{key: key(4), encoded: make([]byte, 9), mime: "image/jpeg"})
	_, ok = cache.get(key(4))
	assert.False(t, ok)
}

// 编码参数参与缓存键：改了格式、质量或最长边就是另一份结果。
func TestReencodeKeyNamesTheSettings(t *testing.T) {
	item := inlineMedia{path: "/image", mime: "image/png", data: "QUJD"}
	base := requestpatch.Effect{Type: requestpatch.EffectMediaReencode, Format: "jpeg", Quality: 85, MaxSide: 2048}
	require.Equal(t, reencodeKey(item, base), reencodeKey(item, base))
	for _, other := range []requestpatch.Effect{
		{Format: "webp", Quality: 85, MaxSide: 2048},
		{Format: "jpeg", Quality: 60, MaxSide: 2048},
		{Format: "jpeg", Quality: 85, MaxSide: 1024},
	} {
		assert.NotEqual(t, reencodeKey(item, base), reencodeKey(item, other))
	}
	other := inlineMedia{path: "/image", mime: "image/png", data: "QUJE"}
	assert.NotEqual(t, reencodeKey(item, base), reencodeKey(other, base))
}

// 同一张图片用同一组参数重编码两次，第二次直接命中缓存：结果一致，且不再
// 走解码与编码。
func TestReencodeMediaReusesItsCache(t *testing.T) {
	cache := processImageEncodeCache()
	if cache.limit <= 0 {
		t.Skip("重编码缓存已关闭")
	}

	// 噪声图放大后编码成 JPEG 一定更小，走的是真正编码出结果的那条路径。
	noise := image.NewNRGBA(image.Rect(0, 0, 200, 200))
	for y := range 200 {
		for x := range 200 {
			offset := noise.PixOffset(x, y)
			noise.Pix[offset+0] = byte(x*13 + y*7)
			noise.Pix[offset+1] = byte(x*3 + y*29)
			noise.Pix[offset+2] = byte(x*y*5 + y)
			noise.Pix[offset+3] = 255
		}
	}
	var shrinking bytes.Buffer
	require.NoError(t, png.Encode(&shrinking, noise))
	item := inlineMedia{path: "/messages/0/content/0/image_url/url", mime: "image/png", data: base64.StdEncoding.EncodeToString(shrinking.Bytes())}
	effect := requestpatch.Effect{Type: requestpatch.EffectMediaReencode, Format: "jpeg", Quality: 85}

	ops, change, err := reencodeMedia(t.Context(), item, effect)
	require.NoError(t, err)
	require.NotNil(t, change)
	require.NotEmpty(t, ops)
	secondOps, secondChange, err := reencodeMedia(t.Context(), item, effect)
	require.NoError(t, err)
	assert.Equal(t, ops, secondOps)
	assert.Equal(t, change, secondChange)

	entry, ok := cache.get(reencodeKey(item, effect))
	require.True(t, ok, "第一次编码应当把结果放进缓存")
	require.NotEmpty(t, entry.encoded)

	// 编码后没有变小的图片同样记住，省掉再一次无用的编码。
	flat := image.NewGray(image.Rect(0, 0, 8, 8))
	var kept bytes.Buffer
	require.NoError(t, png.Encode(&kept, flat))
	keptItem := inlineMedia{path: "/image", mime: "image/png", data: base64.StdEncoding.EncodeToString(kept.Bytes())}
	keptOps, keptChange, err := reencodeMedia(t.Context(), keptItem, effect)
	require.NoError(t, err)
	require.Nil(t, keptChange)
	require.Empty(t, keptOps)
	entry, ok = cache.get(reencodeKey(keptItem, effect))
	require.True(t, ok)
	require.Nil(t, entry.encoded, "没有变小的结果以空编码记住")
}
