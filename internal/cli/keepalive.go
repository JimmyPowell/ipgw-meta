package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/keepalive"
)

type keepaliveOptions struct {
	method   ipgw.AuthMethod
	interval int
}

func parseKeepalive(args []string) (keepaliveOptions, error) {
	opts := keepaliveOptions{interval: 60}
	invalid := errors.New("expected --method key|password and optional --interval 15..3600")
	intervalSet := false
	for i := 0; i < len(args); i++ {
		name, value, inline := splitLongFlag(args[i])
		if !inline {
			i++
			if i >= len(args) {
				return opts, invalid
			}
			value = args[i]
		}
		switch name {
		case "-m", "--method":
			if opts.method != "" || (value != "key" && value != "password") {
				return opts, invalid
			}
			opts.method = ipgw.AuthMethod(value)
		case "--interval":
			seconds, err := strconv.Atoi(value)
			if intervalSet || err != nil || seconds < 15 || seconds > 3600 {
				return opts, invalid
			}
			opts.interval = seconds
			intervalSet = true
		default:
			return opts, invalid
		}
	}
	if opts.method == "" {
		return opts, invalid
	}
	return opts, nil
}

func (r commandRuntime) runKeepalive(ctx context.Context, args []string) int {
	if containsHelpFlag(args) {
		return r.renderMetaHelp("keepalive")
	}
	if len(args) == 0 || (args[0] != "run" && args[0] != "systemd") {
		return r.render.failure("keepalive", invalidArgument(errors.New("expected run or systemd")))
	}
	cmd := "keepalive." + args[0]
	opts, err := parseKeepalive(args[1:])
	if err != nil {
		if r.render.mode == outputHuman {
			fmt.Fprintln(r.render.err, "请显式指定 --method key 或 --method password，--interval 范围为 15–3600 秒。")
		}
		return r.render.failure(cmd, invalidArgument(err))
	}
	if ctx.Err() != nil {
		return r.render.failure(cmd, ctx.Err())
	}
	if args[0] == "systemd" && runtime.GOOS != "linux" {
		return r.render.failure(cmd, &ipgw.Error{Code: ipgw.CodeUnsupported, Message: "keepalive systemd requires Linux"})
	}
	target, err := keepalive.Resolve(r.store, r.profile, r.bindIP)
	if err != nil {
		if r.render.mode == outputHuman {
			fmt.Fprintln(r.render.err, "请检查 Profile 与出口。保活仅支持 env 或受限 file 凭据。")
		}
		return r.render.failure(cmd, configFailure(err))
	}
	if args[0] == "systemd" {
		exe, err := os.Executable()
		if err != nil {
			return r.render.failure(cmd, configFailure(err))
		}
		unit, err := userUnit(exe, r.store.Path, target.Name, r.bindIP, opts)
		if err != nil {
			return r.render.failure(cmd, configFailure(err))
		}
		if r.render.mode == outputHuman {
			if _, err = fmt.Fprint(r.render.out, unit); err != nil {
				return 1
			}
		}
		return r.render.success(cmd, map[string]string{"unit": unit})
	}
	err = target.Run(ctx, r.store, r.gateway, opts.method, time.Duration(opts.interval)*time.Second, func(event keepalive.Event) {
		switch event.State {
		case "starting":
			fmt.Fprintln(r.render.err, "保活已启动，正在检查网关。")
		case "online":
			fmt.Fprintln(r.render.err, "目标账号在线。")
		case "reconnected":
			fmt.Fprintln(r.render.err, "已重新登录并验证目标账号。")
		case "backoff":
			fmt.Fprintf(r.render.err, "网络暂不可用，%d 秒后重试。\n", int(event.RetryAfter/time.Second))
		case "stopped":
			fmt.Fprintln(r.render.err, "保活已停止，未执行注销。")
		}
	})
	reason := ""
	switch {
	case errors.Is(err, keepalive.ErrBusy):
		reason = "busy"
		fmt.Fprintln(r.render.err, "其他进程正在保活。默认路由与所有指定出口互斥，请先关闭冲突规则或停止任务，再重新启动保活。")
	case errors.Is(err, keepalive.ErrLockUnavailable):
		reason = "unavailable"
		fmt.Fprintln(r.render.err, "无法取得保活锁，请检查本机配置目录权限与文件系统锁支持后重新启动。")
	case ipgw.CodeOf(err) == ipgw.CodeConfig:
		fmt.Fprintln(r.render.err, "请检查目标配置、出口和托管凭据，然后重新启动保活。")
	}
	return r.render.failureWithDetails(cmd, err, wireErrorDetails{LockReason: reason})
}

func userUnit(exe, path, profile, bind string, opts keepaliveOptions) (string, error) {
	cfg, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	args := []string{exe, "keepalive", "run", "--profile", profile, "--config", cfg, "--method", string(opts.method), "--interval", strconv.Itoa(opts.interval)}
	if bind != "" {
		args = append(args, "--bind-ip", bind)
	}
	// systemd parses ExecStart itself, including specifiers and variables.
	esc := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%", "$", "$$")
	for i, arg := range args {
		if strings.IndexFunc(arg, unicode.IsControl) >= 0 {
			return "", errors.New("unsupported control character in unit argument")
		}
		args[i] = `"` + esc.Replace(arg) + `"`
	}
	return fmt.Sprintf(`[Unit]
Description=IPGW-Meta foreground keepalive

[Service]
Type=simple
ExecStart=%s
Restart=no
SuccessExitStatus=130

[Install]
WantedBy=default.target
`, strings.Join(args, " ")), nil
}
