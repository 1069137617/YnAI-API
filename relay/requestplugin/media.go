package requestplugin

import (
	"bytes"
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/MoeForge/moego/webp"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/requestpatch"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/tidwall/gjson"
	"golang.org/x/image/draw"
	"golang.org/x/image/riff"
	"golang.org/x/image/vp8"
	"golang.org/x/image/vp8l"
	_ "golang.org/x/image/webp"
	"golang.org/x/sync/semaphore"
)

// Limits of media.reencode.
const (
	maxReencodeBytes  = 20 << 20
	maxReencodePixels = 40_000_000
	// maxEncodeCacheEntry 是缓存单条编码结果的上限：再大的图会把别的条目全挤掉。
	maxEncodeCacheEntry = 8 << 20
)

// imageEncodeEntry 是一张图的重编码结果：encoded 是编码器产出的字节，为 nil
// 表示编码后没有变小、正文保持原样；其余字段是公开记录要报告的来源与结果。
type imageEncodeEntry struct {
	key       [sha256.Size]byte
	encoded   []byte
	mime      string
	fromBytes int
	lossless  bool
}

// imageEncodeCache 按「原图字节 + 效果参数」缓存重编码结果，这样把同一张截图
// 再发一次（agent 的常见做法）就不用再付一次编码开销。淘汰从最久未使用的那条
// 开始，总量不超过 limit 字节。
type imageEncodeCache struct {
	mu      sync.Mutex
	list    *list.List
	entries map[[sha256.Size]byte]*list.Element
	bytes   int64
	limit   int64
}

var (
	encodeCacheOnce sync.Once
	encodeCache     *imageEncodeCache
)

// processImageEncodeCache 在启动读入 .env 之后再定缓存容量：
// IMAGE_REENCODE_CACHE_MB，设为 0 即关闭缓存。
func processImageEncodeCache() *imageEncodeCache {
	encodeCacheOnce.Do(func() {
		encodeCache = &imageEncodeCache{
			list:    list.New(),
			entries: map[[sha256.Size]byte]*list.Element{},
			limit:   int64(common.GetEnvOrDefault("IMAGE_REENCODE_CACHE_MB", 64)) << 20,
		}
	})
	return encodeCache
}

