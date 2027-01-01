# 🎬 text-processing

**Projeto educacional — NLP + Go + APIs de IA**

Este é um projeto **exclusivamente educacional**, criado para aprender na prática como integrar Go com APIs de transcrição e modelos de linguagem. Não tem ambição de ser ferramenta profissional, produto ou serviço.

Nasceu de uma necessidade real — pegar vídeos do YouTube (ou locais), transcrever o áudio e mandar o conteúdo para um LLM — mas o objetivo sempre foi **aprender no caminho**, não entregar um software pronto.

Tudo aqui foi construído na base da tentativa e erro, e continua sendo. O foco não é ser bonito ou eficiente, mas sim explorar na prática:

- **Go** como linguagem principal (cli, organização de pacotes, `exec.Command`, `goroutines` implícitas no fluxo)
- **APIs de IA** (Groq, OpenRouter) e seus limites (rate limit, tokens, modelos gratuitos)
- **Whisper** local (instalação, desempenho GPU vs CPU, modelos tiny/small, FP16)
- **yt-dlp** como extrator de mídia (vídeos avulsos, canais, playlists)
- **ffmpeg** para manipulação de áudio (extração, chunking)

Nada aqui é production-ready, e tá tudo bem. O código foi escrito para funcionar e para ser entendido, não para ser bonito.

---

## O que faz

```
URL do YouTube / arquivo local
        │
        ▼
   Baixa o vídeo (yt-dlp)
        │
        ▼
   Extrai o áudio (ffmpeg)
        │
        ▼
   Divide em chunks de N segundos
        │
        ▼
   Transcreve (Groq → Whisper local)
        │
        ▼
   Manda pro OpenRouter com seu prompt
        │
        ▼
   Salva transcrição + resultado em .txt / .md
```

Também rola processar canais e playlists inteiros, seja um resultado por vídeo ou tudo junto no mesmo contexto (flag `--merge`).

---

## Pré-requisitos

- Go 1.22+
- `yt-dlp` instalado (`pip install yt-dlp` ou `apt install yt-dlp`)
- `ffmpeg` e `ffprobe`
- Chaves de API no `.env`:
  ```
  GROQ_API_KEY=gsk_...
  OPENROUTER_API_KEY=sk-or-v1-...
  ```

### Whisper local (fallback)

```bash
python3 -m venv /tmp/whisper-venv
/tmp/whisper-venv/bin/pip install openai-whisper
```

---

## Comandos básicos

```bash
# Vídeo único (qualquer URL do YouTube ou arquivo local)
go run main.go "https://youtube.com/watch?v=abc123"

# Canal inteiro (um resultado por vídeo)
go run main.go "https://youtube.com/@canal"

# Playlist
go run main.go "https://youtube.com/playlist?list=PL..."

# Canal/playlist com tudo num contexto só
go run main.go --merge "https://youtube.com/@canal"

# Prompt customizado
go run main.go --prompt "Faça um resumo em tópicos" video.mp4

# Até dois chunks por lote no Groq, com a transcrição na ordem do vídeo
go run main.go --concurrency 2 video.mp4

# Só processar uma transcrição que já existe
go run main.go --transcript output/abc123_transcript.txt
```

### Flags úteis

| Flag              | Padrão | O que faz                                |
| ----------------- | ------ | ---------------------------------------- |
| `--no-groq`       | false  | Pula Groq, usa Whisper local direto      |
| `--whisper-model` | tiny   | Modelo: tiny, base, small, medium, large |
| `--whisper-fp16`  | true   | FP16 na GPU (desligue se der NaN)        |
| `--merge`         | false  | Junta todos os vídeos num prompt só      |
| `--prompt`        | —      | Seu próprio prompt de sistema            |
| `--limit`         | 0      | Quantos vídeos processar de um canal     |
| `--delay`         | 30     | Segundos entre vídeos                    |
| `--groq-retries`  | 2      | Tentativas do Groq em caso de erro       |
| `--groq-wait`     | 60     | Segundos de espera entre retry do Groq   |
| `--chunk-seconds` | 600    | Tamanho de cada chunk em segundos        |
| `--concurrency`   | 1      | Chunks por lote no Groq (1 a 3)          |
| `--chunk-delay`   | 5      | Segundos entre lotes                     |
| `--proc-retries`  | 5      | Tentativas do OpenRouter                 |
| `--transcript`    | —      | Pula download/transcrição, só processa   |

Com o padrão 1, cada parte termina antes da próxima começar. Aumentar a concorrência pode atingir o limite do Groq mais cedo. Cada parte mantém suas próprias tentativas e espera em caso de 429. Com `--no-groq` ou na recuperação de falhas, o Whisper local processa uma parte por vez.

---

## Por que existe

Estudar programação com exemplos inventados é chato. Pegar um problema real — "quero transcrever e resumir vídeos do YouTube" — força a gente a lidar com:

- APIs que rate-limitam sem aviso
- Modelos de IA que custam dinheiro (ou são gratuitos mas instáveis)
- GPU que funciona com uns modelos e com outros não
- Scripts que demoram 30 minutos e do nada quebram no meio
- yt-dlp que atualiza e quebra tudo

A graça está em resolver cada pedra no caminho.

---

## Licença

MIT. 
