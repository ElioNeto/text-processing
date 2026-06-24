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
	return fmt.Sprintf("%x", h[:8])
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func main() {
	if err := godotenv.Load(); err != nil {
		log.Fatal("Erro ao carregar .env")
	}

	transcriptPath := flag.String("transcript", "", "Caminho para transcrição já existente (pula download/extração)")
	noGroq := flag.Bool("no-groq", false, "Forçar uso do Whisper local, ignorar Groq")
	flag.Parse()

	if err := os.MkdirAll("output", 0755); err != nil {
		log.Fatal("Erro ao criar pasta output:", err)
	}

	// Arquivos temporários para cleanup manual
	var tempFiles []string

	cleanup := func() {
		if len(tempFiles) > 0 {
			fmt.Println("Limpando arquivos temporários...")
			for _, f := range tempFiles {
				os.Remove(f)
			}
		}
	}

	fatal := func(v ...any) {
		cleanup()
		log.Fatal(v...)
	}

	var texto string

	// Modo: processar transcrição existente
	if *transcriptPath != "" {
		fmt.Printf("Carregando transcrição de %s...\n", *transcriptPath)
		data, err := os.ReadFile(*transcriptPath)
		if err != nil {
			fatal("Erro ao ler transcrição:", err)
		}
		texto = string(data)

	} else {
		// Modo: pipeline completo
		if flag.NArg() < 1 {
			log.Fatal("Uso:\n  go run main.go <caminho-do-video-ou-url>\n  go run main.go --transcript output/abc123_transcript.txt")
		}

		entrada := flag.Arg(0)
		hash := makeHash(entrada)

		videoPath := fmt.Sprintf("output/%s_video.mp4", hash)
		audioPath := fmt.Sprintf("output/%s_audio.wav", hash)
		transcriptFile := fmt.Sprintf("output/%s_transcript.txt", hash)

		tempFiles = append(tempFiles, videoPath, audioPath)

		// 1. Download se for URL
		if downloader.IsURL(entrada) {
			fmt.Println("Baixando vídeo...")
			if err := downloader.Download(entrada, videoPath); err != nil {
				fatal(err)
			}
		} else {
			videoPath = entrada
			// Arquivo local não entra no cleanup
			tempFiles = tempFiles[:len(tempFiles)-1]
		}

		// 2. Extrair áudio
		fmt.Println("Extraindo áudio...")
		if err := audio.Extract(videoPath, audioPath); err != nil {
			fatal(err)
		}

		// 3. Dividir em chunks de 10 minutos
		fmt.Println("Dividindo áudio em partes...")
		chunks, err := audio.SplitAudio(audioPath, 600, hash)
		if err != nil {
			fatal(err)
		}
		tempFiles = append(tempFiles, chunks...)

		// Aviso se o áudio for muito longo
		totalSegundos := len(chunks) * 600
		if totalSegundos > 6000 {
			fmt.Printf("⚠️  Atenção: ~%d segundos de áudio. Pode atingir o rate limit do Groq (7200s/hora).\n", totalSegundos)
			fmt.Println("   A transcrição fará pausas automáticas se necessário.")
		}

		// 4. Transcrever
		fmt.Println("Transcrevendo...")
		texto, err = transcriber.Transcribe(chunks, *noGroq)
		if err != nil {
			fatal(err)
		}

		fmt.Println("\n--- TRANSCRIÇÃO ---")
		fmt.Println(texto)

		if err := os.WriteFile(transcriptFile, []byte(texto), 0644); err != nil {
			fatal("Erro ao salvar transcrição:", err)
		}
		fmt.Printf("\nTranscrição salva em: %s\n", transcriptFile)
	}

	// 5. Processar texto
	fmt.Println("\nProcessando texto...")
	resultado, err := processor.Process(texto)
	if err != nil {
		fatal(err)
	}

	// Monta conteúdo com modelo usado
	conteudo := fmt.Sprintf("**Modelo usado:** `%s`\n\n---\n\n%s", resultado.Model, resultado.Content)

	fmt.Println("\n--- RESULTADO ---")
	fmt.Println(conteudo)

	// Hash baseado no início do texto para nomear o resultado
	hash := makeHash(texto[:min(64, len(texto))])
	resultFile := fmt.Sprintf("output/%s_result.md", hash)

	if err := os.WriteFile(resultFile, []byte(conteudo), 0644); err != nil {
		fatal("Erro ao salvar resultado:", err)
	}
	fmt.Printf("\nResultado salvo em: %s\n", resultFile)

	// Limpeza final
	cleanup()
	fmt.Println("Concluído!")
}
