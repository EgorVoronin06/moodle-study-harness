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

const usage = `Способы запуска

  go run . plan --help
      Справка по команде планирования.
  go run . -workspace .\practice -model qwen3:4b -task "Перечисли файлы"
      Пример запуска файлового агента.`

func main() {
	if len(os.Args) == 1 {
		fmt.Println(usage)
		return
	}
	if os.Args[1] == "plan" {
		runPlan(os.Args[2:])
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runPlan(args []string) {
	flags := flag.NewFlagSet("plan", flag.ExitOnError)
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Команда plan предназначена для планирования. Пока доступна заглушка.")
		fmt.Fprintln(flags.Output(), "Пример запуска: go run . plan")
	}
	flags.Parse(args)
	fmt.Println("Команда plan добавлена. Планирование будет реализовано в следующих задачах")
}

func run(ctx context.Context) error {
	workspace := flag.String("workspace", "", "existing practice directory")
	task := flag.String("task", "", "one task for the agent")
	model := flag.String("model", "", "installed Ollama model with tool support")
	endpoint := flag.String("ollama", "http://127.0.0.1:11434", "local Ollama base URL")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), usage)
		fmt.Fprintln(flag.CommandLine.Output(), "\nФлаги файлового агента")
		flag.PrintDefaults()
	}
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
