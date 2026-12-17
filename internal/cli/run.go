package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

func Execute(ctx context.Context, options Options) int {
	if options.Out == nil {
		options.Out = io.Discard
	}
	if options.Err == nil {
		options.Err = io.Discard
	}
	render := renderer{mode: preparseOutputMode(options.Args), out: options.Out, err: options.Err}
	globals, args, err := extractGlobals(options.Args)
	if options.Mode == ModeMeta && hasPasswordArgument(options.Args) {
		return render.failure("cli", passwordArgumentError())
	}
	if err != nil {
		return render.failure("cli", invalidArgument(err))
	}
	render.mode = globals.output
	version := options.Version
	if version == "" {
		version = "dev"
	}
	if globals.version {
		if len(args) != 0 {
			return render.failure("version", invalidArgument(fmt.Errorf("--version does not take positional arguments")))
		}
		return (commandRuntime{render: render, version: version}).runVersion()
	}
	if options.NewGateway == nil {
		return render.failure("cli", internalError("gateway factory is unavailable"))
	}
	paths := options.Paths
	if options.ResolvePaths != nil {
		resolved, resolveErr := options.ResolvePaths()
		if resolveErr != nil {
			return StartupFailure(options.Args, options.Out, options.Err, resolveErr)
		}
		paths = resolved
	}
	paths = config.WithConfigPath(paths, globals.configPath)
	providerOptions := config.ProviderOptions{}
	if options.ProviderOptions != nil {
		providerOptions = *options.ProviderOptions
	}
	if providerOptions.BaseDir == "" {
		providerOptions.BaseDir = paths.BaseDir
	}
	if providerOptions.Input == nil {
		providerOptions.Input = options.Input
	}
	if providerOptions.Output == nil {
		providerOptions.Output = options.Err
	}
	runtime := commandRuntime{
		gateway: options.NewGateway(paths),
		updater: options.Updater,
		store:   &config.Store{Path: paths.ConfigFile, MigrationJournal: paths.MigrationJournal},
		paths:   paths, render: render, input: options.Input, isTTY: options.IsTTY,
		profile: globals.profile, bindIP: globals.bindIP, version: version,
		providerOptions: providerOptions,
	}
	switch options.Mode {
	case ModeMeta:
		return runtime.runMeta(ctx, args)
	case ModeLegacy:
		return runtime.runLegacy(ctx, args)
	default:
		return render.failure("cli", invalidArgument(fmt.Errorf("unknown CLI mode")))
	}
}

func (r commandRuntime) runMeta(ctx context.Context, args []string) int {
	if len(args) == 0 {
		return r.runStatus(ctx, true)
	}
	switch args[0] {
	case "status":
		if containsHelpFlag(args[1:]) {
			return r.renderMetaHelp("status")
		}
		if len(args) != 1 {
			return r.render.failure("status", invalidArgument(fmt.Errorf("status takes no positional arguments")))
		}
		return r.runStatus(ctx, false)
	case "login":
		if containsHelpFlag(args[1:]) {
			return r.renderMetaHelp("login")
		}
		loginArgs, err := normalizeMetaLoginArgs(args[1:])
		if err != nil {
			return r.render.failure("login", invalidArgument(err))
		}
		return r.runLogin(ctx, loginArgs, false)
	case "logout":
		if containsHelpFlag(args[1:]) {
			return r.renderMetaHelp("logout")
		}
		return r.runLogout(ctx, args[1:])
	case "doctor":
		if containsHelpFlag(args[1:]) {
			return r.renderMetaHelp("doctor")
		}
		return r.runDoctor(ctx, args[1:])
	case "keepalive":
		return r.runKeepalive(ctx, args[1:])
	case "logo":
		if containsHelpFlag(args[1:]) {
			return r.renderMetaHelp("logo")
		}
		return r.runLogo(args[1:])
	case "session":
		if containsHelpFlag(args[1:]) {
			return r.renderMetaHelp("session")
		}
		return r.runSession(ctx, args[1:])
	case "account":
		if containsHelpFlag(args[1:]) {
			return r.renderMetaHelp("account")
		}
		return r.runAccount(ctx, args[1:])
	case "network":
		if containsHelpFlag(args[1:]) {
			return r.renderMetaHelp("network")
		}
		if len(args) == 2 && args[1] == "list" {
			return r.runNetworkList(ctx)
		}
		if len(args) >= 2 && args[1] == "scan" {
			scope, err := parseScanScope(args[2:])
			if err != nil {
				return r.render.failure("network.scan", invalidArgument(err))
			}
			return r.runNetworkScanScope(ctx, scope)
		}
		return r.render.failure("network", invalidArgument(fmt.Errorf("usage: ipgw-meta network <list|scan>")))
	case "profile":
		if containsHelpFlag(args[1:]) {
			return r.renderMetaHelp("profile")
		}
		return r.runProfile(ctx, args[1:])
	case "update":
		if containsHelpFlag(args[1:]) {
			return r.renderMetaHelp("update")
		}
		return r.runUpdate(ctx, args[1:])
	case "help", "--help", "-h":
		topic := ""
		if args[0] == "help" && len(args) >= 2 {
			topic = args[1]
		}
		return r.renderMetaHelp(topic)
	default:
		return r.render.failure("cli", invalidArgument(fmt.Errorf("unknown command")))
	}
}

