package audio

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
)

// Metrics holds derived facts about a raw audio clip.
type Metrics struct {
	SizeBytes      int
	SHA256         string
	ContainerBrand string
	DurationMs     int64
}

// Analyze inspects an MP4/M4A blob without external tools.
func Analyze(data []byte) Metrics {
	m := Metrics{SizeBytes: len(data)}
	if len(data) == 0 {
		return m
	}
	sum := sha256.Sum256(data)
	m.SHA256 = hex.EncodeToString(sum[:])
	m.ContainerBrand = parseFTYPBrand(data)
	m.DurationMs = parseDurationMs(data)
	return m
}

func parseFTYPBrand(data []byte) string {
	// ISO BMFF: [size:4][type:4='ftyp'][major_brand:4]...
	if len(data) < 12 {
		return ""
	}
	if string(data[4:8]) != "ftyp" {
		return ""
	}
	return string(data[8:12])
}

func parseDurationMs(data []byte) int64 {
	// Walk top-level boxes looking for moov -> mvhd.
	offset := 0
	for offset+8 <= len(data) {
		size := int(binary.BigEndian.Uint32(data[offset : offset+4]))
		boxType := string(data[offset+4 : offset+8])
		if size < 8 {
			break
		}
		end := offset + size
		if end > len(data) {
			break
		}
		body := data[offset+8 : end]
		switch boxType {
		case "moov":
			if d := parseMVHD(body); d > 0 {
				return d
			}
		}
		offset = end
	}
	return 0
}

func parseMVHD(moov []byte) int64 {
	offset := 0
	for offset+8 <= len(moov) {
		size := int(binary.BigEndian.Uint32(moov[offset : offset+4]))
		boxType := string(moov[offset+4 : offset+8])
		if size < 8 {
			break
		}
		end := offset + size
		if end > len(moov) {
			break
		}
		if boxType == "mvhd" {
			return parseMVHDDuration(moov[offset+8 : end])
		}
		offset = end
	}
	return 0
}

func parseMVHDDuration(mvhd []byte) int64 {
	if len(mvhd) < 28 {
		return 0
	}
	version := mvhd[0]
	var timescale uint32
	var duration uint64
	switch version {
	case 0:
		if len(mvhd) < 24 {
			return 0
		}
		timescale = binary.BigEndian.Uint32(mvhd[12:16])
		duration = uint64(binary.BigEndian.Uint32(mvhd[16:20]))
	case 1:
		if len(mvhd) < 32 {
			return 0
		}
		timescale = binary.BigEndian.Uint32(mvhd[20:24])
		duration = binary.BigEndian.Uint64(mvhd[24:32])
	default:
		return 0
	}
	if timescale == 0 {
		return 0
	}
	ms := duration * 1000 / uint64(timescale)
	if ms > 1_000_000_000 {
		return 0
	}
	return int64(ms)
}

// FormatDuration renders a human-readable duration for logs.
func FormatDuration(ms int64) string {
	if ms <= 0 {
		return "unknown"
	}
	if ms < 1000 {
		return fmt.Sprintf("%dms", ms)
	}
	sec := ms / 1000
	rem := ms % 1000
	return fmt.Sprintf("%d.%03ds", sec, rem)
}
