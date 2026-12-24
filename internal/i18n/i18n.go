// Package i18n traduz chaves pontuadas (ex.: rsi.error.list) para a API.
package i18n

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Lang é o idioma ativo da API.
var (
	mu       sync.RWMutex
	messages = map[string]map[string]string{}
	current  = "pt-BR"
)

// Load carrega um catálogo de mensagens e achata as chaves pontuadas.
func Load(lang, path string) error {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return err
	}
	var nested map[string]any
	if err := json.Unmarshal(raw, &nested); err != nil {
		return err
	}
	flat := map[string]string{}
	flatten("", nested, flat)
	mu.Lock()
	messages[lang] = flat
	mu.Unlock()
	return nil
}

func flatten(prefix string, node map[string]any, out map[string]string) {
	for k, v := range node {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}
		switch val := v.(type) {
		case string:
			out[key] = val
		case map[string]any:
			flatten(key, val, out)
		}
	}
}

// SetLang troca o idioma ativo.
func SetLang(lang string) {
	mu.Lock()
	current = lang
	mu.Unlock()
}

// T traduz a chave; devolve a própria chave se faltar.
func T(key string) string {
	mu.RLock()
	defer mu.RUnlock()
	if msg, ok := messages[current][key]; ok {
		return msg
	}
	if msg, ok := messages["pt-BR"][key]; ok {
		return msg
	}
	return key
}

// Tf traduz e substitui placeholders nomeados {nome} pelos valores de args.
func Tf(key string, args map[string]any) string {
	msg := T(key)
	for name, v := range args {
		msg = strings.ReplaceAll(msg, "{"+name+"}", fmt.Sprint(v))
	}
	return msg
}