func (r commandRuntime) renderMetaHelp(topic string) int {
	if r.render.mode == outputHuman {
		r.printMetaCommandHelp(topic)
	}
	payload := map[string]any{"mode": "meta"}
	if topic != "" {
		payload["topic"] = topic
	}
	return r.render.success("help", payload)
}

func (r commandRuntime) renderLegacyHelp(topic string) int {
	if r.render.mode == outputHuman {
		r.printLegacyCommandHelp(topic)
	}
	payload := map[string]any{"mode": "legacy"}
	if topic != "" {
		payload["topic"] = topic
	}
	return r.render.success("help", payload)
}

func normalizeMetaLoginArgs(args []string) ([]string, error) {
	normalized := make([]string, 0, len(args)+1)
	methodSeen := false
	switchSeen := false
	qrProviderSeen := false
	qrImageSeen := false
	for i := 0; i < len(args); i++ {
		argument := args[i]
		switch {
		case argument == "--switch" || argument == "-s":
			if switchSeen {
				return nil, fmt.Errorf("--switch was specified more than once")
			}
			switchSeen = true
			normalized = append(normalized, "--switch")
		case argument == "--method" || argument == "-m":
			if methodSeen {
				return nil, fmt.Errorf("--method was specified more than once")
			}
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				return nil, fmt.Errorf("--method requires password, qr, sms, or key")
			}
			i++
			method := args[i]
			if method != "password" && method != "qr" && method != "sms" && method != "key" {
				return nil, fmt.Errorf("--method must be password, qr, sms, or key")
			}
			methodSeen = true
			normalized = append(normalized, "--method", method)
		case strings.HasPrefix(argument, "--method="):
			if methodSeen {
				return nil, fmt.Errorf("--method was specified more than once")
			}
			method := strings.TrimPrefix(argument, "--method=")
			if method != "password" && method != "qr" && method != "sms" && method != "key" {
				return nil, fmt.Errorf("--method must be password, qr, sms, or key")
			}
			methodSeen = true
			normalized = append(normalized, "--method", method)
		case argument == "--qr-provider":
			if qrProviderSeen {
				return nil, fmt.Errorf("--qr-provider was specified more than once")
			}
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				return nil, fmt.Errorf("--qr-provider requires neu or wechat")
			}
			i++
			provider, err := parseQRProviderValue(args[i])
			if err != nil {
				return nil, err
			}
			qrProviderSeen = true
			normalized = append(normalized, "--qr-provider", string(provider))
		case strings.HasPrefix(argument, "--qr-provider="):
			if qrProviderSeen {
				return nil, fmt.Errorf("--qr-provider was specified more than once")
			}
			provider, err := parseQRProviderValue(strings.TrimPrefix(argument, "--qr-provider="))
			if err != nil {
				return nil, err
			}
			qrProviderSeen = true
			normalized = append(normalized, "--qr-provider", string(provider))
		case argument == "--qr-image":
			if qrImageSeen {
				return nil, fmt.Errorf("--qr-image was specified more than once")
			}
			qrImageSeen = true
			normalized = append(normalized, "--qr-image")
		default:
			return nil, fmt.Errorf("unknown login argument")
		}
	}
	return normalized, nil
}

