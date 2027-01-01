package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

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

func transcribeVideo(entrada, videoTitle string, noGroq bool, groqRetries int, groqWait int, chunkDelaySec int, chunkSec int, whisperModel string, whisperFP16 bool, concurrency int) (string, error) {
	hash := makeHash(entrada)

	videoPath := fmt.Sprintf("output/%s_video.mp4", hash)
	audioPath := fmt.Sprintf("output/%s_audio.wav", hash)
	transcriptFile := fmt.Sprintf("output/%s_transcript.txt", hash)

	var tempFiles []string

	if downloader.IsURL(entrada) {
		fmt.Println("Baixando vídeo...")
		if err := downloader.Download(entrada, videoPath); err != nil {
			return "", fmt.Errorf("erro no download: %w", err)
		}
		tempFiles = append(tempFiles, videoPath, audioPath)
	} else {
		videoPath = entrada
		tempFiles = append(tempFiles, audioPath)
	}

	defer func() {
		for _, f := range tempFiles {
			os.Remove(f)
		}
	}()

	fmt.Println("Extraindo áudio...")
	if err := audio.Extract(videoPath, audioPath); err != nil {
		return "", fmt.Errorf("erro na extração de áudio: %w", err)
	}

	fmt.Println("Dividindo áudio em partes...")
	chunks, err := audio.SplitAudio(audioPath, chunkSec, hash)
	if err != nil {
		return "", fmt.Errorf("erro ao dividir áudio: %w", err)
	}
	tempFiles = append(tempFiles, chunks...)

	totalSegundos := len(chunks) * chunkSec
	if totalSegundos > 6000 {
		fmt.Printf("  Atenção: ~%d segundos de áudio.\n", totalSegundos)
	}

	fmt.Println("Transcrevendo...")
	texto, err := transcriber.Transcribe(chunks, noGroq, groqRetries, groqWait, chunkDelaySec, whisperModel, whisperFP16, concurrency)
	if err != nil {
		return "", fmt.Errorf("erro na transcrição: %w", err)
	}

	fmt.Println("\n--- TRANSCRIÇÃO ---")
	fmt.Println(texto)

	if err := os.WriteFile(transcriptFile, []byte(texto), 0644); err != nil {
		return "", fmt.Errorf("erro ao salvar transcrição: %w", err)
	}
	fmt.Printf("Transcrição salva em: %s\n", transcriptFile)

	return texto, nil
}

func processAndSave(texto string, procRetries int, prompt string) error {
	fmt.Println("\nProcessando texto...")
	resultado, err := processor.Process(texto, procRetries, prompt)
	if err != nil {
		return fmt.Errorf("erro no processamento: %w", err)
	}

	conteudo := fmt.Sprintf("**Modelo usado:** `%s`\n\n---\n\n%s", resultado.Model, resultado.Content)

	fmt.Println("\n--- RESULTADO ---")
	fmt.Println(conteudo)

	contentHash := makeHash(texto[:min(64, len(texto))])
	resultFile := fmt.Sprintf("output/%s_result.md", contentHash)

	if err := os.WriteFile(resultFile, []byte(conteudo), 0644); err != nil {
		return fmt.Errorf("erro ao salvar resultado: %w", err)
	}
	fmt.Printf("Resultado salvo em: %s\n", resultFile)

	return nil
}

func processVideo(entrada, videoTitle string, noGroq bool, groqRetries int, groqWait int, chunkDelaySec int, procRetries int, chunkSec int, prompt string, whisperModel string, whisperFP16 bool, concurrency int) error {
	texto, err := transcribeVideo(entrada, videoTitle, noGroq, groqRetries, groqWait, chunkDelaySec, chunkSec, whisperModel, whisperFP16, concurrency)
	if err != nil {
		return err
	}
	return processAndSave(texto, procRetries, prompt)
}

