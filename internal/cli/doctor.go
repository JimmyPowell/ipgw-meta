package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"

	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
	"github.com/UnbalancedCat/ipgw-meta/internal/transport"
)

var probeAdvice = map[string]string{
	"dns":           "DNS 解析失败，请检查当前网络的 DNS 配置",
	"tcp":           "TCP 连接失败，请检查网卡绑定、路由和网关端口",
	"tls":           "TLS 握手失败，请检查系统时间与证书信任",
	"http":          "HTTP 响应异常，请检查网关服务和网络策略",
	"gateway_parse": "网关响应无法解析，请核对客户端版本与协议兼容性",
	"unknown":       "无法定位失败阶段，请先检查本机配置与网络",
}

func (r commandRuntime) runDoctor(ctx context.Context, args []string) int {
	const command = "doctor"
	probe := false
	for _, arg := range args {
		switch arg {
		case "--probe":
			if probe {
				return r.render.failure(command, invalidArgument(fmt.Errorf("--probe was specified more than once")))
			}
			probe = true
		default:
			return r.render.failure(command, invalidArgument(fmt.Errorf("unknown doctor argument")))
		}
	}
	if err := ctx.Err(); err != nil {
		return r.render.failure(command, err)
	}

	report := wireDoctorReport{
		Version:    r.version,
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
		ConfigPath: r.paths.ConfigFile,
		Probed:     probe,
		Checks:     make([]wireDoctorCheck, 0, 5),
	}

	var firstFailErr error
	recordFail := func(err error) {
		if firstFailErr == nil {
			firstFailErr = err
		}
	}

	// 1. Version & runtime.
	report.Checks = append(report.Checks, wireDoctorCheck{
		ID:      "version",
		Status:  "pass",
		Summary: fmt.Sprintf("IPGW-Meta %s (%s/%s, %s)", r.version, runtime.GOOS, runtime.GOARCH, runtime.Version()),
	})

	// 2. Configuration & pending migration journal check (offline, secret-free).
	var (
		cfg       config.Config
		cfgFound  bool
		cfgLoaded bool
	)
	if r.paths.MigrationJournal != "" {
		if _, statErr := os.Lstat(r.paths.MigrationJournal); statErr == nil {
			report.Checks = append(report.Checks, wireDoctorCheck{
				ID:      "config",
				Status:  "fail",
				Summary: "pending migration journal exists; recover migration before modifying profiles",
			})
			recordFail(configFailure(fmt.Errorf("pending migration journal exists")))
		} else if !errors.Is(statErr, os.ErrNotExist) {
			report.Checks = append(report.Checks, wireDoctorCheck{
				ID:      "config",
				Status:  "fail",
				Summary: "unable to inspect migration journal",
			})
			recordFail(configFailure(statErr))
		}
	}
	if firstFailErr == nil {
		loaded, found, loadErr := r.store.Load()
		if loadErr != nil {
			report.Checks = append(report.Checks, wireDoctorCheck{
				ID:      "config",
				Status:  "fail",
				Summary: "configuration file is unreadable or invalid",
			})
			recordFail(configFailure(loadErr))
		} else if !found {
			report.Checks = append(report.Checks, wireDoctorCheck{
				ID:      "config",
				Status:  "warn",
				Summary: "no configuration file found yet; run 'ipgw-meta profile add' to create a profile",
			})
			cfg = loaded
			cfgLoaded = true
		} else {
			report.Checks = append(report.Checks, wireDoctorCheck{
				ID:      "config",
				Status:  "pass",
				Summary: "configuration file is readable and valid",
			})
			cfg = loaded
			cfgFound = true
			cfgLoaded = true
		}
	}

	// 3. Profiles & credential provider static readiness (never reads secrets).
	var selectedProfile config.Profile
	hasSelectedProfile := false
	if cfgLoaded {
		if len(cfg.Profiles) == 0 {
			status := "warn"
			if !cfgFound {
				status = "warn"
			}
			report.Checks = append(report.Checks, wireDoctorCheck{
				ID:      "profiles",
				Status:  status,
				Summary: "no profiles configured",
			})
		} else {
			names := make([]string, 0, len(cfg.Profiles))
			for name := range cfg.Profiles {
				names = append(names, name)
			}
			sort.Strings(names)

			providerCounts := map[config.CredentialProvider]int{}
			issueCount := 0
			for _, name := range names {
				p := cfg.Profiles[name]
				providerCounts[p.Credential.Provider]++
				// Environment lookups return the secret itself. Only inspect
				// reference syntax (validated on Load) and file metadata here.
				if p.Credential.Provider == config.ProviderFile {
					if err := config.InspectCredentialFile(p.Credential, r.providerOptions.BaseDir); err != nil {
						issueCount++
					}
				}
			}

			parts := make([]string, 0, 4)
			for _, prov := range []config.CredentialProvider{config.ProviderKeyring, config.ProviderEnv, config.ProviderFile, config.ProviderPrompt} {
				if c := providerCounts[prov]; c > 0 {
					parts = append(parts, fmt.Sprintf("%s=%d", prov, c))
				}
			}
			summary := fmt.Sprintf("%d profile(s) configured (%s)", len(cfg.Profiles), strings.Join(parts, ", "))
			if cfg.DefaultProfile != "" {
				summary += "; default configured"
			}
			if providerCounts[config.ProviderEnv] > 0 {
				summary += "; env values not checked"
			}
			checkStatus := "pass"
			if issueCount > 0 {
				checkStatus = "warn"
				summary += fmt.Sprintf("; %d profile(s) have unreadable credential files", issueCount)
			}
			if r.profile != "" {
				if prof, _, err := cfg.Profile(r.profile); err != nil {
					checkStatus = "fail"
					summary = "requested profile does not exist"
					recordFail(configFailure(err))
				} else {
					selectedProfile = prof
					hasSelectedProfile = true
				}
			} else if cfg.DefaultProfile != "" {
				if prof, _, err := cfg.Profile(cfg.DefaultProfile); err == nil {
					selectedProfile = prof
					hasSelectedProfile = true
				}
			}
			report.Checks = append(report.Checks, wireDoctorCheck{
				ID:      "profiles",
				Status:  checkStatus,
				Summary: summary,
			})
		}
	}

	// 4. Local usable IPv4 interfaces & bind-ip check (offline).
	ifaces, ifaceErr := r.gateway.ListInterfaces(ctx)
	if ifaceErr != nil {
		if ctx.Err() != nil {
			return r.render.failure(command, ctx.Err())
		}
		report.Checks = append(report.Checks, wireDoctorCheck{
			ID:      "network",
			Status:  "fail",
			Summary: "failed to enumerate local IPv4 interfaces",
		})
		recordFail(ifaceErr)
	} else {
		ipSet := make(map[string]struct{}, len(ifaces))
		for _, iface := range ifaces {
			if iface.IP.IsValid() && iface.IP.Is4() {
				ipSet[iface.IP.String()] = struct{}{}
			}
		}
		effectiveBind := strings.TrimSpace(r.bindIP)
		if effectiveBind == "" && hasSelectedProfile {
			effectiveBind = strings.TrimSpace(selectedProfile.Network.BindIP)
		}
		switch {
		case len(ipSet) == 0:
			report.Checks = append(report.Checks, wireDoctorCheck{
				ID:      "network",
				Status:  "warn",
				Summary: "no active non-loopback IPv4 interfaces detected",
			})
		case effectiveBind != "":
			if _, ok := ipSet[effectiveBind]; ok {
				report.Checks = append(report.Checks, wireDoctorCheck{
					ID:      "network",
					Status:  "pass",
					Summary: fmt.Sprintf("%d active IPv4 interface(s); bound IPv4 is present", len(ipSet)),
				})
			} else {
				report.Checks = append(report.Checks, wireDoctorCheck{
					ID:      "network",
					Status:  "warn",
					Summary: fmt.Sprintf("%d active IPv4 interface(s); configured bind IPv4 is not currently active", len(ipSet)),
				})
			}
		default:
			report.Checks = append(report.Checks, wireDoctorCheck{
				ID:      "network",
				Status:  "pass",
				Summary: fmt.Sprintf("%d active IPv4 interface(s) available", len(ipSet)),
			})
		}
	}

	// 5. Optional anonymous gateway status probe (--probe).
	if probe {
		probeCtx, trace := transport.WithProbe(ctx)
		status, probeErr := r.gateway.Status(probeCtx, app.RequestOptions{Profile: r.profile, BindIP: r.bindIP})
		if probeErr != nil {
			if ctx.Err() != nil {
				return r.render.failure(command, ctx.Err())
			}
			code, _, details := wireErrorOf(probeErr)
			stage, fake := trace.Failure()
			if details.ProtocolPart == "gateway_status" {
				stage, fake = "gateway_parse", false
			}
			summary := fmt.Sprintf("%s (%s)", probeAdvice[stage], code)
			if fake {
				summary += "。疑似 Fake-IP，请核对分流与 DNS 规则"
			}
			report.Checks = append(report.Checks, wireDoctorCheck{
				ID:           "gateway",
				Status:       "fail",
				FailureStage: stage, SuspectedFakeIP: fake, Summary: summary,
			})
			recordFail(probeErr)
		} else {
			report.Checks = append(report.Checks, wireDoctorCheck{
				ID:      "gateway",
				Status:  "pass",
				Summary: fmt.Sprintf("gateway reachable (network=%s, session=%s)", status.Network, status.Session),
			})
		}
	}

	if r.render.mode == outputHuman {
		p := r.palette()
		rows := make([][]string, 0, len(report.Checks))
		for _, chk := range report.Checks {
			st := chk.Status
			switch chk.Status {
			case "pass":
				st = p.green("PASS")
			case "warn":
				st = p.yellow("WARN")
			case "fail":
				st = p.red("FAIL")
			}
			rows = append(rows, []string{st, chk.ID, chk.Summary})
		}
		r.printBanner()
		renderTable(r.render.out, p, []string{"STATUS", "CHECK", "SUMMARY"}, rows, nil)
	}

	if firstFailErr != nil {
		return r.render.failureWithDetails(command, firstFailErr, wireErrorDetails{Doctor: &report})
	}
	return r.render.success(command, report)
}
