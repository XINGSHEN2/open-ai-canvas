package app

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/jpeg"
)

// Extract the primary JPEG without re-encoding pixels or losing EXIF orientation.
// MPF indexes and additional images belong to the MPO container, not this JPEG.
// Non-MPO inputs remain byte-identical; the user's stored original is never changed.
func normalizeMPOPrimary(data []byte) ([]byte, error) {
	if len(data) < 4 || data[0] != 0xff || data[1] != 0xd8 {
		return data, nil
	}
	type span struct{ start, end int }
	var indexes []span
	end := 0
	for pos := 2; pos < len(data); {
		if data[pos] != 0xff {
			pos++
			continue
		}
		start := pos
		for pos < len(data) && data[pos] == 0xff {
			pos++
		}
		if pos >= len(data) {
			break
		}
		marker := data[pos]
		pos++
		if marker == 0 || marker == 0x01 || marker >= 0xd0 && marker <= 0xd7 {
			continue
		}
		if marker == 0xd9 {
			end = pos
			break
		}
		if pos+2 > len(data) {
			break
		}
		length := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		if length < 2 || pos+length > len(data) {
			break
		}
		if marker == 0xe2 && length >= 6 && bytes.Equal(data[pos+2:pos+6], []byte{'M', 'P', 'F', 0}) {
			indexes = append(indexes, span{start, pos + length})
		}
		pos += length
	}
	if len(indexes) == 0 {
		return data, nil
	}
	if end == 0 {
		return nil, errors.New("MPO 参考图片主图不完整，请重新导出为 JPEG")
	}
	result := make([]byte, 0, end)
	last := 0
	for _, index := range indexes {
		result = append(result, data[last:index.start]...)
		last = index.end
	}
	result = append(result, data[last:end]...)
	if _, err := jpeg.DecodeConfig(bytes.NewReader(result)); err != nil {
		return nil, errors.New("MPO 参考图片主图无法解码")
	}
	return result, nil
}
