package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	workspace := flag.String("workspace", "", "existing practice directory")
	task := flag.String("task", "", "one task for the agent")
	model := flag.String("model", "", "installed Ollama model with tool support")
	endpoint := flag.String("ollama", "http://127.0.0.1:11434", "local Ollama base URL")
	flag.Parse()
	if *workspace == "" || *model == "" || strings.TrimSpace(*task) == "" {
		return errors.New("supply -workspace, -model and -task")
	}
	root, err := os.OpenRoot(*workspace)
	if err != nil {
		return err
	}
	defer root.Close()
	chat, err := ollamaChat(*endpoint, *model)
	if err != nil {
		return err
	}
	answer, err := runAgent(ctx, root, chat, *task, os.Stdout)
	if err == nil {
		fmt.Println(answer)
	}
	return err
}
