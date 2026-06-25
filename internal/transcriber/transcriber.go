package transcriber

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	openai "github.com/sashabaranov/go-openai"
)

const (
	DefaultGroqRetries   = 2
	DefaultGroqWaitSec   = 60
	DefaultChunkDelaySec = 5
)

func transcribeWithGroq(client *openai.Client, audioPath string, retries int, waitSec int) (string, error) {
	var err error
	for attempt := 1; attempt <= retries; attempt++ {
		var resp openai.AudioResponse
		resp, err = client.CreateTranscription(context.Background(),
			openai.AudioRequest{
				Model:    "whisper-large-v3",
				FilePath: audioPath,
				Language: "pt",
			},
		)
		if err == nil {
			return resp.Text, nil
		}

		if strings.Contains(err.Error(), "429") {
			fmt.Printf("  Rate limit do Groq. Aguardando %d segundos (tentativa %d/%d)...\n", waitSec, attempt, retries)
			time.Sleep(time.Duration(waitSec) * time.Second)
			continue
		}

		return "", err
	}
	return "", fmt.Errorf("groq falhou após %d tentativas: %w", retries, err)
}

func transcribeWithWhisperLocal(audioPath string) (string, error) {
	fmt.Println("  Usando Whisper local como fallback...")
	out, err := exec.Command("/tmp/whisper-venv/bin/whisper", audioPath,
		"--language", "pt",
		"--model", "small",
		"--device", "cpu",
		"--output_format", "txt",
		"--output_dir", "output",
	).CombinedOutput()

	txtPath := strings.TrimSuffix(audioPath, ".wav") + ".txt"

	if err != nil {
		return "", fmt.Errorf("whisper local falhou: %w\n%s", err, out)
	}

	data, readErr := os.ReadFile(txtPath)
	if readErr != nil {
		// Whisper saiu com código 0 mas não criou o arquivo
		// (ex.: exceção interna capturada, "Skipping...")
		msg := strings.TrimSpace(string(out))
		return "", fmt.Errorf("whisper local não gerou saída:\n%s", msg)
	}
	os.Remove(txtPath)
	return strings.TrimSpace(string(data)), nil
}

func transcribeFile(client *openai.Client, audioPath string, groqRetries int, groqWaitSec int) (string, error) {
	texto, err := transcribeWithGroq(client, audioPath, groqRetries, groqWaitSec)
	if err == nil {
		return texto, nil
	}

	fmt.Printf("  \u26a0\ufe0f  Groq indispon\u00edvel (%v). Tentando Whisper local...\n", err)
	return transcribeWithWhisperLocal(audioPath)
}

func Transcribe(audioPaths []string, forceLocal bool, groqRetries int, groqWaitSec int, chunkDelaySec int) (string, error) {
	config := openai.DefaultConfig(os.Getenv("GROQ_API_KEY"))
	config.BaseURL = "https://api.groq.com/openai/v1"
	client := openai.NewClientWithConfig(config)

	var partes []string
	for i, path := range audioPaths {
		fmt.Printf("  Transcrevendo parte %d/%d...\n", i+1, len(audioPaths))

		var texto string
		var err error
		if forceLocal {
			texto, err = transcribeWithWhisperLocal(path)
		} else {
			texto, err = transcribeFile(client, path, groqRetries, groqWaitSec)
		}
		if err != nil {
			return "", fmt.Errorf("erro na transcrição do chunk %s: %w", path, err)
		}
		partes = append(partes, texto)

		if i < len(audioPaths)-1 {
			fmt.Printf("  Aguardando %ds antes do próximo chunk...\n", chunkDelaySec)
			time.Sleep(time.Duration(chunkDelaySec) * time.Second)
		}
	}
	return strings.Join(partes, " "), nil
}