func main() {
	if err := godotenv.Load(); err != nil {
		log.Fatal("Erro ao carregar .env")
	}

	transcriptPath := flag.String("transcript", "", "Caminho para transcrição já existente (pula download/extração)")
	noGroq := flag.Bool("no-groq", false, "Forçar uso do Whisper local, ignorar Groq")
	limit := flag.Int("limit", 0, "Limitar número de vídeos processados de um canal (0 = todos)")
	delay := flag.Int("delay", 30, "Segundos de espera entre vídeos de um canal")
	groqRetries := flag.Int("groq-retries", transcriber.DefaultGroqRetries, "Número de tentativas da API Groq")
	groqWait := flag.Int("groq-wait", transcriber.DefaultGroqWaitSec, "Segundos de espera entre retentativas do Groq")
	concurrency := flag.Int("concurrency", 1, "Chunks simultâneos no Groq (1 a 3); Whisper local sempre usa 1")
	chunkDelay := flag.Int("chunk-delay", transcriber.DefaultChunkDelaySec, "Segundos de espera entre lotes de áudio")
	procRetries := flag.Int("proc-retries", processor.DefaultProcRetries, "Número de tentativas do processador OpenRouter")
	chunkSeconds := flag.Int("chunk-seconds", 600, "Duração de cada chunk de áudio em segundos")
	prompt := flag.String("prompt", "", "Prompt do sistema para processar as transcrições (opcional)")
	merge := flag.Bool("merge", false, "Combinar todos os vídeos de canal/playlist em um único contexto")
	whisperModel := flag.String("whisper-model", transcriber.DefaultWhisperModel, "Modelo Whisper local (tiny/base/small/medium/large)")
	whisperFP16 := flag.Bool("whisper-fp16", true, "Usar FP16 no Whisper local (desative para GPUs antigas)")
	flag.Parse()
	if *concurrency < 1 || *concurrency > transcriber.MaxConcurrency {
		log.Fatalf("--concurrency deve estar entre 1 e %d", transcriber.MaxConcurrency)
	}

	if err := os.MkdirAll("output", 0755); err != nil {
		log.Fatal("Erro ao criar pasta output:", err)
	}

	if *transcriptPath != "" {
		fmt.Printf("Carregando transcrição de %s...\n", *transcriptPath)
		data, err := os.ReadFile(*transcriptPath)
		if err != nil {
			log.Fatal("Erro ao ler transcrição:", err)
		}

		if err := processAndSave(string(data), *procRetries, *prompt); err != nil {
			log.Fatal(err)
		}

		fmt.Println("Concluído!")
		return
	}

	if flag.NArg() < 1 {
		log.Fatal("Uso:\n  go run main.go <video-ou-url>\n  go run main.go <url-do-canal-ou-playlist>\n  go run main.go --transcript output/abc123_transcript.txt")
	}

	entrada := flag.Arg(0)

	if downloader.IsChannelURL(entrada) || downloader.IsPlaylistURL(entrada) {
		if downloader.IsChannelURL(entrada) {
			nome, err := downloader.GetChannelName(entrada)
			if err != nil {
				log.Fatalf("Erro ao obter nome do canal: %v", err)
			}
			fmt.Printf("Canal: %s\n", nome)
		} else {
			nome, err := downloader.GetPlaylistName(entrada)
			if err != nil {
				log.Fatalf("Erro ao obter nome da playlist: %v", err)
			}
			fmt.Printf("Playlist: %s\n", nome)
		}

		videos, err := downloader.ListChannelVideos(entrada)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("Encontrados %d vídeos.\n", len(videos))

		if *limit > 0 && *limit < len(videos) {
			videos = videos[:*limit]
		}

		if *merge {
			// Modo merge: transcreve todos, processa junto
			var transcripts []string
			for i, video := range videos {
				fmt.Printf("\n[%d/%d] Transcrevendo: %s\n", i+1, len(videos), video.Title)
				texto, err := transcribeVideo(video.URL, video.Title, *noGroq, *groqRetries, *groqWait, *chunkDelay, *chunkSeconds, *whisperModel, *whisperFP16, *concurrency)
				if err != nil {
					log.Printf("Erro ao transcrever %q: %v. Pulando...\n", video.Title, err)
					continue
				}
				transcripts = append(transcripts, fmt.Sprintf("### Vídeo: %s\n\n%s", video.Title, texto))

				if i < len(videos)-1 {
					fmt.Printf("\nAguardando %d segundos...\n", *delay)
					time.Sleep(time.Duration(*delay) * time.Second)
				}
			}

			if len(transcripts) == 0 {
				log.Fatal("Nenhum vídeo foi transcrito com sucesso.")
			}

			textoUnico := strings.Join(transcripts, "\n\n---\n\n")
			if err := processAndSave(textoUnico, *procRetries, *prompt); err != nil {
				log.Fatal(err)
			}
		} else {
			for i, video := range videos {
				fmt.Printf("\n[%d/%d]\n", i+1, len(videos))
				if err := processVideo(video.URL, video.Title, *noGroq, *groqRetries, *groqWait, *chunkDelay, *procRetries, *chunkSeconds, *prompt, *whisperModel, *whisperFP16, *concurrency); err != nil {
					log.Printf("Erro ao processar %q: %v. Pulando...\n", video.Title, err)
					continue
				}

				if i < len(videos)-1 {
					fmt.Printf("\nAguardando %d segundos...\n", *delay)
					time.Sleep(time.Duration(*delay) * time.Second)
				}
			}
		}
	} else {
		var title string
		if downloader.IsURL(entrada) {
			title = entrada
		} else {
			title = entrada
		}

		if err := processVideo(entrada, title, *noGroq, *groqRetries, *groqWait, *chunkDelay, *procRetries, *chunkSeconds, *prompt, *whisperModel, *whisperFP16, *concurrency); err != nil {
			log.Fatal(err)
		}
	}

	fmt.Println("\nConcluído!")
}
