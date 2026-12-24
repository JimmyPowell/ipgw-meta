package cli

import (
	"fmt"
	"io"
	"strings"
)

type helpEntry struct {
	Left  string
	Right string
}

func isHelpFlag(arg string) bool {
	return arg == "-h" || arg == "--help"
}

func containsHelpFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			break
		}
		if isHelpFlag(arg) {
			return true
		}
	}
	return false
}

func renderHelpSection(w io.Writer, p palette, title string, entries []helpEntry) {
	_, _ = fmt.Fprintf(w, "\n%s\n", p.bold(title))
	maxLeft := 0
	for _, e := range entries {
		if lw := displayWidth(e.Left); lw > maxLeft {
			maxLeft = lw
		}
	}
	for _, e := range entries {
		left := padRight(e.Left, maxLeft)
		if p.enabled {
			left = p.cyan(left)
		}
		if e.Right == "" {
			_, _ = fmt.Fprintf(w, "  %s\n", strings.TrimRight(left, " "))
		} else {
			_, _ = fmt.Fprintf(w, "  %s  %s\n", left, e.Right)
		}
	}
}

func (r commandRuntime) palette() palette {
	return newPalette(r.isTTY, r.render.mode)
}

func printLauncherCommands(w io.Writer, p palette) {
	renderHelpSection(w, p, "Launcher (ipgw 分发器):", []helpEntry{
		{Left: "ipgw mode [show]", Right: "查看当前模式及其来源"},
		{Left: "ipgw mode set <meta|legacy>", Right: "设置默认模式，写入 launcher.yaml"},
		{Left: "ipgw help mode", Right: "查看模式优先级和用法"},
	})
}

