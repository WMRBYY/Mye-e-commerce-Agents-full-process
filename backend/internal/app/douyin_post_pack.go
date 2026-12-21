package app

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"yingce/backend/internal/model"
)

const (
	douyinBGMDefaultVolume = 0.14
	douyinBGMSampleRate    = 48000
	douyinDisclaimerText   = "本视频含 AI 生成内容，剧情为虚构演绎"
)

var douyinBGMPreviewCache sync.Map // map[string][]byte

func hasFFmpegToolchain() bool {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return false
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return false
	}
	return true
}

func normalizeDouyinBGMMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "off", "none":
		return strings.ToLower(strings.TrimSpace(mode))
	case "auto", "scifi", "upbeat", "drama", "custom":
		return strings.ToLower(strings.TrimSpace(mode))
	default:
		return ""
	}
}

func resolveDouyinBGMStyle(mode, workCategory string) string {
	switch normalizeDouyinBGMMode(mode) {
	case "", "off", "none", "custom":
		return ""
	case "auto":
		switch workCategory {
		case "alien-science":
			return "scifi"
		case "drama":
			return "drama"
		default:
			return "upbeat"
		}
	case "scifi", "upbeat", "drama":
		return strings.ToLower(strings.TrimSpace(mode))
	default:
		return ""
	}
}

// DouyinBGMPreviewWAV returns a cached 12-second stereo 48kHz PCM WAV preview
// for built-in Douyin BGM styles so users can audition tracks before generating.
func (s *Service) DouyinBGMPreviewWAV(style string) ([]byte, error) {
	resolved := resolveDouyinBGMStyle(style, "")
	if resolved == "" {
		return nil, BadAuthRequest("BGM 风格无效，可选 scifi / drama / upbeat")
	}
	if cached, ok := douyinBGMPreviewCache.Load(resolved); ok {
		return cached.([]byte), nil
	}
	wav, err := synthesizeDouyinBGMWavBytes(resolved, 12000)
	if err != nil {
		return nil, err
	}
	douyinBGMPreviewCache.Store(resolved, wav)
	return wav, nil
}

// generateDouyinBGMWav writes a rhythmic, royalty-free stereo 48kHz 16-bit PCM WAV loop
// tailored to Douyin commerce moods (designed to stay restrained inside the 800Hz-2.5kHz vocal band).
func generateDouyinBGMWav(style string, durationMs int64, outPath string) error {
	wav, err := synthesizeDouyinBGMWavBytes(style, durationMs)
	if err != nil || len(wav) == 0 {
		return err
	}
	if err := os.WriteFile(outPath, wav, 0o600); err != nil {
		return fmt.Errorf("写入 BGM 文件失败: %w", err)
	}
	return nil
}

