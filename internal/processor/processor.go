package processor

import (
	"context"
	"fmt"
	"os"
	"time"

	openai "github.com/sashabaranov/go-openai"
)

type Result struct {
	Content string
	Model   string
}

func Process(text string) (Result, error) {
	config := openai.DefaultConfig(os.Getenv("OPENROUTER_API_KEY"))
	config.BaseURL = "https://openrouter.ai/api/v1"
	client := openai.NewClientWithConfig(config)

	var (
		resp openai.ChatCompletionResponse
		err  error
	)

	for attempt := 1; attempt <= 3; attempt++ {
		resp, err = client.CreateChatCompletion(context.Background(),
			openai.ChatCompletionRequest{
				Model: "openrouter/free",
				Messages: []openai.ChatCompletionMessage{
					{
						Role:    "system",
						Content: "Você é um assistente que analisa transcrições de vídeos e gera roteiros para videos em tópicos claros e objetivos em português.",
					},
					{
						Role:    "user",
						Content: text,
					},
				},
			},
		)

		if err == nil {
			return Result{
				Content: resp.Choices[0].Message.Content,
				Model:   resp.Model,
			}, nil
		}

		fmt.Printf("  Tentativa %d/3 falhou: %v\n", attempt, err)
		if attempt < 3 {
			wait := time.Duration(attempt*15) * time.Second
			fmt.Printf("  Aguardando %v antes de tentar novamente...\n", wait)
			time.Sleep(wait)
		}
	}

	return Result{}, fmt.Errorf("erro no processamento após 3 tentativas: %w", err)
}
