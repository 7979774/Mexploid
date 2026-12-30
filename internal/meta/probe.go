// Package meta は ffprobe / ffmpeg を使って、動画の長さ・解像度・fps の取得とサムネイル生成を行う。
package meta

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Info は動画のメタデータ。
type Info struct {
	DurationMs int64
	Width      int
	Height     int
	Fps        float64
}

type probeJSON struct {
	Streams []struct {
		CodecType    string `json:"codec_type"`
		Width        int    `json:"width"`
		Height       int    `json:"height"`
		AvgFrameRate string `json:"avg_frame_rate"`
		RFrameRate   string `json:"r_frame_rate"`
		Duration     string `json:"duration"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

// ParseFrameRate は "24000/1001" や "30" を fps に変換する。不正・0 除算は 0。
func ParseFrameRate(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "0/0" {
		return 0
	}
	if num, den, ok := strings.Cut(s, "/"); ok {
		n, err1 := strconv.ParseFloat(num, 64)
		d, err2 := strconv.ParseFloat(den, 64)
		if err1 != nil || err2 != nil || d == 0 {
			return 0
		}
		return n / d
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return f
}

// ParseProbe は ffprobe -of json の出力を Info に変換する。
// 長さは format.duration を優先し、無ければ映像ストリームの duration を使う。
func ParseProbe(data []byte) (Info, error) {
	var p probeJSON
	if err := json.Unmarshal(data, &p); err != nil {
		return Info{}, fmt.Errorf("parse ffprobe output: %w", err)
	}
	var info Info
	durSec := parseSeconds(p.Format.Duration)
	for _, s := range p.Streams {
		if s.CodecType != "" && s.CodecType != "video" {
			continue
		}
		info.Width, info.Height = s.Width, s.Height
		info.Fps = ParseFrameRate(s.AvgFrameRate)
		if info.Fps == 0 {
			info.Fps = ParseFrameRate(s.RFrameRate)
		}
		if durSec == 0 {
			durSec = parseSeconds(s.Duration)
		}
		break
	}
	info.DurationMs = int64(math.Round(durSec * 1000))
	// 小数第2位までに丸める(23.976 などを保存しやすく、表示もしやすくする)。
	info.Fps = math.Round(info.Fps*100) / 100
	return info, nil
}

func parseSeconds(s string) float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || f < 0 || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return f
}

// Probe は ffprobe で動画のメタデータを取得する。
func Probe(ctx context.Context, ffprobePath, videoPath string) (Info, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffprobePath,
		"-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=codec_type,width,height,avg_frame_rate,r_frame_rate,duration:format=duration",
		"-of", "json", videoPath)
	hideWindow(cmd)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return Info{}, fmt.Errorf("ffprobe failed (%s): %w: %s", videoPath, err, strings.TrimSpace(errb.String()))
	}
	return ParseProbe(out.Bytes())
}
