package main

import (
	"agent-orchestrator/internal/apiserver"
	"agent-orchestrator/internal/model"
	"agent-orchestrator/internal/service"
	"bufio"
	"errors"
	"fmt"
	"go.uber.org/zap"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
)

const (
	colorReset  = "\033[0m"
	colorRed    = "\033[31m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorBlue   = "\033[34m"
	colorCyan   = "\033[36m"
)

var colorOutputEnabled = shouldUseColor()

type runOptions struct {
	registryPath string
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, colorize("❌ Error:", colorRed), err)
		os.Exit(1)
	}
}

func run(args []string) error {
	opts, remainingArgs, err := parseGlobalArgs(args)
	if err != nil {
		return err
	}
	if len(remainingArgs) == 0 {
		return errors.New(rootUsage())
	}

	switch remainingArgs[0] {
	case "feature":
		return runFeature(remainingArgs[1:], opts)
	case "server":
		return runServer(remainingArgs[1:], opts)
	default:
		return fmt.Errorf("unknown command %q\n\n%s", remainingArgs[0], rootUsage())
	}
}

func runFeature(args []string, opts runOptions) error {
	if len(args) == 0 {
		return errors.New(featureUsage())
	}

	switch args[0] {
	case "create":
		return createFeature(opts)
	case "list":
		return listFeatures(opts)
	case "path":
		return showFeaturePath(opts, args[1:])
	case "inspect":
		return inspectFeature(opts, args[1:])
	case "delete":
		return deleteFeature(opts, args[1:])
	default:
		return fmt.Errorf("unknown feature subcommand %q\n\n%s", args[0], featureUsage())
	}
}

func runServer(args []string, opts runOptions) error {
	addr, err := parseServerArgs(args)
	if err != nil {
		return err
	}

	mgr, err := newManager(opts)
	if err != nil {
		return err
	}

	logger, err := zap.NewDevelopment()
	if err != nil {
		return fmt.Errorf("failed to initialize zap logger: %w", err)
	}
	defer func() {
		_ = logger.Sync()
	}()

	handler := apiserver.NewHandler(mgr, logger)
	srv := &http.Server{
		Addr:    addr,
		Handler: handler,
	}

	fmt.Printf("%s API server listening on http://%s\n", colorize("🚀", colorGreen), addr)
	fmt.Printf("%s Registry: %s\n", colorize("🗂️", colorBlue), mgr.RegistryPath())
	logger.Info("server start",
		zap.String("addr", addr),
		zap.String("registry_path", mgr.RegistryPath()),
	)

	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server listen failed", zap.Error(err))
		return err
	}
	return nil
}

func createFeature(opts runOptions) error {
	mgr, err := newManager(opts)
	if err != nil {
		return err
	}

	repoMap, repoKeys, err := mgr.AvailableRepos()
	if err != nil {
		return err
	}
	if len(repoKeys) == 0 {
		return fmt.Errorf("no repos found in registry %q", mgr.RegistryPath())
	}

	reader := bufio.NewReader(os.Stdin)
	selectedRepoKeys, err := promptRepoSelection(reader, repoKeys, repoMap)
	if err != nil {
		return err
	}

	featureName, err := promptFeatureName(reader)
	if err != nil {
		return err
	}
	sessionProvider, err := promptSessionProvider(reader)
	if err != nil {
		return err
	}

	record, err := mgr.CreateFeature(service.CreateFeatureInput{
		FeatureName:     featureName,
		RepoKeys:        selectedRepoKeys,
		SessionProvider: sessionProvider,
	})
	if err != nil {
		return err
	}

	printCreatedSummary(record, mgr.RegistryPath())
	return nil
}

func listFeatures(opts runOptions) error {
	mgr, err := newManager(opts)
	if err != nil {
		return err
	}

	features, err := mgr.ListFeatures()
	if err != nil {
		return err
	}
	if len(features) == 0 {
		fmt.Println(colorize("ℹ️  No features found.", colorBlue))
		fmt.Println(colorize("🗂️  Registry:", colorCyan), mgr.RegistryPath())
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 8, 2, ' ', 0)
	fmt.Fprintln(w, colorize("FEATURE\tCREATED_AT\tREPOS\tTMUX_SESSION\tROOT_TMP_PATH", colorCyan))
	for _, feature := range features {
		repoKeys := make([]string, 0, len(feature.Repos))
		for _, repo := range feature.Repos {
			repoKeys = append(repoKeys, repo.RepoKey)
		}
		sort.Strings(repoKeys)

		session := feature.TmuxSessionName
		if session == "" {
			session = "-"
		}
		fmt.Fprintf(
			w,
			"%s\t%s\t%s\t%s\t%s\n",
			feature.FeatureName,
			feature.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
			strings.Join(repoKeys, ","),
			session,
			feature.RootTmpPath,
		)
	}
	_ = w.Flush()
	fmt.Println(colorize("🗂️  Registry:", colorCyan), mgr.RegistryPath())
	return nil
}