func synthesizeDouyinBGMWavBytes(style string, durationMs int64) ([]byte, error) {
	resolved := resolveDouyinBGMStyle(style, "")
	if resolved == "" {
		return nil, nil
	}
	// Deterministic PRNG for crisp hi-hat / clap noise bursts (reproducible output & tests).
	var rng uint32 = 0x9e3779b9
	nextNoise := func() float64 {
		rng ^= rng << 13
		rng ^= rng >> 17
		rng ^= rng << 5
		return float64(rng)/float64(math.MaxUint32)*2.0 - 1.0
	}

	var bpm float64
	var bars int
	switch resolved {
	case "scifi":
		// 118 BPM playful mysterious alien-observation electronic groove (4 bars / ~8.14s, 8 bars / ~16.27s)
		bpm = 118.0
		bars = 8
	case "drama":
		// 108 BPM punchy cinematic tension ostinato
		bpm = 108.0
		bars = 8
	default:
		// 122 BPM bouncy Douyin commerce upbeat groove
		bpm = 122.0
		bars = 8
	}
	if durationMs > 0 && durationMs < 10000 {
		bars = 4
	}
	beatPeriod := 60.0 / bpm
	barDuration := beatPeriod * 4.0
	loopSec := barDuration * float64(bars)
	totalSamples := int(math.Round(loopSec * float64(douyinBGMSampleRate)))
	if totalSamples <= 0 {
		return nil, fmt.Errorf("BGM 时长无效")
	}

	// Harmonic progressions (Hz):
	// scifi:  D2 -> Bb1 -> G1 -> A1 (classic mysterious Phrygian/D-minor tension)
	// drama:  A1 -> F1 -> C2 -> G1 (cinematic rising conflict)
	// upbeat: C2 -> A1 -> F1 -> G1 (bright commercial groove)
	var bassRoots []float64
	var arpPatterns [][]float64
	switch resolved {
	case "scifi":
		bassRoots = []float64{73.42, 58.27, 49.00, 55.00}
		arpPatterns = [][]float64{
			{293.66, 349.23, 440.00, 466.16, 440.00, 349.23, 329.63, 392.00}, // Dm / b6 quirk
			{233.08, 293.66, 349.23, 440.00, 349.23, 293.66, 261.63, 349.23}, // Bbmaj7
			{196.00, 233.08, 293.66, 349.23, 293.66, 233.08, 220.00, 293.66}, // Gm7
			{220.00, 261.63, 329.63, 392.00, 440.00, 392.00, 349.23, 277.18}, // A7 tension turnaround
		}
	case "drama":
		bassRoots = []float64{55.00, 43.65, 65.41, 49.00}
		arpPatterns = [][]float64{
			{220.00, 261.63, 329.63, 261.63, 220.00, 329.63, 392.00, 329.63}, // Am ostinato
			{174.61, 220.00, 261.63, 220.00, 174.61, 261.63, 329.63, 261.63}, // Fmaj7
			{261.63, 329.63, 392.00, 329.63, 261.63, 392.00, 493.88, 392.00}, // Cmaj7
			{196.00, 246.94, 293.66, 246.94, 196.00, 293.66, 392.00, 293.66}, // G driving
		}
	default:
		bassRoots = []float64{65.41, 55.00, 43.65, 49.00}
		arpPatterns = [][]float64{
			{261.63, 329.63, 392.00, 493.88}, // Cmaj7 stab
			{220.00, 261.63, 329.63, 392.00}, // Am7 stab
			{174.61, 220.00, 261.63, 329.63}, // Fmaj7 stab
			{196.00, 246.94, 293.66, 329.63}, // G6 stab
		}
	}

	// Stereo dotted-8th ping-pong delay buffer for the sci-fi / drama pluck line.
	delaySamples := int(math.Round(beatPeriod * 0.75 * float64(douyinBGMSampleRate)))
	if delaySamples < 1024 {
		delaySamples = 1024
	}
	delayL := make([]float64, delaySamples)
	delayR := make([]float64, delaySamples)
	delayIdx := 0

	// Simple one-pole high-pass memory for crisp hi-hat/clap bursts.
	var prevHatNoise, prevHatOut float64
	var prevClapNoise, prevClapOut float64

	dataBytes := totalSamples * 4
	buf := make([]byte, 44+dataBytes)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataBytes))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)
	binary.LittleEndian.PutUint16(buf[22:24], 2)
	binary.LittleEndian.PutUint32(buf[24:28], douyinBGMSampleRate)
	binary.LittleEndian.PutUint32(buf[28:32], douyinBGMSampleRate*4)
	binary.LittleEndian.PutUint16(buf[32:34], 4)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataBytes))

	twoPi := 2.0 * math.Pi
	for i := 0; i < totalSamples; i++ {
		t := float64(i) / float64(douyinBGMSampleRate)
		beatFloat := t / beatPeriod
		barIdx := int(beatFloat / 4.0)
		chordIdx := barIdx % len(bassRoots)
		beatInBar := math.Mod(beatFloat, 4.0)
		step16 := int(math.Floor(beatInBar*4.0)) % 16
		step16Frac := beatInBar*4.0 - math.Floor(beatInBar*4.0)
		stepSec := step16Frac * (beatPeriod / 4.0)
		beatPhase := math.Mod(beatFloat, 1.0)
		beatSec := beatPhase * beatPeriod
		barSec := beatInBar * beatPeriod

		// Smooth loop-boundary micro-fade (15ms) so seamless looping never clicks.
		loopEnv := 1.0
		fadeLen := int(douyinBGMSampleRate * 0.015)
		if i < fadeLen {
			loopEnv = float64(i) / float64(fadeLen)
		} else if i >= totalSamples-fadeLen {
			loopEnv = float64(totalSamples-1-i) / float64(fadeLen)
		}

		// Warm sidechain ducking pump on downbeats.
		sidechain := 0.58 + 0.42*math.Min(1.0, beatPhase*3.2)

		var kick, hat, clap, bass, pluckL, pluckR, fxL, fxR float64

		// 1) Crisp electronic drums (tailored per style).
		rawN := nextNoise()
		hpHat := 0.86 * (prevHatOut + rawN - prevHatNoise)
		prevHatNoise, prevHatOut = rawN, hpHat
		hpClap := 0.65 * (prevClapOut + rawN - prevClapNoise)
		prevClapNoise, prevClapOut = rawN, hpClap

		switch resolved {
		case "scifi":
			// Kick on 1, 3, and syncopated 3.75 ghost hit on even bars.
			if step16 == 0 || step16 == 8 || (barIdx%2 == 1 && step16 == 14) {
				if stepSec < 0.16 {
					kf := 46.0 + 98.0*math.Exp(-stepSec*34.0)
					kick = 0.46 * math.Exp(-stepSec*18.0) * math.Sin(twoPi*kf*stepSec)
				}
			}
			// Snappy rimshot/clap on 2 & 4.
			if step16 == 4 || step16 == 12 {
				if stepSec < 0.11 {
					snap := math.Sin(twoPi*220.0*stepSec) * math.Exp(-stepSec*42.0) * 0.20
					clap = (hpClap*0.24*math.Exp(-stepSec*30.0) + snap)
				}
			}
			// Crisp offbeat hi-hat ticks with subtle 16th tickle.
			if step16%2 == 1 || step16 == 6 || step16 == 14 {
				amp := 0.085
				decay := 55.0
				if step16%4 == 2 {
					amp = 0.12
					decay = 38.0
				}
				if stepSec < 0.075 {
					hat = hpHat * amp * math.Exp(-stepSec*decay)
				}
			}
		case "drama":
			// Cinematic deep sub-boom on beat 1 + driving kick on 3 & 4.5.
			if step16 == 0 || step16 == 8 || step16 == 10 {
				dur := 0.19
				amp := 0.48
				if step16 == 0 {
					dur = 0.34
					amp = 0.56
				}
				if stepSec < dur {
					kf := 42.0 + 78.0*math.Exp(-stepSec*26.0)
					kick = amp * math.Exp(-stepSec*12.0) * math.Sin(twoPi*kf*stepSec)
				}
			}
			if step16 == 4 || step16 == 12 {
				if stepSec < 0.14 {
					clap = hpClap*0.28*math.Exp(-stepSec*22.0) + 0.16*math.Sin(twoPi*165.0*stepSec)*math.Exp(-stepSec*28.0)
				}
			}
			if step16%2 == 0 {
				if stepSec < 0.06 {
					hat = hpHat * 0.075 * math.Exp(-stepSec*58.0)
				}
			}
		default:
			// Upbeat 4-on-the-floor kick + clap on 2 & 4 + sparkly offbeat hats.
			if step16%4 == 0 && beatSec < 0.15 {
				kf := 50.0 + 104.0*math.Exp(-beatSec*36.0)
				kick = 0.48 * math.Exp(-beatSec*19.0) * math.Sin(twoPi*kf*beatSec)
			}
			if (step16 == 4 || step16 == 12) && stepSec < 0.12 {
				clap = hpClap*0.24*math.Exp(-stepSec*26.0) + 0.12*math.Sin(twoPi*280.0*stepSec)*math.Exp(-stepSec*38.0)
			}
			if step16%4 == 2 && stepSec < 0.08 {
				hat = hpHat * 0.13 * math.Exp(-stepSec*32.0)
			}
		}

		// 2) Punchy warm rhythmic bassline (stays below 300Hz so speech stays crystal clear).
		root := bassRoots[chordIdx]
		bassGate := 1.0
		bassPitch := root
		if resolved == "scifi" {
			// Bouncy octave-jumping synth bass pulse on 8th notes.
			if step16%2 == 1 {
				bassPitch = root * 2.0
			}
			bassGate = math.Exp(-math.Mod(beatInBar*2.0, 1.0) * 3.8)
		} else if resolved == "drama" {
			bassGate = 0.45 + 0.55*math.Exp(-math.Mod(beatInBar*2.0, 1.0)*2.4)
		} else {
			// Upbeat syncopated offbeat groove.
			if step16%4 == 2 || step16 == 15 {
				bassPitch = root * 1.5
			}
			bassGate = math.Exp(-stepSec * 7.5)
			if step16%2 == 0 {
				bassGate = math.Max(bassGate, 0.42*math.Exp(-beatSec*4.0))
			}
		}
		bassWave := math.Sin(twoPi*bassPitch*t) + 0.35*math.Sin(twoPi*bassPitch*2.0*t) + 0.14*math.Sin(twoPi*bassPitch*3.0*t)
		bass = 0.25 * bassWave * bassGate * sidechain

		// 3) Style-defining rhythmic pluck / arpeggio motif.
		arp := arpPatterns[chordIdx]
		switch resolved {
		case "scifi":
			// Quirky mysterious 16th-note sci-fi pluck with stereo dotted-8th echo.
			noteIdx := step16 % len(arp)
			playNote := step16 == 0 || step16 == 2 || step16 == 3 || step16 == 6 || step16 == 8 || step16 == 10 || step16 == 11 || step16 == 14
			if playNote {
				nf := arp[noteIdx]
				// Occasional octave sparkle on second half of odd bars for Douyin hook energy.
				if barIdx%2 == 1 && (step16 == 11 || step16 == 14) {
					nf *= 2.0
				}
				env := math.Exp(-stepSec * 16.0)
				// Resonant electronic pluck timbre (fundamental + bright fading 2nd/3rd harmonics).
				bright := math.Exp(-stepSec * 36.0)
				tone := math.Sin(twoPi*nf*stepSec) + 0.42*bright*math.Sin(twoPi*nf*2.0*stepSec) + 0.18*bright*math.Sin(twoPi*nf*3.0*stepSec)
				p := 0.20 * tone * env
				if step16%4 < 2 {
					pluckL = p
					pluckR = p * 0.55
				} else {
					pluckL = p * 0.55
					pluckR = p
				}
			}
			// Stereo ping-pong dotted-8th echo.
			dl := delayL[delayIdx]
			dr := delayR[delayIdx]
			delayL[delayIdx] = pluckL + dr*0.36
			delayR[delayIdx] = pluckR + dl*0.36
			pluckL += dl * 0.42
			pluckR += dr * 0.42

			// Subtle airy alien theremin / radar glide accent at bar 0 & bar 4.
			if barIdx%4 == 0 && barSec < 1.35 {
				sweepProg := barSec / 1.35
				sweepFreq := 587.33 + 110.0*math.Sin(twoPi*0.75*barSec) + 293.66*sweepProg*sweepProg*0.35
				sweepEnv := math.Sin(math.Pi*sweepProg) * 0.065
				s := math.Sin(twoPi*sweepFreq*barSec) * sweepEnv
				fxL = s * (0.7 + 0.3*math.Sin(twoPi*2.0*barSec))
				fxR = s * (0.7 - 0.3*math.Sin(twoPi*2.0*barSec))
			} else if barIdx%4 == 2 && step16 == 15 && stepSec < 0.12 {
				// Tiny crisp sci-fi scan chirp turnaround.
				chirpF := 980.0 + 720.0*(stepSec/0.12)
				ch := 0.055 * math.Sin(twoPi*chirpF*stepSec) * math.Exp(-stepSec*26.0)
				fxL, fxR = ch, ch*0.7
			}
		case "drama":
			// Tight driving 8th-note staccato ostinato for Douyin short-drama hook pacing.
			if step16%2 == 0 {
				noteIdx := (step16 / 2) % len(arp)
				nf := arp[noteIdx]
				env := math.Exp(-stepSec * 14.0)
				bright := math.Exp(-stepSec * 28.0)
				tone := math.Sin(twoPi*nf*stepSec) + 0.36*bright*math.Sin(twoPi*nf*2.0*stepSec) + 0.16*bright*math.Sin(twoPi*nf*3.0*stepSec)
				p := 0.17 * tone * env
				pluckL, pluckR = p*0.9, p
			}
			dl := delayL[delayIdx]
			dr := delayR[delayIdx]
			delayL[delayIdx] = pluckL + dr*0.26
			delayR[delayIdx] = pluckR + dl*0.26
			pluckL += dl * 0.32
			pluckR += dr * 0.32
			// Low tension pad underneath.
			padEnv := 0.55 + 0.45*math.Sin(math.Pi*barSec/barDuration)
			pad := 0.09 * (math.Sin(twoPi*root*2.0*t) + 0.6*math.Sin(twoPi*root*3.0*t)) * padEnv * sidechain
			fxL, fxR = pad*0.85, pad
		default:
			// Syncopated warm electric-piano chord stabs on upbeat commercial beats.
			if step16 == 0 || step16 == 3 || step16 == 6 || step16 == 10 || step16 == 14 {
				env := math.Exp(-stepSec * 10.5)
				sum := 0.0
				for j, nf := range arp {
					w := 0.09
					if j == len(arp)-1 {
						w = 0.075
					}
					sum += w * (math.Sin(twoPi*nf*stepSec) + 0.24*math.Exp(-stepSec*24.0)*math.Sin(twoPi*nf*2.0*stepSec))
				}
				p := sum * env
				pluckL, pluckR = p, p*0.92
			}
			dl := delayL[delayIdx]
			dr := delayR[delayIdx]
			delayL[delayIdx] = pluckL + dr*0.22
			delayR[delayIdx] = pluckR + dl*0.22
			pluckL += dl * 0.24
			pluckR += dr * 0.24
		}

		delayIdx++
		if delayIdx >= delaySamples {
			delayIdx = 0
		}

		left := (kick + bass + clap*0.85 + hat*0.75 + pluckL + fxL) * 0.62 * loopEnv
		right := (kick + bass + clap*0.85 + hat*0.95 + pluckR + fxR) * 0.62 * loopEnv
		// Soft saturation limiter (prevents harsh digital clipping).
		left = math.Tanh(left * 1.15)
		right = math.Tanh(right * 1.15)
		off := 44 + i*4
		binary.LittleEndian.PutUint16(buf[off:off+2], uint16(int16(left*30000.0)))
		binary.LittleEndian.PutUint16(buf[off+2:off+4], uint16(int16(right*30000.0)))
	}
	return buf, nil
}