func (r commandRuntime) printMetaCommandHelp(topic string) {
	w := r.render.out
	p := r.palette()

	switch strings.ToLower(strings.TrimSpace(topic)) {
	case "status":
		_, _ = fmt.Fprintf(w, "%s\n  ipgw-meta [global flags] status\n", p.bold("Usage:"))
		_, _ = fmt.Fprintln(w, "\n查询当前校园网网关在线状态（只读，不修改会话）。")
		renderHelpSection(w, p, "Examples:", []helpEntry{
			{Left: "ipgw-meta status", Right: "查询当前在线状态"},
			{Left: "ipgw-meta --json status", Right: "以单 envelope JSON 输出状态"},
			{Left: "ipgw-meta --bind-ip 10.0.0.10 status", Right: "指定出站 IPv4 查询状态"},
		})
		return

	case "login":
		_, _ = fmt.Fprintf(w, "%s\n  ipgw-meta [global flags] login [flags]\n", p.bold("Usage:"))
		_, _ = fmt.Fprintln(w, "\n通过 HTTPS 登录校园网网关，并严格校验最终在线账号匹配目标学号。")
		printCredentialHelp(w)
		renderHelpSection(w, p, "Flags:", []helpEntry{
			{Left: "-m, --method <password|qr|sms|key>", Right: "认证方式：password（默认）、qr（终端扫码）、sms（短信验证码）、key（官方 ipgw-key）"},
			{Left: "--qr-provider <neu|wechat>", Right: "扫码渠道：neu（智慧东大 App，默认）或 wechat（企业微信/微信）"},
			{Left: "--qr-image", Right: "（仅 -m qr）额外导出临时私有 PNG 二维码并在结束/取消后自动删除"},
			{Left: "-s, --switch", Right: "若当前已有其他账号在线，先注销并复核离线后再切换登录"},
			{Left: "-h, --help", Right: "显示本帮助信息"},
		})
		renderHelpSection(w, p, "Examples:", []helpEntry{
			{Left: "ipgw-meta login", Right: "使用默认 profile 的密码登录"},
			{Left: "ipgw-meta --profile campus login -m qr --qr-provider neu", Right: "使用智慧东大 App 终端扫码登录"},
			{Left: "ipgw-meta --profile campus login -m qr --qr-provider neu --qr-image", Right: "扫码并导出自动清理的临时 PNG"},
			{Left: "ipgw-meta --profile campus-key login -m key", Right: "使用官方 Gateway Key 无头登录"},
			{Left: "ipgw-meta --profile backup login -s", Right: "显式注销异账号并切换登录"},
		})
		return

	case "logout":
		_, _ = fmt.Fprintf(w, "%s\n  ipgw-meta [global flags] logout [-a|--all] [-y|--yes]\n", p.bold("Usage:"))
		_, _ = fmt.Fprintln(w, "\n通过 HTTPS 注销当前校园网网关会话并复核离线；使用 --all 时按本机可用 IPv4 逐项注销。")
		renderHelpSection(w, p, "Flags:", []helpEntry{
			{Left: "-a, --all", Right: "逐项注销本机全部可用 IPv4 网卡（账号名下其他设备请用 session kick -a）"},
			{Left: "-y, --yes", Right: "（仅 -a）跳过交互确认；非 TTY 或 --json 模式必填"},
			{Left: "-h, --help", Right: "显示本帮助信息"},
		})
		renderHelpSection(w, p, "Examples:", []helpEntry{
			{Left: "ipgw-meta logout", Right: "注销当前会话"},
			{Left: "ipgw-meta logout --all", Right: "交互确认后注销本机全部可用 IPv4 网卡"},
			{Left: "ipgw-meta --json logout --all --yes", Right: "无交互全网卡注销并以 JSON 输出逐项结果"},
		})
		return

	case "keepalive":
		fmt.Fprintf(w, "%s\n  ipgw-meta [global flags] keepalive <run|systemd> --method key|password [--interval SECONDS]\n", p.bold("Usage:"))
		renderHelpSection(w, p, "Subcommands:", []helpEntry{
			{Left: "run", Right: "前台保活，使用 env 或受限 file；遇到异账号退出，Ctrl-C 停止且不注销"},
			{Left: "systemd", Right: "仅在 Linux 打印用户服务模板，不安装或启动服务"},
		})
		renderHelpSection(w, p, "Flags:", []helpEntry{
			{Left: "-m, --method key|password", Right: "必填，须与所选 Profile 托管的凭据类型相符"},
			{Left: "--interval SECONDS", Right: "检测间隔 15–3600 秒，默认 60 秒"},
			{Left: "--profile NAME", Right: "省略时使用启动时的默认 Profile"},
			{Left: "--bind-ip IPv4", Right: "覆盖 Profile 的出口绑定"},
		})
		return
	case "doctor":
		_, _ = fmt.Fprintf(w, "%s\n  ipgw-meta [global flags] doctor [--probe]\n", p.bold("Usage:"))
		_, _ = fmt.Fprintln(w, "\n输出脱敏诊断报告（默认纯离线只读，不读取明文凭据；仅显式 --probe 时发起匿名网关状态探测）。")
		renderHelpSection(w, p, "Flags:", []helpEntry{
			{Left: "--probe", Right: "一次匿名网关探测，定位 DNS、TCP、TLS、HTTP 或网关解析失败"},
			{Left: "-h, --help", Right: "显示本帮助信息"},
		})
		renderHelpSection(w, p, "Examples:", []helpEntry{
			{Left: "ipgw-meta doctor", Right: "运行本地离线脱敏诊断"},
			{Left: "ipgw-meta doctor --probe", Right: "本地诊断并探测网关连通性"},
			{Left: "ipgw-meta --json doctor --probe", Right: "以单 envelope JSON 输出诊断报告"},
		})
		return

	case "session":
		_, _ = fmt.Fprintf(w, "%s\n  ipgw-meta [global flags] session <list|kick> [flags]\n", p.bold("Usage:"))
		_, _ = fmt.Fprintln(w, "\n管理 :8800 自助服务在线设备会话（不支持 --method key）。")
		renderHelpSection(w, p, "Subcommands:", []helpEntry{
			{Left: "list", Right: "列出当前账号全部在线设备（SID、IP、上线时间、套餐阶段）"},
			{Left: "kick <id>... | -a|--all", Right: "按 SID 精确下线指定设备，或批量下线全部在线设备"},
		})
		renderHelpSection(w, p, "Flags:", []helpEntry{
			{Left: "-m, --method <password|qr|sms>", Right: "自助服务认证方式（默认 password）"},
			{Left: "--qr-provider <neu|wechat>", Right: "（仅 -m qr）扫码渠道：neu（智慧东大 App）或 wechat（企业微信/微信）"},
			{Left: "--qr-image", Right: "（仅 -m qr）额外导出临时私有 PNG 二维码并在结束后自动删除"},
			{Left: "-a, --all", Right: "（仅 kick）下线全部在线设备；非 TTY / JSON 需配合 -y"},
			{Left: "-y, --yes", Right: "（仅 kick -a）跳过交互确认"},
			{Left: "-h, --help", Right: "显示本帮助信息"},
		})
		renderHelpSection(w, p, "Examples:", []helpEntry{
			{Left: "ipgw-meta session list", Right: "查看在线设备列表"},
			{Left: "ipgw-meta session kick 295912807", Right: "下线指定 SID 的设备"},
			{Left: "ipgw-meta session kick -a -y", Right: "无交互批量下线全部设备"},
		})
		return

	case "account":
		_, _ = fmt.Fprintf(w, "%s\n  ipgw-meta [global flags] account [summary|usage|bills|recharges] [flags]\n", p.bold("Usage:"))
		_, _ = fmt.Fprintln(w, "\n查询 :8800 自助服务套餐概览与分页只读历史（默认执行 summary）。")
		renderHelpSection(w, p, "Subcommands:", []helpEntry{
			{Left: "summary", Right: "账户套餐概览、已用流量/时长、余额与在线数（默认）"},
			{Left: "usage", Right: "上网明细分页记录"},
			{Left: "bills", Right: "月度结算账单分页记录"},
			{Left: "recharges", Right: "缴费/充值只读分页记录（不含在线支付）"},
		})
		renderHelpSection(w, p, "Flags:", []helpEntry{
			{Left: "--page <N>", Right: "分页页码，从 1 开始（默认 1）"},
			{Left: "-m, --method <password|qr|sms>", Right: "自助服务认证方式（默认 password）"},
			{Left: "--qr-provider <neu|wechat>", Right: "（仅 -m qr）扫码渠道：neu（智慧东大 App）或 wechat（企业微信/微信）"},
			{Left: "--qr-image", Right: "（仅 -m qr）额外导出临时私有 PNG 二维码并在结束后自动删除"},
			{Left: "-h, --help", Right: "显示本帮助信息"},
		})
		renderHelpSection(w, p, "Examples:", []helpEntry{
			{Left: "ipgw-meta account", Right: "查看套餐与余额概览"},
			{Left: "ipgw-meta account usage --page 1", Right: "查看第 1 页上网明细"},
			{Left: "ipgw-meta account bills --page 2", Right: "查看第 2 页结算账单"},
		})
		return

	case "network":
		_, _ = fmt.Fprintf(w, "%s\n  ipgw-meta [global flags] network <list|scan> [flags]\n", p.bold("Usage:"))
		_, _ = fmt.Fprintln(w, "\n本地网络接口枚举与校园网网关连通性扫描。")
		renderHelpSection(w, p, "Subcommands:", []helpEntry{
			{Left: "list", Right: "纯本地枚举 UP 非 loopback IPv4 接口（不发网络请求）"},
			{Left: "scan [--scope all|bound]", Right: "探测接口在线状态；bound 需同时提供 --bind-ip"},
		})
		renderHelpSection(w, p, "Examples:", []helpEntry{
			{Left: "ipgw-meta network list", Right: "列出可用本地网卡"},
			{Left: "ipgw-meta network scan", Right: "扫描所有接口网关状态"},
			{Left: "ipgw-meta --bind-ip 10.0.0.10 network scan --scope bound", Right: "仅扫描指定绑定 IP"},
		})
		return

	case "profile":
		_, _ = fmt.Fprintf(w, "%s\n  ipgw-meta [global flags] profile <list|show|add|edit|default|remove|migrate|export|import> [flags]\n", p.bold("Usage:"))
		_, _ = fmt.Fprintln(w, "\n管理多账号 profile 与安全凭据引用（YAML 永不保存明文密码或 Key）。")
		printCredentialHelp(w)
		renderHelpSection(w, p, "Subcommands:", []helpEntry{
			{Left: "list", Right: "列出所有已保存的 profile 及默认项"},
			{Left: "show [NAME]", Right: "查看指定（或默认）profile 详情"},
			{Left: "add NAME [flags]", Right: "新增 profile（桌面默认使用系统 keyring 记住凭据）"},
			{Left: "edit NAME [flags]", Right: "原地修改已保存 profile（支持 --clear-bind-ip / --clear-qr-provider / --rotate-credential）"},
			{Left: "default NAME", Right: "将已保存的 profile 设为默认账号"},
			{Left: "remove NAME", Right: "删除 profile 记录（不自动删除外部凭据存储）"},
			{Left: "migrate [-y|--yes] ...", Right: "事务化迁移旧版 neucn/ipgw JSON 或早期 YAML 配置"},
			{Left: "export FILE (--profile NAME | --all)", Right: "导出私有 JSON，不含凭据或本机绑定，不覆盖已有文件"},
			{Left: "import FILE [--skip-existing] [--yes]", Right: "默认预览，--yes 提交，按账号重复指定 --credential NAME=env:VAR|file:ABS|prompt"},
		})
		renderHelpSection(w, p, "Examples:", []helpEntry{
			{Left: "ipgw-meta profile add campus --username 20260001 --default", Right: "用系统 keyring 记住账号并设为默认"},
			{Left: "ipgw-meta profile edit campus --clear-bind-ip --switch logout-current", Right: "清除出口绑定并修改切换策略"},
			{Left: "ipgw-meta profile edit campus --rotate-credential", Right: "在 TTY 中安全轮换 keyring 凭据"},
			{Left: "ipgw-meta profile default backup", Right: "切换默认账号为 backup"},
			{Left: "ipgw-meta profile migrate", Right: "交互式预览并迁移旧版配置"},
			{Left: "ipgw-meta profile export profiles.json --profile campus", Right: "导出单个账号配置"},
			{Left: "ipgw-meta profile export --all -- -backup.json", Right: "选项可放在文件前后，-- 后仅接一个文件名"},
			{Left: "ipgw-meta profile import --credential campus=prompt profiles.json --yes", Right: "导入并在登录时交互输入凭据"},
		})
		return

	case "logo":
		_, _ = fmt.Fprintf(w, "%s\n  ipgw-meta [global flags] logo [--style pixel|shade|ascii|all]\n", p.bold("Usage:"))
		_, _ = fmt.Fprintln(w, "\n输出彩色终端 Logo 字符画（纯本地只读，不触碰网络与凭据；默认随机选择一种风格，非 TTY 或 NO_COLOR 自动降级为纯文本）。")
		renderHelpSection(w, p, "Flags:", []helpEntry{
			{Left: "-s, --style <pixel|shade|ascii|all>", Right: "渲染风格：pixel（高清半块 + ANSI Shadow）、shade（几何密度 + 浮雕大字）、ascii（纯 ASCII + Slant 斜体）或 all（全部展示）；省略时随机"},
			{Left: "-h, --help", Right: "显示本帮助信息"},
		})
		return

	case "update":
		_, _ = fmt.Fprintf(w, "%s\n  ipgw-meta [global flags] update [flags]\n", p.bold("Usage:"))
		_, _ = fmt.Fprintln(w, "\n通过 HTTPS 从 GitHub Releases 检查并安全原子更新三入口（SHA-256 与 manifest 校验，失败自动回滚）。")
		renderHelpSection(w, p, "Flags:", []helpEntry{
			{Left: "--check", Right: "仅检查是否有新版本，不下载、不修改本地文件"},
			{Left: "-y, --yes", Right: "仅跳过交互确认，不会获取额外权限（非 TTY 或 --json 必填）"},
			{Left: "-h, --help", Right: "显示本帮助信息"},
		})
		renderHelpSection(w, p, "Examples:", []helpEntry{
			{Left: "ipgw-meta update --check", Right: "检查最新版本"},
			{Left: "ipgw-meta update", Right: "交互确认并原子更新"},
			{Left: "ipgw-meta update -y --json", Right: "无人值守更新并以 JSON 输出结果"},
		})
		_, _ = fmt.Fprintln(w, "\n下载前会检查安装目录和命令入口目录的写入权限。系统级安装请由管理员用 sudo 运行同一入口，以保留原路径。")
		return
	}

	// Top-level ipgw-meta help
	if topic == "" {
		r.printBanner()
	}
	_, _ = fmt.Fprintf(w, "%s\n  ipgw-meta [global flags] <command> [command flags]\n", p.bold("Usage:"))
	_, _ = fmt.Fprintln(w, "\n东北大学校园网现代 CLI 客户端（无参数默认只读查询 status）。")

	renderHelpSection(w, p, "Gateway Commands (网关认证):", []helpEntry{
		{Left: "status", Right: "查询当前在线状态（无参数默认行为）"},
		{Left: "login [-m password|qr|sms|key] [-s]", Right: "登录校园网网关（支持密码、终端扫码、短信、官方 Key）"},
		{Left: "logout [-a|--all] [-y|--yes]", Right: "注销当前网关会话，或逐项注销本机全部可用 IPv4 网卡"},
		{Left: "keepalive <run|systemd>", Right: "前台保活或生成 Linux 用户服务模板"},
	})
	renderHelpSection(w, p, "Dashboard Commands (:8800 自助服务):", []helpEntry{
		{Left: "session <list|kick>", Right: "查看在线设备列表、按 SID 或 -a 批量下线"},
		{Left: "account [summary|usage|bills|recharges]", Right: "查询套餐余额与分页上网明细/账单/缴费记录"},
	})
	renderHelpSection(w, p, "Network & Profile Commands (网络与多账号):", []helpEntry{
		{Left: "network <list|scan>", Right: "枚举本地网卡或逐接口探测网关状态"},
		{Left: "profile <list|show|add|edit|default|remove|migrate|export|import>", Right: "管理账号、迁移旧配置与跨机导入导出"},
		{Left: "doctor [--probe]", Right: "输出脱敏诊断报告（可选 --probe 探测网关连通性）"},
		{Left: "logo [--style pixel|shade|ascii|all]", Right: "输出彩色终端 Logo 字符画（默认随机风格）"},
		{Left: "update [--check] [-y]", Right: "检查或原子更新至最新正式版（SHA-256 校验与失败回滚）"},
		{Left: "help [command]", Right: "查看全局或指定子命令帮助"},
	})
	printLauncherCommands(w, p)
	renderHelpSection(w, p, "Global Flags:", []helpEntry{
		{Left: "--profile <NAME>", Right: "选择已保存的 profile（省略时使用默认账号）"},
		{Left: "--bind-ip <IPv4>", Right: "覆盖本次请求的出站 IPv4 地址"},
		{Left: "--json / --output <human|json>", Right: "切换人类排版输出或单 envelope JSON 输出"},
		{Left: "--config <PATH>", Right: "覆盖配置文件路径"},
		{Left: "-V, --version", Right: "显示构建版本并退出"},
		{Left: "-h, --help", Right: "显示帮助信息（支持各子命令后接 -h/--help）"},
	})
	renderHelpSection(w, p, "Examples:", []helpEntry{
		{Left: "ipgw-meta profile add campus --username <学号> --default", Right: "首次记住账号"},
		{Left: "ipgw-meta login", Right: "一键登录默认账号"},
		{Left: "ipgw-meta login -m qr", Right: "终端扫码登录"},
		{Left: "ipgw-meta login -m key", Right: "官方 Gateway Key 无头登录"},
		{Left: "ipgw-meta login -h", Right: "查看 login 子命令详细帮助"},
	})
}