func (r commandRuntime) runLegacy(ctx context.Context, args []string) int {
	if len(args) == 0 {
		return r.runLogin(ctx, nil, true)
	}
	if isLegacyTopLevelLoginFlag(args[0]) {
		if containsHelpFlag(args) {
			return r.renderLegacyHelp("login")
		}
		return r.runLogin(ctx, args, true)
	}
	switch args[0] {
	case "login":
		if containsHelpFlag(args[1:]) {
			return r.renderLegacyHelp("login")
		}
		return r.runLogin(ctx, args[1:], true)
	case "logout":
		if containsHelpFlag(args[1:]) {
			return r.renderLegacyHelp("")
		}
		if len(args) != 1 {
			return r.render.failure("logout", invalidArgument(fmt.Errorf("logout takes no positional arguments")))
		}
		return r.runLogout(ctx, nil)
	case "test", "status":
		if containsHelpFlag(args[1:]) {
			return r.renderLegacyHelp("")
		}
		if len(args) != 1 {
			return r.render.failure("status", invalidArgument(fmt.Errorf("status takes no positional arguments")))
		}
		return r.runStatus(ctx, false)
	case "info":
		if containsHelpFlag(args[1:]) {
			return r.renderLegacyHelp("info")
		}
		return r.runLegacyInfo(ctx, args[1:])
	case "kick":
		if containsHelpFlag(args[1:]) {
			return r.renderLegacyHelp("kick")
		}
		return r.runLegacyKick(ctx, args[1:])
	case "config":
		if len(args) == 3 && args[1] == "account" && (args[2] == "list" || args[2] == "ls" || args[2] == "show") {
			return r.runProfile(ctx, []string{"list"})
		}
		return r.render.failure("config", invalidArgument(fmt.Errorf("use ipgw-meta profile commands for the new secret-free configuration")))
	case "version":
		return r.runVersion()
	case "update":
		if containsHelpFlag(args[1:]) {
			return r.renderLegacyHelp("update")
		}
		return r.runUpdate(ctx, args[1:])
	case "help", "--help", "-h":
		topic := ""
		if args[0] == "help" && len(args) >= 2 {
			topic = args[1]
		}
		return r.renderLegacyHelp(topic)
	default:
		return r.render.failure("cli", invalidArgument(fmt.Errorf("unsupported legacy command")))
	}
}

func isLegacyTopLevelLoginFlag(argument string) bool {
	switch argument {
	case "-u", "--username", "-p", "--password":
		return true
	}
	return (strings.HasPrefix(argument, "-u") && !strings.HasPrefix(argument, "--") && len(argument) > 2) ||
		(strings.HasPrefix(argument, "-p") && !strings.HasPrefix(argument, "--") && len(argument) > 2) ||
		strings.HasPrefix(argument, "--username=") || strings.HasPrefix(argument, "--password=")
}

