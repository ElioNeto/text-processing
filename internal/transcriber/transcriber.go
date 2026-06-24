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

func transcribeWithGroq(client *openai.Client, audioPath string) (string, error) {
	var err error
	for attempt := 1; attempt <= 3; attempt++ {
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
			fmt.Printf("  Rate limit do Groq. Aguardando 2 minutos (tentativa %d/3)...\n", attempt)
			time.Sleep(2 * time.Minute)
			continue
		}

		return "", err
	}
	return "", fmt.Errorf("groq falhou após 3 tentativas: %w", err)
}

func transcribeWithWhisperLocal(audioPath string) (string, error) {
	fmt.Println("  Usando Whisper local como fallback...")
	out, err := exec.Command("/tmp/whisper-venv/bin/whisper", audioPath,
		"--language", "pt",
		"--model", "small",
		"--output_format", "txt",
		"--output_dir", "output",
	).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("whisper local falhou: %w\n%s", err, out)
	}

	txtPath := strings.TrimSuffix(audioPath, ".wav") + ".txt"
	data, err := os.ReadFile(txtPath)
	if err != nil {
		return "", fmt.Errorf("erro ao ler saída do whisper local: %w", err)
	}
	os.Remove(txtPath)
	return strings.TrimSpace(string(data)), nil
}

func transcribeFile(client *openai.Client, audioPath string) (string, error) {
	texto, err := transcribeWithGroq(client, audioPath)
	if err == nil {
		return texto, nil
	}

	fmt.Printf("  \u26a0\ufe0f  Groq indispon\u00edvel (%v). Tentando Whisper local...\n", err)
	return transcribeWithWhisperLocal(audioPath)
}

func Transcribe(audioPaths []string, forceLocal bool) (string, error) {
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
			texto, err = transcribeFile(client, path)
		}
		if err != nil {
			return "", fmt.Errorf("erro na transcrição do chunk %s: %w", path, err)
		}
		partes = append(partes, texto)

		if i < len(audioPaths)-1 {
			fmt.Println("  Aguardando 5s antes do próximo chunk...")
			time.Sleep(5 * time.Second)
		}
	}
	return strings.Join(partes, " "), nil
}