func (r commandRuntime) printLegacyCommandHelp(topic string) {
	w := r.render.out
	p := r.palette()

	switch strings.ToLower(strings.TrimSpace(topic)) {
	case "login":
		_, _ = fmt.Fprintf(w, "%s\n  ipgw-legacy [login] [-u USER] [-p PASS] [--switch]\n", p.bold("Usage:"))
		_, _ = fmt.Fprintln(w, "\n兼容旧版登录（无参数直接执行登录；底层全程走 HTTPS 与最终身份核对）。")
		renderHelpSection(w, p, "Flags:", []helpEntry{
			{Left: "-u, --username <USER>", Right: "指定登录学号"},
			{Left: "-p, --password <PASS>", Right: "1.x 兼容明文密码参数（存在 shell 历史泄露风险，建议迁至 profile）"},
			{Left: "-s, --switch", Right: "异账号在线时先注销并切换"},
			{Left: "-h, --help", Right: "显示本帮助信息"},
		})
		return
	case "info":
		_, _ = fmt.Fprintf(w, "%s\n  ipgw-legacy info [-u USER] [-p PASS] [flags]\n", p.bold("Usage:"))
		_, _ = fmt.Fprintln(w, "\n无参数时查询本地只读状态；带选项时在单次 :8800 会话中查询对应账务与设备信息。")
		renderHelpSection(w, p, "Flags:", []helpEntry{
			{Left: "-a, --all", Right: "查询套餐、在线设备及第 1 页明细/账单/缴费记录"},
			{Left: "-i, --package", Right: "查询套餐与余额概览"},
			{Left: "-d, --device", Right: "查询当前在线设备列表"},
			{Left: "-l, --log [N]", Right: "查询第 N 页上网明细（默认 1）"},
			{Left: "-b, --bill [N]", Right: "查询第 N 页结算账单（默认 1）"},
			{Left: "-r, --recharge [N]", Right: "查询第 N 页缴费记录（默认 1）"},
			{Left: "-h, --help", Right: "显示本帮助信息"},
		})
		return
	case "kick":
		_, _ = fmt.Fprintf(w, "%s\n  ipgw-legacy kick [-u USER] [-p PASS] [<id>...] [-a|--all] [-y|--yes]\n", p.bold("Usage:"))
		_, _ = fmt.Fprintln(w, "\n通过 :8800 自助服务下线指定 SID 或全部在线设备。")
		renderHelpSection(w, p, "Flags:", []helpEntry{
			{Left: "-a, --all", Right: "下线全部在线设备"},
			{Left: "-y, --yes", Right: "跳过交互确认"},
			{Left: "-h, --help", Right: "显示本帮助信息"},
		})
		return
	case "update":
		_, _ = fmt.Fprintf(w, "%s\n  ipgw-legacy update [--check] [-y|--yes]\n", p.bold("Usage:"))
		_, _ = fmt.Fprintln(w, "\n复用 ipgw-meta 安全自更新通道检查或原子更新三入口（SHA-256 校验与失败回滚）。-y 仅跳过确认，系统级安装仍需管理员权限。")
		return
	}

	_, _ = fmt.Fprintf(w, "%s\n  ipgw-legacy [global flags] [command] [flags]\n", p.bold("Usage:"))
	_, _ = fmt.Fprintln(w, "\n兼容旧版 neucn/ipgw 工作流的 1.x 入口（无参数直接执行登录；完整现代能力请使用 ipgw-meta）。")
	renderHelpSection(w, p, "Commands:", []helpEntry{
		{Left: "(no args) / login", Right: "执行兼容登录（支持 -u/-p/--switch）"},
		{Left: "logout", Right: "注销当前网关会话"},
		{Left: "status / test", Right: "查询当前在线状态"},
		{Left: "info [-a|-i|-d|-l|-b|-r]", Right: "查询本地状态或 :8800 套餐/设备/历史记录"},
		{Left: "kick [<id>...] [-a] [-y]", Right: "下线指定 SID 或全部在线设备"},
		{Left: "update [--check] [-y]", Right: "安全检查或原子更新版本"},
		{Left: "config", Right: "兼容配置子命令（建议使用 ipgw-meta profile）"},
		{Left: "help [command]", Right: "查看全局或子命令帮助"},
	})
	printLauncherCommands(w, p)
	renderHelpSection(w, p, "Global Flags:", []helpEntry{
		{Left: "--profile <NAME>", Right: "选择已保存的 profile"},
		{Left: "--bind-ip <IPv4>", Right: "指定出站 IPv4 地址"},
		{Left: "--json / --output <human|json>", Right: "输出格式"},
		{Left: "-V, --version", Right: "显示构建版本并退出"},
		{Left: "-h, --help", Right: "显示帮助信息"},
	})
}

func printCredentialHelp(w io.Writer) {
	_, _ = fmt.Fprintln(w, "统一身份认证密码（CAS）可用于网关和自助服务。忘记密码 https://pass.neu.edu.cn/tpass/pwd")
	_, _ = fmt.Fprintln(w, "IPGW Key（网关密钥）仅用于网关登录。获取密钥 https://ipgw.neu.edu.cn/ipgw-key/")
}