func extractGlobals(args []string) (globalOptions, []string, error) {
	options := globalOptions{output: outputHuman}
	remaining := make([]string, 0, len(args))
	outputSeen := false
	profiles, configs, bindings := 0, 0, 0
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			// The transfer parser needs the boundary to distinguish a filename
			// from a switch, including flags such as --help and --yes.
			if isTransfer(remaining) {
				remaining = append(remaining, "--")
			}
			remaining = append(remaining, args[i+1:]...)
			break
		}
		// Do not splice a credential mapping across an extracted global flag.
		if isTransfer(remaining) && remaining[1] == "import" && arg == "--credential" &&
			(i+1 == len(args) || strings.HasPrefix(args[i+1], "--")) {
			return options, nil, fmt.Errorf("--credential requires NAME=PROVIDER")
		}
		name, value, inline := splitLongFlag(arg)
		var destination *string
		switch name {
		case "--json":
			if inline {
				return options, nil, fmt.Errorf("--json does not take a value")
			}
			if outputSeen {
				return options, nil, fmt.Errorf("output mode was specified more than once")
			}
			options.output = outputJSON
			outputSeen = true
			continue
		case "--version", "-V":
			if inline {
				return options, nil, fmt.Errorf("--version does not take a value")
			}
			if options.version {
				return options, nil, fmt.Errorf("--version was specified more than once")
			}
			options.version = true
			continue
		case "--output":
			if outputSeen {
				return options, nil, fmt.Errorf("output mode was specified more than once")
			}
		case "--config":
			configs++
			destination = &options.configPath
		case "--profile":
			profiles++
			destination = &options.profile
		case "--bind-ip":
			bindings++
			destination = &options.bindIP
		default:
			remaining = append(remaining, arg)
			continue
		}
		if !inline {
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				return options, nil, fmt.Errorf("%s requires a value", name)
			}
			i++
			value = args[i]
		}
		if isPasswordArgument(value) {
			return options, nil, fmt.Errorf("%s requires a non-secret value", name)
		}
		if name == "--output" {
			switch outputMode(value) {
			case outputHuman:
				options.output = outputHuman
			case outputJSON:
				options.output = outputJSON
			default:
				return options, nil, fmt.Errorf("--output must be human or json")
			}
			outputSeen = true
			continue
		}
		*destination = value
	}
	if isTransfer(remaining) && (bindings != 0 || configs > 1 || configs == 1 && strings.TrimSpace(options.configPath) == "" ||
		profiles > 1 || profiles == 1 && (remaining[1] == "import" || strings.TrimSpace(options.profile) == "")) {
		return options, nil, fmt.Errorf("invalid or duplicate profile transfer option")
	}
	return options, remaining, nil
}

// preparseOutputMode is deliberately non-validating. It only discovers an
// explicit request for JSON so that later parse/startup failures can still use
// the one-envelope contract. extractGlobals remains the authority for syntax,
// duplicates, and conflicts.
func preparseOutputMode(args []string) outputMode {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		if arg == "--json" || arg == "--output=json" {
			return outputJSON
		}
		if arg == "--output" && i+1 < len(args) && args[i+1] == "json" {
			return outputJSON
		}
	}
	return outputHuman
}

func splitLongFlag(arg string) (name, value string, inline bool) {
	if index := strings.IndexByte(arg, '='); strings.HasPrefix(arg, "--") && index > 2 {
		return arg[:index], arg[index+1:], true
	}
	return arg, "", false
}

func invalidArgument(err error) error {
	if err == nil {
		return &ipgw.Error{Code: ipgw.CodeInvalidArgument, Message: "invalid arguments"}
	}
	message := err.Error()
	cause := err
	// Argument errors built with %q may contain an arbitrary command-line
	// token. Do not retain or expose that token: it can be --password=SECRET.
	if strings.Contains(message, `"`) {
		message = "invalid arguments"
		cause = nil
	}
	return &ipgw.Error{Code: ipgw.CodeInvalidArgument, Message: message, Cause: cause}
}

func passwordArgumentError() error {
	return &ipgw.Error{
		Code:    ipgw.CodeInvalidArgument,
		Message: "passwords may not be supplied on the command line; use a credential provider",
	}
}

func hasPasswordArgument(args []string) bool {
	for _, arg := range args {
		if isPasswordArgument(arg) {
			return true
		}
	}
	return false
}

func isPasswordArgument(arg string) bool {
	return arg == "--password" || strings.HasPrefix(arg, "--password=") ||
		arg == "-p" || (strings.HasPrefix(arg, "-p") && len(arg) > 2)
}

func configFailure(err error) error {
	return &ipgw.Error{Code: ipgw.CodeConfig, Message: err.Error(), Cause: err}
}

func internalError(message string) error {
	return &ipgw.Error{Code: ipgw.CodeInternal, Message: message}
}