// get 取出 key 的结果，并把它记为最近使用。
func (c *imageEncodeCache) get(key [sha256.Size]byte) (imageEncodeEntry, bool) {
	if c == nil || c.limit <= 0 {
		return imageEncodeEntry{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	element, ok := c.entries[key]
	if !ok {
		return imageEncodeEntry{}, false
	}
	c.list.MoveToFront(element)
	return *(element.Value.(*imageEncodeEntry)), true
}

// put 存入结果，必要时淘汰最久未使用的条目直到放得下。
func (c *imageEncodeCache) put(entry imageEncodeEntry) {
	if c == nil || c.limit <= 0 || len(entry.encoded) > maxEncodeCacheEntry || len(entry.encoded) > int(c.limit) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if element, ok := c.entries[entry.key]; ok {
		stored := element.Value.(*imageEncodeEntry)
		c.bytes -= int64(len(stored.encoded))
		*stored = entry
		c.bytes += int64(len(entry.encoded))
		c.list.MoveToFront(element)
	} else {
		c.bytes += int64(len(entry.encoded))
		c.entries[entry.key] = c.list.PushFront(&entry)
	}
	for c.bytes > c.limit {
		oldest := c.list.Back()
		if oldest == nil {
			break
		}
		stored := c.list.Remove(oldest).(*imageEncodeEntry)
		c.bytes -= int64(len(stored.encoded))
		delete(c.entries, stored.key)
	}
}

// reencodeKey 用原图字节与效果参数给重编码结果取键：编码结果不依赖别的输入。
func reencodeKey(item inlineMedia, effect requestpatch.Effect) [sha256.Size]byte {
	hash := sha256.New()
	hash.Write([]byte(effect.Format))
	hash.Write([]byte{0})
	hash.Write([]byte(strconv.Itoa(effect.Quality)))
	hash.Write([]byte{0})
	hash.Write([]byte(strconv.Itoa(effect.MaxSide)))
	hash.Write([]byte{0})
	hash.Write([]byte(item.data))
	var key [sha256.Size]byte
	hash.Sum(key[:0])
	return key
}

// reencodeEffect 把一张已编码的图变成效果：替换媒体字符串与其 mime 的
// json.patch 操作，以及公开记录用的变更；编码没有变小时两者都为空。
func reencodeEffect(item inlineMedia, entry imageEncodeEntry) ([]requestpatch.Operation, *relaycommon.RequestPluginMediaChange, error) {
	if entry.encoded == nil {
		return nil, nil, nil
	}
	payload := base64.StdEncoding.EncodeToString(entry.encoded)
	if item.mimePath == "" {
		payload = "data:" + entry.mime + ";base64," + payload
	}
	value, err := common.Marshal(payload)
	if err != nil {
		return nil, nil, err
	}
	ops := []requestpatch.Operation{{Op: "replace", Path: item.path, Value: value}}
	if item.mimePath != "" {
		mimeValue, err := common.Marshal(entry.mime)
		if err != nil {
			return nil, nil, err
		}
		ops = append(ops, requestpatch.Operation{Op: "replace", Path: item.mimePath, Value: mimeValue})
	}
	return ops, &relaycommon.RequestPluginMediaChange{
		From:     relaycommon.RequestPluginMediaForm{Mime: item.mime, Bytes: entry.fromBytes},
		To:       relaycommon.RequestPluginMediaForm{Mime: entry.mime, Bytes: len(entry.encoded)},
		Lossless: entry.lossless,
	}, nil
}

type imageReencodePool struct {
	slots  *semaphore.Weighted
	encode func(context.Context, inlineMedia, requestpatch.Effect) ([]requestpatch.Operation, *relaycommon.RequestPluginMediaChange, error)
}

// Read the process limit after startup has loaded .env.
var processImageEncoders = sync.OnceValue(func() *imageReencodePool {
	limit := common.GetEnvOrDefault("IMAGE_REENCODE_CONCURRENCY", 0)
	if limit <= 0 {
		limit = runtime.GOMAXPROCS(0)
	}
	return &imageReencodePool{slots: semaphore.NewWeighted(int64(limit)), encode: reencodeMedia}
})

// inlineMedia is one inline media string of a JSON body: a base64 data URL,
// or the data of a Claude base64 source, a Gemini inline data part or a chat
// input_audio part, whose mime type or audio format is a sibling member.
type inlineMedia struct {
	// path is the JSON Pointer of the media string.
	path string
	// mimePath is the JSON Pointer of the sibling mime type member; empty
	// for a data URL and for input_audio.
	mimePath string
	mime     string
	// data is the base64 payload.
	data string
	// filename is the sibling filename member of a chat or Responses file.
	filename string
	// audio marks input_audio data, whose format names its mime type.
	audio bool
}

// size is the decoded byte length of the payload.
func (m inlineMedia) size() int {
	return len(m.data)*3/4 - strings.Count(m.data[max(0, len(m.data)-2):], "=")
}

// dimensions reads the pixel size of an image from its header; zero when the
// media is not an image the host decodes.
func (m inlineMedia) dimensions() (int, int) {
	if !strings.HasPrefix(m.mime, "image/") {
		return 0, 0
	}
	config, _, err := image.DecodeConfig(base64.NewDecoder(base64.StdEncoding, strings.NewReader(m.data)))
	if err != nil {
		return 0, 0
	}
	return config.Width, config.Height
}

// mediaSpan 是一处媒体字符串在正文里的字节区间，视图用占位符替换的就是它。
type mediaSpan struct {
	start int
	end   int
}

// scanMedia 找出 JSON 正文里的内联媒体，返回把每处媒体字符串换成 "[media:N]"
// 的视图，也就是阶段钩子读到的正文。遍历只记下媒体字符串的位置，视图是正文的一
// 次整段复制再替换这些区间，比逐个 JSON 记号重建整包便宜得多。
func scanMedia(body []byte) ([]byte, []inlineMedia) {
	if !bytes.Contains(body, []byte("base64")) && !bytes.Contains(body, []byte("nlineData")) && !bytes.Contains(body, []byte("nline_data")) && !bytes.Contains(body, []byte("input_audio")) {
		return body, nil
	}
	var spans []mediaSpan
	var media []inlineMedia
	walkMedia(gjson.ParseBytes(body), "", "", &spans, &media)
	if len(media) == 0 {
		return body, nil
	}
	view := make([]byte, 0, len(body))
	prev := 0
	for index, span := range spans {
		view = append(view, body[prev:span.start]...)
		view = append(view, `"[media:`...)
		view = strconv.AppendInt(view, int64(index), 10)
		view = append(view, ']', '"')
		prev = span.end
	}
	view = append(view, body[prev:]...)
	return view, media
}

func walkMedia(value gjson.Result, pointer, key string, spans *[]mediaSpan, media *[]inlineMedia) {
	switch {
	case value.IsObject():
		mimeMember := ""
		if value.Get("type").Str == "base64" && value.Get("media_type").Type == gjson.String {
			mimeMember = "media_type"
		} else if key == "inlineData" || key == "inline_data" {
			for _, name := range []string{"mimeType", "mime_type"} {
				if value.Get(name).Type == gjson.String {
					mimeMember = name
				}
			}
		} else if key == "input_audio" && value.Get("format").Type == gjson.String {
			mimeMember = "format"
		}
		own := len(*media)
		filename := ""
		value.ForEach(func(name, member gjson.Result) bool {
			memberPointer := pointer + "/" + escapePointer(name.String())
			if mimeMember != "" && name.String() == "data" && member.Type == gjson.String {
				item := inlineMedia{path: memberPointer, mimePath: pointer + "/" + mimeMember, mime: value.Get(mimeMember).Str, data: member.Str}
				if mimeMember == "format" {
					item.mimePath, item.mime, item.audio = "", "audio/"+strings.ToLower(item.mime), true
				}
				addMedia(spans, media, item, member)
				return true
			}
			if name.String() == "filename" && member.Type == gjson.String {
				filename = member.Str
			}
			walkMedia(member, memberPointer, name.String(), spans, media)
			return true
		})
		// A file's name is a sibling of its data URL.
		for index := own; filename != "" && index < len(*media); index++ {
			if item := &(*media)[index]; strings.LastIndexByte(item.path, '/') == len(pointer) && strings.HasPrefix(item.path, pointer) {
				item.filename = filename
			}
		}
	case value.IsArray():
		index := 0
		value.ForEach(func(_, item gjson.Result) bool {
			walkMedia(item, pointer+"/"+strconv.Itoa(index), "", spans, media)
			index++
			return true
		})
	case value.Type == gjson.String:
		if header, data, found := strings.Cut(value.Str, ","); found && strings.HasPrefix(header, "data:") && strings.HasSuffix(header, ";base64") {
			mime, _, _ := strings.Cut(strings.TrimPrefix(header, "data:"), ";")
			addMedia(spans, media, inlineMedia{path: pointer, mime: mime, data: data}, value)
		}
	}
}

// addMedia 记下一处媒体字符串（raw 是它在正文里的原文），视图那个位置换成占位符。
func addMedia(spans *[]mediaSpan, media *[]inlineMedia, item inlineMedia, raw gjson.Result) {
	*spans = append(*spans, mediaSpan{start: raw.Index, end: raw.Index + len(raw.Raw)})
	*media = append(*media, item)
}

func escapePointer(token string) string {
	return strings.ReplaceAll(strings.ReplaceAll(token, "~", "~0"), "/", "~1")
}

type mediaReencodeResult struct {
	ops    []requestpatch.Operation
	change *relaycommon.RequestPluginMediaChange
	err    error
}

// reencode returns one result per effect, in the order the plugin supplied.
// Each request waits for only its next image so other requests can take a turn.
func (p *imageReencodePool) reencode(ctx context.Context, media []inlineMedia, effects []requestpatch.Effect) []mediaReencodeResult {
	results := make([]mediaReencodeResult, len(effects))
	admission, stop := context.WithCancel(ctx)
	defer stop()
	var workers sync.WaitGroup
	for i, effect := range effects {
		item := media[effect.Media]
		if item.size() > maxReencodeBytes {
			continue
		}
		if err := p.slots.Acquire(admission, 1); err != nil {
			results[i].err = err
			break
		}
		result := &results[i]
		encode := func() {
			defer func() {
				if recover() != nil {
					result.err = fmt.Errorf("media %s cannot be encoded", item.path)
				}
				if result.err != nil {
					// Stop admitting work. Earlier images finish so their errors
					// are still reported in effect order.
					stop()
				}
				p.slots.Release(1)
			}()
			result.ops, result.change, result.err = p.encode(ctx, item, effect)
		}
		if i == len(effects)-1 {
			encode()
		} else {
			workers.Go(encode)
		}
	}
	workers.Wait()
	return results
}

// reencodeMedia decodes an inline image and encodes it again as a
// media.reencode effect asks. It returns the json.patch operations that
// replace the media string and its mime type, and the change for the public
// record; none when the new bytes are not smaller or the image is an
// animated GIF or over the limits.
func reencodeMedia(ctx context.Context, item inlineMedia, effect requestpatch.Effect) ([]requestpatch.Operation, *relaycommon.RequestPluginMediaChange, error) {
	cache := processImageEncodeCache()
	key := reencodeKey(item, effect)
	if entry, ok := cache.get(key); ok {
		return reencodeEffect(item, entry)
	}
	raw, err := base64.StdEncoding.DecodeString(item.data)
	if err != nil {
		return nil, nil, fmt.Errorf("media %s is not valid base64", item.path)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, nil, fmt.Errorf("media %s is not a jpeg, png, gif or webp image", item.path)
	}
	if int64(config.Width)*int64(config.Height) > maxReencodePixels || format == "gif" && gifAnimated(raw) {
		return nil, nil, nil
	}
	// With a VP8X chunk the size read above is the canvas the chunk declares,
	// while the decoder decodes the frame at its own size: the two must agree
	// for the pixel bound to hold.
	if format == "webp" {
		if width, height, err := webpFrameSize(raw); err != nil || width != config.Width || height != config.Height {
			return nil, nil, fmt.Errorf("media %s cannot be decoded", item.path)
		}
	}
	if err = ctx.Err(); err != nil {
		return nil, nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, nil, fmt.Errorf("media %s cannot be decoded", item.path)
	}
	bounds := img.Bounds()
	if longest := max(bounds.Dx(), bounds.Dy()); effect.MaxSide > 0 && longest > effect.MaxSide {
		width := max(1, bounds.Dx()*effect.MaxSide/longest)
		height := max(1, bounds.Dy()*effect.MaxSide/longest)
		scaled := image.NewNRGBA(image.Rect(0, 0, width, height))
		draw.CatmullRom.Scale(scaled, scaled.Bounds(), img, bounds, draw.Src, nil)
		img = scaled
	}
	opaque, known := img.(interface{ Opaque() bool })
	transparent := !known || !opaque.Opaque()
	target := effect.Format
	if target == "auto" {
		target = "jpeg"
		if transparent {
			target = "png"
		}
	}
	if err = ctx.Err(); err != nil {
		return nil, nil, err
	}
	var encoded bytes.Buffer
	switch target {
	case "jpeg":
		if transparent {
			canvas := image.NewRGBA(img.Bounds())
			draw.Draw(canvas, canvas.Bounds(), image.White, image.Point{}, draw.Src)
			draw.Draw(canvas, canvas.Bounds(), img, img.Bounds().Min, draw.Over)
			img = canvas
		}
		quality := effect.Quality
		if quality == 0 {
			quality = jpeg.DefaultQuality
		}
		err = jpeg.Encode(&encoded, img, &jpeg.Options{Quality: quality})
	case "png":
		err = png.Encode(&encoded, img)
	case "webp":
		err = webp.Encode(&encoded, img)
	default:
		return nil, nil, fmt.Errorf("format %q is not supported", effect.Format)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("media %s cannot be encoded as %s", item.path, target)
	}
	if encoded.Len() >= len(raw) {
		// 图片保持原样；同一张图再来一次时也能省掉编码器。
		cache.put(imageEncodeEntry{key: key, mime: "image/" + target, fromBytes: len(raw), lossless: target != "jpeg"})
		return nil, nil, nil
	}
	entry := imageEncodeEntry{
		key:       key,
		encoded:   bytes.Clone(encoded.Bytes()),
		mime:      "image/" + target,
		fromBytes: len(raw),
		lossless:  target != "jpeg",
	}
	cache.put(entry)
	return reencodeEffect(item, entry)
}

// webpFrameSize reads the size of a WebP image's frame from the header of
// its first VP8 or VP8L chunk.
func webpFrameSize(data []byte) (int, int, error) {
	_, chunks, err := riff.NewReader(bytes.NewReader(data))
	if err != nil {
		return 0, 0, err
	}
	for {
		id, length, chunk, err := chunks.Next()
		if err != nil {
			return 0, 0, err
		}
		switch id {
		case riff.FourCC{'V', 'P', '8', ' '}:
			decoder := vp8.NewDecoder()
			decoder.Init(chunk, int(length))
			header, err := decoder.DecodeFrameHeader()
			return header.Width, header.Height, err
		case riff.FourCC{'V', 'P', '8', 'L'}:
			config, err := vp8l.DecodeConfig(chunk)
			return config.Width, config.Height, err
		}
	}
}

// gifAnimated reports a GIF with more than one image. It walks the block
// structure without decoding any pixels.
func gifAnimated(data []byte) bool {
	if len(data) < 13 {
		return false
	}
	position := 13
	if data[10]&0x80 != 0 {
		position += 3 << (data[10]&7 + 1)
	}
	frames := 0
	for position < len(data) {
		switch data[position] {
		case 0x21: // extension: introducer and label, then data sub-blocks
			position += 2
		case 0x2C: // image descriptor
			if frames++; frames > 1 {
				return true
			}
			if position+10 > len(data) {
				return false
			}
			flags := data[position+9]
			position += 10
			if flags&0x80 != 0 {
				position += 3 << (flags&7 + 1)
			}
			position++ // LZW minimum code size
		default: // trailer
			return false
		}
		for position < len(data) && data[position] != 0 {
			position += int(data[position]) + 1
		}
		position++
	}
	return false
}
