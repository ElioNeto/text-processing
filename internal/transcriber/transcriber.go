package transcriber

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	openai "github.com/sashabaranov/go-openai"
)

const (
	MaxConcurrency       = 3
	DefaultGroqRetries   = 2
	DefaultGroqWaitSec   = 60
	DefaultChunkDelaySec = 5
	DefaultWhisperModel  = "tiny"
	DefaultWhisperFP16   = true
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

func transcribeWithWhisperLocal(audioPath string, model string, fp16 bool) (string, error) {
	fmt.Printf("  Usando Whisper local (modelo %s, fp16=%v)...\n", model, fp16)
	args := []string{
		audioPath,
		"--language", "pt",
		"--model", model,
		"--output_format", "txt",
		"--output_dir", "output",
	}
	if !fp16 {
		args = append(args, "--fp16", "False")
	}
	out, err := exec.Command("/tmp/whisper-venv/bin/whisper", args...).CombinedOutput()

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

func Transcribe(audioPaths []string, forceLocal bool, groqRetries int, groqWaitSec int, chunkDelaySec int, whisperModel string, whisperFP16 bool, concurrency int) (string, error) {
	var groq func(string) (string, error)
	if !forceLocal {
		config := openai.DefaultConfig(os.Getenv("GROQ_API_KEY"))
		config.BaseURL = "https://api.groq.com/openai/v1"
		client := openai.NewClientWithConfig(config)
		groq = func(path string) (string, error) {
			return transcribeWithGroq(client, path, groqRetries, groqWaitSec)
		}
	}
	local := func(path string) (string, error) {
		return transcribeWithWhisperLocal(path, whisperModel, whisperFP16)
	}
	return transcribeChunks(audioPaths, concurrency, chunkDelaySec, groq, local)
}

// Cada lote respeita a pausa configurada antes de iniciar o próximo.
func transcribeChunks(paths []string, concurrency, delay int, groq, local func(string) (string, error)) (string, error) {
	if concurrency < 1 || concurrency > MaxConcurrency {
		return "", fmt.Errorf("concorrência deve estar entre 1 e %d", MaxConcurrency)
	}
	if groq == nil {
		concurrency = 1
	}

	partes := make([]string, len(paths))
	var whisper sync.Mutex
	for inicio := 0; inicio < len(paths); inicio += concurrency {
		fim := min(inicio+concurrency, len(paths))
		erros := make([]error, fim-inicio)
		var wg sync.WaitGroup
		for i := inicio; i < fim; i++ {
			fmt.Printf("  Transcrevendo parte %d/%d...\n", i+1, len(paths))
			wg.Add(1)
			go func() {
				defer wg.Done()
				if groq != nil {
					texto, err := groq(paths[i])
					if err == nil {
						partes[i] = texto
						return
					}
					fmt.Printf("  Groq indisponível na parte %d (%v). Tentando Whisper local...\n", i+1, err)
				}

				// Mesmo com várias falhas no Groq, só um Whisper usa a GPU por vez.
				whisper.Lock()
				defer whisper.Unlock()
				partes[i], erros[i-inicio] = local(paths[i])
			}()
		}
		// O chamador apaga os arquivos temporários assim que retornamos.
		wg.Wait()
		for i, err := range erros {
			if err != nil {
				return "", fmt.Errorf("erro na transcrição do chunk %s: %w", paths[inicio+i], err)
			}
		}
		if fim < len(paths) && delay > 0 {
			fmt.Printf("  Aguardando %ds antes do próximo lote...\n", delay)
			time.Sleep(time.Duration(delay) * time.Second)
		}
	}
	return strings.Join(partes, " "), nil
}
