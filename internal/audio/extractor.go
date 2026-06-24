package audio

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	ffmpeg "github.com/u2takey/ffmpeg-go"
)

func Extract(videoPath, audioPath string) error {
	err := ffmpeg.Input(videoPath).
		Audio().
		Output(audioPath, ffmpeg.KwArgs{
			"acodec": "pcm_s16le",
			"ar":     "16000",
			"ac":     "1",
		}).
		OverWriteOutput().
		Run()

	if err != nil {
		return fmt.Errorf("erro ao extrair áudio: %w", err)
	}
	return nil
}

// Retorna lista de caminhos dos chunks gerados
func SplitAudio(audioPath string, chunkSeconds int, hash string) ([]string, error) {
	// Pega duração total do áudio
	out, err := exec.Command("ffprobe",
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		audioPath,
	).Output()
	if err != nil {
		return nil, fmt.Errorf("erro ao obter duração: %w", err)
	}

	duration, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil {
		return nil, fmt.Errorf("erro ao parsear duração: %w", err)
	}

	var chunks []string
	for start := 0.0; start < duration; start += float64(chunkSeconds) {
		chunkPath := fmt.Sprintf("output/%s_chunk_%d.wav", hash, int(start))
		err := ffmpeg.Input(audioPath, ffmpeg.KwArgs{"ss": start}).
			Output(chunkPath, ffmpeg.KwArgs{
				"t":      chunkSeconds,
				"acodec": "pcm_s16le",
				"ar":     "16000",
				"ac":     "1",
			}).
			OverWriteOutput().
			Run()
		if err != nil {
			return nil, fmt.Errorf("erro ao criar chunk %s: %w", chunkPath, err)
		}
		chunks = append(chunks, chunkPath)
	}
	return chunks, nil
}

func CleanupChunks(chunks []string) {
	for _, c := range chunks {
		os.Remove(c)
	}
}
