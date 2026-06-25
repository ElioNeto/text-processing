package processor

import (
	"context"
	"fmt"
	"os"
	"time"

	openai "github.com/sashabaranov/go-openai"
)

const (
	DefaultProcRetries  = 5
	DefaultSystemPrompt = "Você é um assistente que analisa transcrições de vídeos e gera artigos em português."
)

type Result struct {
	Content string
	Model   string
}

func Process(text string, retries int, systemPrompt string) (Result, error) {
	config := openai.DefaultConfig(os.Getenv("OPENROUTER_API_KEY"))
	config.BaseURL = "https://openrouter.ai/api/v1"
	client := openai.NewClientWithConfig(config)

	var (
		resp openai.ChatCompletionResponse
		err  error
	)

	sysPrompt := systemPrompt
	if sysPrompt == "" {
		sysPrompt = DefaultSystemPrompt
	}

	for attempt := 1; attempt <= retries; attempt++ {
		resp, err = client.CreateChatCompletion(context.Background(),
			openai.ChatCompletionRequest{
				Model: "openrouter/free",
				Messages: []openai.ChatCompletionMessage{
					{
						Role:    "system",
						Content: sysPrompt,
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

		fmt.Printf("  Tentativa %d/%d falhou: %v\n", attempt, retries, err)
		if attempt < retries {
			wait := time.Duration(attempt*15) * time.Second
			fmt.Printf("  Aguardando %v antes de tentar novamente...\n", wait)
			time.Sleep(wait)
		}
	}

	return Result{}, fmt.Errorf("erro no processamento após %d tentativas: %w", retries, err)
}
