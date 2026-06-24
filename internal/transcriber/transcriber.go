package transcriber

import (
	"context"
	"fmt"
	"os"
	"strings"

	openai "github.com/sashabaranov/go-openai"
)

func transcribeFile(client *openai.Client, audioPath string) (string, error) {
	resp, err := client.CreateTranscription(context.Background(),
		openai.AudioRequest{
			Model:    "whisper-large-v3",
			FilePath: audioPath,
			Language: "pt",
		},
	)
	if err != nil {
		return "", err
	}
	return resp.Text, nil
}

func Transcribe(audioPaths []string) (string, error) {
	config := openai.DefaultConfig(os.Getenv("GROQ_API_KEY"))
	config.BaseURL = "https://api.groq.com/openai/v1"
	client := openai.NewClientWithConfig(config)

	var partes []string
	for i, path := range audioPaths {
		fmt.Printf("  Transcrevendo parte %d/%d...\n", i+1, len(audioPaths))
		texto, err := transcribeFile(client, path)
		if err != nil {
			return "", fmt.Errorf("erro na transcrição do chunk %s: %w", path, err)
		}
		partes = append(partes, texto)
	}
	return strings.Join(partes, " "), nil
}