func showFeaturePath(opts runOptions, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: worktreectl feature path <feature-name>")
	}

	mgr, err := newManager(opts)
	if err != nil {
		return err
	}

	feature, err := mgr.GetFeature(args[0])
	if err != nil {
		return err
	}

	fmt.Println(colorize("🔎 Workspace:", colorBlue), feature.FeatureName)
	fmt.Println(colorize("📂 Root tmp path:", colorBlue), feature.RootTmpPath)
	if feature.TmuxSessionName != "" {
		fmt.Println(colorize("🧩 Tmux session:", colorBlue), feature.TmuxSessionName)
	}
	if feature.SessionProvider != "" {
		fmt.Println(colorize("🤖 Session provider:", colorBlue), feature.SessionProvider)
	}
	launchCmd := strings.TrimSpace(feature.SessionLaunchCmd)
	if launchCmd == "" {
		launchCmd = strings.TrimSpace(feature.ClaudeLaunchCmd)
	}
	if launchCmd != "" {
		fmt.Println(colorize("💻 Session command:", colorBlue), launchCmd)
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 8, 2, ' ', 0)
	fmt.Fprintln(w, colorize("REPO\tWORKTREE_PATH\tBRANCH", colorCyan))
	for _, repo := range feature.Repos {
		fmt.Fprintf(w, "%s\t%s\t%s\n", repo.RepoKey, repo.WorktreePath, repo.BranchName)
	}
	_ = w.Flush()
	return nil
}

func inspectFeature(opts runOptions, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: worktreectl feature inspect <feature-name>")
	}

	mgr, err := newManager(opts)
	if err != nil {
		return err
	}

	info, err := mgr.InspectInfo(args[0])
	if err != nil {
		return err
	}
	fmt.Printf("%s Opening tmux session %q...\n", colorize("🚪", colorBlue), info.TmuxSession)
	return mgr.AttachFeatureSession(args[0])
}

func deleteFeature(opts runOptions, args []string) error {
	force, featureName, err := parseDeleteArgs(args)
	if err != nil {
		return err
	}
	if featureName == "" {
		return errors.New("usage: worktreectl feature delete <feature-name> [--force]")
	}

	mgr, err := newManager(opts)
	if err != nil {
		return err
	}

	if err := mgr.DeleteFeature(featureName, force); err != nil {
		return err
	}
	fmt.Printf("%s Deleted feature %q and removed tracked resources.\n", colorize("✅", colorGreen), featureName)
	return nil
}

func parseDeleteArgs(args []string) (bool, string, error) {
	var featureArgs []string
	force := false

	for _, arg := range args {
		switch arg {
		case "--force":
			force = true
		default:
			if strings.HasPrefix(arg, "-") {
				return false, "", fmt.Errorf("unknown flag %q\n\nusage: worktreectl feature delete <feature-name> [--force]", arg)
			}
			featureArgs = append(featureArgs, arg)
		}
	}

	if len(featureArgs) != 1 {
		return false, "", errors.New("usage: worktreectl feature delete <feature-name> [--force]")
	}
	return force, featureArgs[0], nil
}

func newManager(opts runOptions) (*service.Manager, error) {
	return service.NewManager(service.ManagerOptions{
		RegistryPath: opts.registryPath,
	})
}

func promptRepoSelection(reader *bufio.Reader, repoKeys []string, repoMap map[string]string) ([]string, error) {
	for {
		fmt.Println(colorize("📦 Available repositories:", colorCyan))
		for i, key := range repoKeys {
			fmt.Printf("  %d) %s -> %s\n", i+1, key, repoMap[key])
		}
		fmt.Print(colorize("👉 Select repos by number (comma-separated) or 'all': ", colorBlue))

		line, err := readLine(reader)
		if err != nil {
			return nil, err
		}
		input := strings.TrimSpace(line)
		if input == "" {
			fmt.Println(colorize("⚠️  Selection cannot be empty.", colorYellow))
			continue
		}
		if strings.EqualFold(input, "all") {
			return repoKeys, nil
		}

		parts := strings.Split(input, ",")
		seen := map[int]struct{}{}
		selected := make([]string, 0, len(parts))
		valid := true

		for _, part := range parts {
			part = strings.TrimSpace(part)
			idx, convErr := strconv.Atoi(part)
			if convErr != nil || idx < 1 || idx > len(repoKeys) {
				fmt.Printf("%s Invalid repo selection: %q\n", colorize("⚠️ ", colorYellow), part)
				valid = false
				break
			}
			if _, exists := seen[idx]; exists {
				continue
			}
			seen[idx] = struct{}{}
			selected = append(selected, repoKeys[idx-1])
		}

		if !valid {
			continue
		}
		if len(selected) == 0 {
			fmt.Println(colorize("⚠️  At least one repository must be selected.", colorYellow))
			continue
		}
		return selected, nil
	}
}

func promptFeatureName(reader *bufio.Reader) (string, error) {
	for {
		fmt.Print(colorize("🌿 Branch / workspace name (e.g. checkout-retry or feat/checkout-retry): ", colorBlue))
		line, err := readLine(reader)
		if err != nil {
			return "", err
		}
		featureName := strings.TrimSpace(line)
		if err := service.ValidateFeatureName(featureName); err != nil {
			fmt.Printf("%s %v\n", colorize("⚠️", colorYellow), err)
			continue
		}
		return featureName, nil
	}
}

