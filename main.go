package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/elioneto/text-processing/internal/audio"
	"github.com/elioneto/text-processing/internal/downloader"
	"github.com/elioneto/text-processing/internal/processor"
	"github.com/elioneto/text-processing/internal/transcriber"
	"github.com/joho/godotenv"
)

func makeHash(input string) string {
	h := sha256.Sum256([]byte(input))
	return fmt.Sprintf("%x", h[:8]) // 16 chars
}

func main() {
	if err := godotenv.Load(); err != nil {
		log.Fatal("Erro ao carregar .env")
	}

	// Flags
	transcriptPath := flag.String("transcript", "", "Caminho para transcrição já existente (pula download/extração)")
	flag.Parse()

	if err := os.MkdirAll("output", 0755); err != nil {
		log.Fatal("Erro ao criar pasta output:", err)
	}

	var texto string

	// Modo: processar transcrição existente
	if *transcriptPath != "" {
		fmt.Printf("Carregando transcrição de %s...\n", *transcriptPath)
		data, err := os.ReadFile(*transcriptPath)
		if err != nil {
			log.Fatal("Erro ao ler transcrição:", err)
		}
		texto = string(data)

	} else {
		// Modo: pipeline completo
		if flag.NArg() < 1 {
			log.Fatal("Uso: go run main.go <caminho-do-video-ou-url>\n       go run main.go --transcript output/abc123_transcript.txt")
		}

		entrada := flag.Arg(0)
		hash := makeHash(entrada)

		videoPath := fmt.Sprintf("output/%s_video.mp4", hash)
		audioPath := fmt.Sprintf("output/%s_audio.wav", hash)
		transcriptFile := fmt.Sprintf("output/%s_transcript.txt", hash)

		// Cleanup de arquivos temporários ao final
		defer func() {
			fmt.Println("Limpando arquivos temporários...")
			os.Remove(videoPath)
			os.Remove(audioPath)
			// Limpa chunks
			for i := 0; ; i += 600 {
				chunk := fmt.Sprintf("output/%s_chunk_%d.wav", hash, i)
				if _, err := os.Stat(chunk); os.IsNotExist(err) {
					break
				}
				os.Remove(chunk)
			}
		}()

		// 1. Download se for URL
		if downloader.IsURL(entrada) {
			fmt.Println("Baixando vídeo...")
			if err := downloader.Download(entrada, videoPath); err != nil {
				log.Fatal(err)
			}
		} else {
			videoPath = entrada
		}

		// 2. Extrair áudio
		fmt.Println("Extraindo áudio...")
		if err := audio.Extract(videoPath, audioPath); err != nil {
			log.Fatal(err)
		}

		// 3. Dividir em chunks de 10 minutos
		fmt.Println("Dividindo áudio em partes...")
		chunks, err := audio.SplitAudio(audioPath, 600, hash)
		if err != nil {
			log.Fatal(err)
		}
		defer audio.CleanupChunks(chunks)

		// 4. Transcrever
		fmt.Println("Transcrevendo...")
		texto, err = transcriber.Transcribe(chunks)
		if err != nil {
			log.Fatal(err)
		}

		fmt.Println("\n--- TRANSCRIÇÃO ---")
		fmt.Println(texto)

		if err := os.WriteFile(transcriptFile, []byte(texto), 0644); err != nil {
			log.Fatal("Erro ao salvar transcrição:", err)
		}
		fmt.Printf("Transcrição salva em: %s\n", transcriptFile)
	}

	// 5. Processar texto
	fmt.Println("\nProcessando texto...")
	resultado, err := processor.Process(texto)
	if err != nil {
		log.Fatal(err)
	}

	// Monta conteúdo do resultado com modelo usado
	conteudo := fmt.Sprintf("**Modelo usado:** `%s`\n\n---\n\n%s", resultado.Model, resultado.Content)

	fmt.Println("\n--- RESULTADO ---")
	fmt.Println(conteudo)

	// Hash para nomear resultado (usa hash do texto se veio de --transcript)
	hash := makeHash(texto[:min(64, len(texto))])
	resultFile := fmt.Sprintf("output/%s_result.md", hash)

	if err := os.WriteFile(resultFile, []byte(conteudo), 0644); err != nil {
		log.Fatal("Erro ao salvar resultado:", err)
	}
	fmt.Printf("Resultado salvo em: %s\n", resultFile)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
