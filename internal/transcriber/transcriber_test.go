package transcriber

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestOrdemDosChunks(t *testing.T) {
	segundo := make(chan struct{})
	groq := func(path string) (string, error) {
		switch path {
		case "um":
			select {
			case <-segundo:
			case <-time.After(2 * time.Second):
				t.Error("o segundo chunk não começou em paralelo")
			}
		case "dois":
			close(segundo)
		}
		return path, nil
	}
	local := func(string) (string, error) { t.Error("fallback inesperado"); return "", nil }
	texto, err := transcribeChunks([]string{"um", "dois", "três"}, 2, 0, groq, local)
	if err != nil || texto != "um dois três" {
		t.Fatalf("texto %q, erro %v", texto, err)
	}
}

func TestWhisperEmSerie(t *testing.T) {
	for _, forceLocal := range []bool{true, false} {
		var ativos, chamadas atomic.Int32
		var groq func(string) (string, error)
		if !forceLocal {
			groq = func(string) (string, error) { return "", errors.New("indisponível") }
		}
		local := func(path string) (string, error) {
			if ativos.Add(1) != 1 {
				t.Error("dois processos locais simultâneos")
			}
			defer ativos.Add(-1)
			chamadas.Add(1)
			time.Sleep(time.Millisecond)
			return path, nil
		}
		texto, err := transcribeChunks([]string{"a", "b", "c"}, 3, 0, groq, local)
		if err != nil || texto != "a b c" || chamadas.Load() != 3 {
			t.Fatalf("local=%t, texto %q, erro %v", forceLocal, texto, err)
		}
	}
}

func TestFalhaEsperaLoteESuspendeProximo(t *testing.T) {
	falha := errors.New("sem saída")
	var concluiu atomic.Bool
	groq := func(path string) (string, error) {
		if path == "a" {
			return "", errors.New("indisponível")
		}
		if path == "c" {
			t.Error("iniciou outro lote depois da falha")
		}
		time.Sleep(5 * time.Millisecond)
		concluiu.Store(true)
		return path, nil
	}
	local := func(string) (string, error) { return "", falha }
	texto, err := transcribeChunks([]string{"a", "b", "c"}, 2, 0, groq, local)
	if !concluiu.Load() || texto != "" || !errors.Is(err, falha) || !strings.Contains(err.Error(), "chunk a") {
		t.Fatalf("texto %q, erro %v, concluiu %v", texto, err, concluiu.Load())
	}
}

func TestLimites(t *testing.T) {
	for _, n := range []int{-1, 0, 4} {
		if _, err := transcribeChunks(nil, n, 0, nil, nil); err == nil {
			t.Errorf("aceitou %d", n)
		}
	}
	if texto, err := transcribeChunks(nil, 1, 0, nil, nil); err != nil || texto != "" {
		t.Errorf("entrada vazia: %q, %v", texto, err)
	}
}