func promptSessionProvider(reader *bufio.Reader) (string, error) {
	for {
		fmt.Println(colorize("🤖 Session provider options:", colorCyan))
		fmt.Println("  1) claude")
		fmt.Println("  2) codex")
		fmt.Print(colorize("👉 Select provider [claude]: ", colorBlue))

		line, err := readLine(reader)
		if err != nil {
			return "", err
		}
		input := strings.ToLower(strings.TrimSpace(line))
		switch input {
		case "", "1", service.SessionProviderClaude:
			return service.SessionProviderClaude, nil
		case "2", service.SessionProviderCodex:
			return service.SessionProviderCodex, nil
		default:
			fmt.Printf(
				"%s Invalid provider %q. Choose %q or %q.\n",
				colorize("⚠️", colorYellow),
				input,
				service.SessionProviderClaude,
				service.SessionProviderCodex,
			)
		}
	}
}

func readLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	if err != nil {
		if errors.Is(err, io.EOF) {
			return strings.TrimSpace(line), nil
		}
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func printCreatedSummary(feature model.FeatureRecord, registryPath string) {
	fmt.Printf("%s Created workspace %q\n", colorize("✅", colorGreen), feature.FeatureName)
	fmt.Println(colorize("📂 Root tmp path:", colorBlue), feature.RootTmpPath)
	if feature.TmuxSessionName != "" {
		fmt.Println(colorize("🧩 Tmux session:", colorBlue), feature.TmuxSessionName)
	}
	if feature.SessionProvider != "" {
		fmt.Println(colorize("🤖 Session provider:", colorBlue), feature.SessionProvider)
	}
	launchCmd := strings.TrimSpace(feature.SessionLaunchCmd)
	if launchCmd == "" {
		launchCmd = strings.TrimSpace(feature.ClaudeLaunchCmd)
	}
	if launchCmd != "" {
		fmt.Println(colorize("💻 Session command:", colorBlue), launchCmd)
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 8, 2, ' ', 0)
	fmt.Fprintln(w, colorize("REPO\tWORKTREE_PATH\tBRANCH", colorCyan))
	for _, repo := range feature.Repos {
		fmt.Fprintf(w, "%s\t%s\t%s\n", repo.RepoKey, repo.WorktreePath, repo.BranchName)
	}
	_ = w.Flush()
	fmt.Println(colorize("🗂️  Registry:", colorCyan), registryPath)
}

func rootUsage() string {
	return "Usage:\n  worktreectl [--registry <path-to-registry.json>] feature <create|list|path|inspect|delete>\n  worktreectl [--registry <path-to-registry.json>] server [--addr :52291]"
}

func featureUsage() string {
	return "Usage:\n  worktreectl [--registry <path-to-registry.json>] feature create\n  worktreectl feature list\n  worktreectl feature path <feature-name>\n  worktreectl feature inspect <feature-name>\n  worktreectl feature delete <feature-name> [--force]"
}

func parseGlobalArgs(args []string) (runOptions, []string, error) {
	var opts runOptions
	if len(args) == 0 {
		return opts, args, nil
	}

	remaining := make([]string, 0, len(args))
	i := 0
	for i < len(args) {
		arg := args[i]
		switch {
		case strings.HasPrefix(arg, "--config="), arg == "--config":
			return opts, nil, errors.New("--config is no longer supported; manage repos via API/UI repo registry")
		case strings.HasPrefix(arg, "--registry="):
			opts.registryPath = strings.TrimSpace(strings.TrimPrefix(arg, "--registry="))
			if opts.registryPath == "" {
				return opts, nil, errors.New("empty value for --registry")
			}
			i++
		case arg == "--registry":
			if i+1 >= len(args) {
				return opts, nil, errors.New("missing value for --registry")
			}
			opts.registryPath = strings.TrimSpace(args[i+1])
			if opts.registryPath == "" {
				return opts, nil, errors.New("empty value for --registry")
			}
			i += 2
		default:
			remaining = append(remaining, args[i:]...)
			i = len(args)
		}
	}

	return opts, remaining, nil
}

func parseServerArgs(args []string) (string, error) {
	addr := ":52291"
	i := 0
	for i < len(args) {
		arg := args[i]
		switch {
		case strings.HasPrefix(arg, "--addr="):
			value := strings.TrimSpace(strings.TrimPrefix(arg, "--addr="))
			if value == "" {
				return "", errors.New("empty value for --addr")
			}
			addr = value
			i++
		case arg == "--addr":
			if i+1 >= len(args) {
				return "", errors.New("missing value for --addr")
			}
			value := strings.TrimSpace(args[i+1])
			if value == "" {
				return "", errors.New("empty value for --addr")
			}
			addr = value
			i += 2
		default:
			return "", fmt.Errorf("unknown server flag %q", arg)
		}
	}
	return addr, nil
}

func colorize(text, color string) string {
	if !colorOutputEnabled {
		return text
	}
	return color + text + colorReset
}

func shouldUseColor() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	info, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}