// materializeCustomBGM fetches a user-owned audio/video resource into workDir
// and verifies it contains a playable audio stream before mixing it as BGM.
func materializeCustomBGM(ctx context.Context, s *Service, userID, resourceID, workDir string) (string, error) {
	if s == nil {
		return "", fmt.Errorf("服务未初始化")
	}
	resourceID = strings.TrimSpace(resourceID)
	if resourceID == "" {
		return "", nil
	}
	resource, reader, err := s.OpenResource(userID, resourceID)
	if err != nil || reader == nil {
		return "", fmt.Errorf("无法读取自定义 BGM 音频，可能已被删除或无权访问")
	}
	defer reader.Close()
	if resource.Status != model.ResourceStatusReady {
		return "", fmt.Errorf("自定义 BGM 音频尚未就绪，请重新上传")
	}
	if resource.Kind != "audio" && resource.Kind != "video" {
		return "", fmt.Errorf("自定义 BGM 必须是音频或视频文件")
	}
	ext := extForMime(resource.MimeType)
	if ext == "" {
		ext = ".mp3"
	}
	outPath := filepath.Join(workDir, "custom-bgm"+ext)
	f, err := os.Create(outPath)
	if err != nil {
		return "", fmt.Errorf("写入自定义 BGM 临时文件失败: %w", err)
	}
	if _, err := io.Copy(f, reader); err != nil {
		f.Close()
		return "", fmt.Errorf("读取自定义 BGM 文件失败: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("保存自定义 BGM 临时文件失败: %w", err)
	}
	hasAudio, err := probeHasAudioStream(ctx, outPath)
	if err != nil {
		return "", fmt.Errorf("检测自定义 BGM 音轨失败: %w", err)
	}
	if !hasAudio {
		return "", fmt.Errorf("所选自定义 BGM 文件不包含有效音轨")
	}
	return outPath, nil
}

// alignCaptionsWithWhisper extracts the video's combined audio track and runs the
// self-hosted Whisper ASR service to align exact speaking timestamps.
// Any error or empty transcript gracefully returns false so rendering falls back to script cues.
func alignCaptionsWithWhisper(ctx context.Context, s *Service, userID, ffmpegBin, workDir string, plan *renderPlan, captionPlan *ViralCaptionPlan) bool {
	if s == nil || plan == nil || captionPlan == nil || len(plan.Segments) == 0 {
		return false
	}
	hasAudio := false
	for _, seg := range plan.Segments {
		if seg.Source != nil && seg.Source.HasAudio {
			hasAudio = true
			break
		}
	}
	if !hasAudio {
		return false
	}
	transcriber, reason := s.shopClipTranscriberFor(userID)
	if transcriber == nil {
		slog.Info("douyin pack whisper skipped", "reason", reason)
		return false
	}

	asrCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	wavPath := filepath.Join(workDir, "douyin-whisper.wav")
	totalMs := planDurationMs(*plan)
	if totalMs <= 0 {
		return false
	}

	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}
	var filters []string
	var labels []string
	nextIn := 0
	for i, seg := range plan.Segments {
		sec := fmt.Sprintf("%.3f", float64(seg.DurationMs)/1000.0)
		if seg.Source != nil && seg.Source.HasAudio && seg.Kind != "image" && seg.Kind != "gap" {
			if seg.Clip.SourceStartMs > 0 {
				args = append(args, "-ss", fmt.Sprintf("%.3f", float64(seg.Clip.SourceStartMs)/1000.0))
			}
			args = append(args, "-t", sec, "-i", seg.Source.Path)
			filters = append(filters, fmt.Sprintf("[%d:a]aformat=sample_fmts=s16:sample_rates=16000:channel_layouts=mono,apad,atrim=0:%s,asetpts=N/SR/TB[wa%d]", nextIn, sec, i))
		} else {
			args = append(args, "-f", "lavfi", "-t", sec, "-i", "anullsrc=r=16000:cl=mono")
			filters = append(filters, fmt.Sprintf("[%d:a]atrim=0:%s,asetpts=N/SR/TB[wa%d]", nextIn, sec, i))
		}
		labels = append(labels, fmt.Sprintf("[wa%d]", i))
		nextIn++
	}
	filters = append(filters, fmt.Sprintf("%sconcat=n=%d:v=0:a=1[wout]", strings.Join(labels, ""), len(labels)))
	args = append(args, "-filter_complex", strings.Join(filters, ";"), "-map", "[wout]", "-ac", "1", "-ar", "16000", wavPath)

	cmd := exec.CommandContext(asrCtx, ffmpegBin, args...)
	hideCommandWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		slog.Warn("douyin pack whisper wav extract failed", "err", err, "tail", truncateRunes(string(out), 200))
		return false
	}
	defer func() { _ = os.Remove(wavPath) }()

	segments, _, err := transcriber(asrCtx, wavPath)
	if err != nil || len(segments) == 0 {
		slog.Info("douyin pack whisper returned no segments, falling back to script cues", "err", err)
		return false
	}

	cues := make([]ViralCaptionCue, 0, len(segments))
	for _, seg := range segments {
		txt := strings.TrimSpace(seg.Text)
		if txt == "" || !utf8.ValidString(txt) {
			continue
		}
		startMs := max(int64(0), seg.StartMs)
		endMs := min(totalMs, seg.EndMs)
		if endMs <= startMs {
			continue
		}
		parts, splitErr := splitShopClipCaptionColumns(txt, 28)
		if splitErr != nil || len(parts) == 0 {
			cues = append(cues, ViralCaptionCue{StartMs: startMs, EndMs: endMs, Text: txt})
			continue
		}
		span := endMs - startMs
		totalWeight := 0
		weights := make([]int, len(parts))
		for i, part := range parts {
			w := max(1, utf8.RuneCountInString(strings.TrimSpace(part)))
			weights[i] = w
			totalWeight += w
		}
		cursor := startMs
		acc := 0
		for i, part := range parts {
			acc += weights[i]
			pEnd := startMs + span*int64(acc)/int64(totalWeight)
			if i == len(parts)-1 || pEnd > endMs {
				pEnd = endMs
			}
			if pEnd > cursor {
				cues = append(cues, ViralCaptionCue{StartMs: cursor, EndMs: pEnd, Text: strings.TrimSpace(part)})
			}
			cursor = pEnd
		}
	}
	if len(cues) == 0 {
		return false
	}
	captionPlan.Cues = cues
	slog.Info("douyin pack whisper aligned captions", "cues", len(cues))
	return true
}
