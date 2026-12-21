# 官网开发、演示与发布检查

官网位于 `site/`，目标域名为 `https://ipgw-meta.unbalancedcat.cn`。站点使用 Astro、Starlight、React 和 Pagefind，生成静态中文页面。面向用户的任务指南放在 [site/src/content/docs](../../site/src/content/docs/)，协议、配置和命令契约以[仓库文档](../README.md)为准。初版设计和任务分工保留在 [website-dev 首版记录](https://github.com/UnbalancedCat/ipgw-meta/blob/9bde3e7c1f5ab8e95041ba536723164c81a4fdcf/docs/operations/website.md)。

## 本机预览

在仓库根目录使用与工作流一致的 Node.js 24。官网使用 Astro 7，要求 Node.js 22.23.4 或更高版本。首次使用或锁文件变化后安装两套依赖。

```sh
npm --prefix web ci
npm --prefix site ci
npm --prefix web run typecheck
npm --prefix site run typecheck
npm --prefix site run build
npm --prefix site run preview -- --host 127.0.0.1
```

打开预览命令打印的本机地址。完整构建会先生成 `site/public/app-demo/`，再把官网、演示与搜索索引写入 `site/dist/`。两个目录均不提交。生产和预览的自定义域名由 Cloudflare Pages 管理，部署包中不放 `CNAME` 文件。

[官网地址](../../internal/webui/website.txt)只写一行，包含 HTTPS 和末尾的 `/`。Go 桌面端、WebUI、演示与 Astro 在构建时共用该地址。应用打开官网时无需请求 GitHub。上游仓库 CI 比较 GitHub About 中的 Website 和此文件，预览页的 canonical 与分享地址也指向正式站。

日常调整首页和文档可用 `npm --prefix site run dev`。首次启动前以及每次修改 `web/` 后运行 `npm --prefix site run build:demo`。站内搜索需要完整构建后预览。

### 官网依赖维护

官网构建时由 Sharp 读取仓库内的图片。新增图片需先审查来源，生产和预览均只上传静态产物。桌面端、独立 WebUI 和 Docker 使用单独的 `web/` 锁文件。

SVGO 4.1.0 及其依赖 css-select 6 仍声明使用 css-what 7。[官网依赖配置](../../site/package.json)仅在该 SVGO 子树中临时指定 css-what 8.1.0。每次构建前，[SVG 兼容性测试](../../site/scripts/svg-compat.test.mjs)都会检查选择器能否把样式应用到正确的图形。上游支持修复版后，移除覆盖并重新生成锁文件，用 `npm --prefix site ls css-what --all` 核对两条路径，再执行官网构建与浏览器回归。

## 全站导航、搜索与阅读

[页面布局](../../site/src/components/Frame.astro)直接使用 Starlight 的文档目录和章节数据。首页与文档共用[顶栏](../../site/src/components/landing/Header.astro)和[页脚](../../site/src/components/SiteFooter.astro)。页脚位于阅读栏和上下篇链接之后。宽屏在品牌区右侧按「产品、文档、项目、相关站点」排列四组导航。「相关站点」内的 BHKBlog 和 PureEditor 纵向排列，带外链箭头，在新标签页打开。宽度不超过 940px 时，品牌区独占一行，下方四组导航分两行两列。

首页在页脚上方单独展示[大号 Logo 和字标](../../site/src/components/landing/HomeEnding.astro)。[原版 IPGW 图标](https://github.com/neucn/ipgw/blob/master/.doc/logo.png)的轮廓和白色中心由 SVG 绘制，保留[原作许可](../../site/public/licenses/ipgw-logo.txt)。向下滚动时从左到右依次显示新版图标、首屏粒子配色和同一基线上的「-Meta」。字标露出 65% 时自动显出完整名称，初始宽度约为最终宽度的 88%。继续下滚到字标底边距视口下沿 80 像素时放大到全宽。向上滚动时保留已经达到的大小，直到字标有一半移出视口下沿才自动收起。可见比例在 50% 和 65% 之间时保持上次状态。关闭动效或浏览器不支持所需特性时直接显示完整的彩色标志。文档在宽屏展示两侧目录，中等宽度将章节移入阅读栏，手机将文档目录也移入阅读栏。新增文档时更新 `site/astro.config.mjs` 的 sidebar，并检查导航、旧章节地址和搜索直达。固定栏总高度由 `--ipgw-sticky-height` 控制。

按 Ctrl/⌘+K 或点搜索胶囊进入[全站面板](../../site/src/components/search/Palette.tsx)。在 [catalog.ts](../../site/src/components/search/catalog.ts) 维护常用入口、意图匹配和章节推荐。Pagefind 在构建时索引正文，浏览器按需加载本站索引。输入「热力图」应优先显示指南，「打开热力图」优先打开演示。命中 FAQ 时先展开回答，再短暂标示匹配位置。查找本文从阅读栏、右栏或命令面板单独进入，保留浏览器自带的 Ctrl/⌘+F。

顶栏在搜索按钮之前注册点击监听。保留这段内联脚本的 `data-cfasync="false"`，让 [Cloudflare Rocket Loader 跳过该脚本](https://developers.cloudflare.com/speed/optimization/content/rocket-loader/ignore-javascripts/)。搜索模块就绪前点击会暂存一次打开请求，按 Esc、Tab 或点别处可取消。模块发出 `ipgw:palette-ready` 后移除临时监听。上线时在首页和指南页分别用慢速网络首次访问，确认只点一次即可聚焦搜索框，取消后不会迟到弹出。除本地预览外，还要检查正式域名返回的 HTML，确认该段脚本仍可直接执行。

输入 `> 安装` 可逐级选择产品、系统和架构。方向键切换选项，Enter 确认，Esc 逐级返回。命令面板与首页共用[平台、版本和安装命令](../../site/src/components/landing/installation.ts)。核对「独立 WebUI → Linux ARM64」时比对两处的命令及安装包地址。复制命令、下载安装包都需要访客主动选择，官网不会执行安装脚本。

[文章增强](../../site/src/components/reading/Article.astro)负责独立查找、截图放大、常见问题和更新日志。对照折叠问题的旧链接、长代码复制、窄屏横向滚动和浏览器后退来验收。测试时分别启用正常动效和减少动态效果，检查正文切换时顶栏与目录位置，以及首页功能区首次进入和再次返回时的表现。

### 文档与仓库截图

[文档截图脚本](../../web/demo-e2e/capture-documents.mjs)从本地构建的离线演示采集九组双倍分辨率截图。预览启动后，在仓库根目录运行 `node web/demo-e2e/capture-documents.mjs 4392`，端口按预览地址调整。脚本固定虚构会话的时间和历史日期，在同一场景切换主题，校验后写入 `site/public/screenshots/`。重新构建后核对正文与放大图是否随站点主题切换，确认快控面板大小、原图缩放与阅读位置稳定。

同步仓库画廊时加上 `--repository`，另采手机首页、展开日期选择器的结算账单和关于页。将 13 张图写入按 UI 标签区分的目录后，核对[本地说明](../reference/webui.md#界面一览)和根 README 中的图片引用与版本。首页功能图用 `node web/demo-e2e/capture-features.mjs 4392` 单独采集。

联合发版时，若正式手册仍使用上一版，请用候选源码的临时副本复拍。在副本中将 `web/src/demo/releases.ts` 和 `site/src/download-versions.json` 对齐到候选版本，运行 `npm --prefix web run build:demo`，用仅监听 `127.0.0.1` 的静态服务器预览 `site/public/`，再按上面的命令采集。软件 PR 只取回 `docs/assets/screenshots/<UI 标签>/` 下的图片。核对发行包和镜像后，在官网 PR 中同步站内截图。

## 从文档体验客户端

文档中的体验链接保留 `href="/#demo"` 并设置 `data-demo-scene`。可用场景为 `desktop`、`cli`、`mobile`、`tray`、`heatmap`、`devices`、`reconnect`。顶栏、搜索面板与正文共用 `ipgw:demo` 事件。[文档演示](../../site/src/components/simulator/DocumentDemo.astro)首次打开时才加载，关闭时在同一篇文章内暂停保活、模拟扫码，保留终端输出和原文查找位置。重开时按剩余时间继续。刷新或换篇会结束临时终端会话。首页退出全屏后窗口仍在，保活继续运行。

首页多网卡区域只按规则列表实际高度占位。打开编辑器时，透明 iframe 扩展到顶栏下的可见区域，列表仍在原处，模糊限制在卡片内。验收需记录打开和取消前后的卡片高度、后续区块位置及网页滚动位置，并核对矮屏能滚至提交按钮。

## 同步发行版手册

[版本快照](../../site/src/contracts.json)只收录已发布版本的命令、选项、退出码、公开签名、结构字段、接口、事件和来源标识。安装与排障指南由官网编写，可单独修订。保持[页首原文](../../site/src/components/Sources.astro)和[提取脚本](../../site/scripts/contracts.mjs)的来源映射一致。保留历史升级说明和当时的标签。

1. 获取目标发行标签，核对下载清单、演示版本和对应产品的首条日志。CLI 与 SDK 使用 CLI 标签，桌面端和 WebUI 使用 UI 标签，镜像版本去掉 UI 前缀。未发布的软件改动仅在仓库文档中维护。
2. 在包含发布标签的检出目录运行 `npm --prefix site run contracts:update`，审阅差异。检查 CLI 参数、公开方法、JSON 成败示例、HTTP 请求和响应、SSE 事件名及作用域。自动检查不能替代对参数必填条件、授权范围和变更语义的核对。
3. 运行 `npm --prefix site run contracts:verify`，再做类型检查和构建。CI 用实际标签重建快照。主线来源差异只提示待同步，快照与目标版本不一致会阻止发布。CLI 若有更新但手册尚未对齐，也须先同步再发布。
4. 构建会检查三条日志、命令覆盖、接口目录、示例结构、站内页面和锚点，另行核对[迁移入口](../../site/scripts/reading-links.mjs)。部署前运行 `npm --prefix web run test:demo`。复查两种主题、窄屏首击、复制原文、搜索直达、旧版书签和四类下载目标。

## 官网周版本

[官网日志](../../site/src/content/docs/changelog/site.md)的最新三级标题是页脚和概览的唯一版本来源。按北京时间上线日期计算 ISO 周年后两位和两位周次，周一换周，同周从 a 递增，例如 `26w52a`。标题后空一行写 `YYYY-MM-DD`，再空一行列出变化。首次上线前按实际日期复核候选编号，不为早期记录补号。

同批功能、修复、样式和实质性文档变更共用一条。仅刷新下载清单、重试、重新部署及开发预览不占编号。官网无需 Git 标签或 GitHub Release。产品日志分别维护 [UI](../../site/src/content/docs/changelog/ui.md) 和 [CLI](../../site/src/content/docs/changelog/cli.md)，旧版单页链接由[更新概览](../../site/src/components/ReleaseOverview.astro)保留跳转。

## 更新发布版本

联合发版分两次合入主线。第一次提交软件、发行说明、仓库文档和 README 配图，保留官网上次公开的版本、手册与下载清单。两枚签名标签、发行包及镜像[验收通过](release.md#双版本发布顺序)后，第二次提交官网内容和[按标签提取的手册](#同步发行版手册)。两次都要通过 PR 检查。

演示会载入客户端的内置更新说明。生产构建会将[内置说明对应的版本](../../internal/webui/version.go)与 UI 下载目标比对。若源码已切换版本，演示和下载清单仍指向旧版，即使软件 PR 已合并，正式站也会等待两者一致后再更新。

1. 首页从[下载清单](../../site/src/download-versions.json)读取 CLI、GUI / WebUI 和 Docker 三个版本。生产构建使用[同步脚本](../../site/scripts/sync-downloads.mjs)的 `--production` 模式。CLI 目标须与手册版本一致。若已发现新版 CLI 而手册仍为上一版，整站保留原部署，等待官网 PR。UI 以演示代码的 `uiVersion` 为目标，须与更新日志首个 UI 标题一致，Docker 标签取掉 `ui-v` 前缀。首次上线或切换 UI 时，核对 GitHub 公开安装包、脚本、文件大小、上传状态、摘要与同版 `SHA256SUMS`，以及 Docker Hub 的 Linux amd64 和 arm64 镜像。UI 和 Docker 两条发布工作流必须在同一标签对应的提交上成功。任一条件未满足时整站暂缓更新，避免新演示、文章或搜索结果提前上线。首次部署也须验证 CLI。浏览器无需访问版本 API。
2. [下载与安装](../../site/src/components/landing/Installer.tsx)中的在线命令将脚本和安装目标锁在显示的版本上，同时提供手动下载、校验和离线安装入口。Docker 命令只拉取镜像。首屏的下载入口按系统注明架构，不能可靠识别处理器时由用户在下载区选择。调整发布格式时同步核对各平台的文件名、架构和安装参数，运行 `node --test site/scripts/sync-downloads.test.mjs`。
3. [演示版本](../../web/src/demo/releases.ts)单独记录实现过的 UI、内置核心和命令行版本。发布新版本时，核对命令和界面变化，同步[快速开始](../../site/src/content/docs/getting-started/)、[使用指南](../../site/src/content/docs/guides/)、[常见问题](../../site/src/content/docs/faq.md)及[更新日志](../../site/src/content/docs/changelog.mdx)。指南里的版本示例固定，浅色截图使用 `<名称>.png`，配套深色图使用 `<名称>-dark.png`。保留 [原图归档](../assets/screenshots/)。演示状态格式不兼容时递增 `storeKey`。

## 交互演示边界

首页封面、[在线体验](../../site/src/components/simulator/SimulatorShowcase.tsx)和[下载与安装](../../site/src/components/landing/Installer.tsx)各自至少占满顶栏下方一屏，内容超高时可继续自由滚动。顶部导航和首屏的「在线体验」及向下箭头都滚动到演示区。窗口在进入视口时随滚动展开。开启「减少动态效果」或浏览器不支持滚动时间线时直接显示最终布局。

宽屏并排显示命令行、桌面和移动 WebUI。桌面居前，手机和终端底边分别提高约 4% 和 9%。中等宽度默认展示桌面，可在三个视图间切换。高度足够时，桌面按[默认窗口](../../desktop/main.go)的 1040 × 700 比例独占第一排，第二排手机高于终端，终端垂直居中。窄屏默认显示移动 WebUI，可切到桌面或命令行。切换视图保留状态，点击窗口保持原有大小和层级，选中状态由工具栏按钮标识。桌面标题栏四个原生窗口按钮在演示中禁用。快控面板、重置与全屏入口在演示工具栏右侧。搜索「托盘」也能找到快控面板。

手机全屏体验按实际视口铺开移动 WebUI，隐藏模型、模拟安全区和手势条。适用于宽度不超过 639 CSS 像素的窗口，以及宽度不超过 1023、高度不超过 639 CSS 像素的粗指针设备。横竖屏切换和退出时复用同一个 iframe。支持 Fullscreen API 时可点「沉浸全屏」隐藏工具栏，右上角保留退出按钮。浏览器拒绝请求时继续使用无边框布局。

手机全屏期间，官网在最外层视口启用 `viewport-fit=cover`，退出后恢复原视口。沉浸模式下，滚动内容和顶栏模糊背景延伸到屏幕顶边。标题、退出按钮和内容起始位置共用官网计算的顶部安全距离。竖屏取浏览器上报的当前值、最大值和一枚退出按钮的高度三者中的最大值，避免上报距离只到摄像头中线时遮住文字。安全区变化时自动更新。真机验收时请核对屏幕开孔与文字的位置，系统截图可能不显示物理遮挡。

首页能完整容纳在线体验时，从上方或下方用鼠标或触控板滚入，演示区会自动对齐顶栏下沿。[滚轮处理](../../site/src/components/simulator/demoWheel.ts)让同一次手势的余量留在网页，反向滚动可中断对齐。到位后，下一次滚动由指针所在的桌面、命令行或移动 WebUI 处理。到达边界或终端没有历史输出时页面保持原位，移出窗口即可滚动官网。若窗口太矮，网页可直接滚过演示区，点击全屏后可在窗口内滚动。触屏直接划过时滚动网页，轻点后在窗口内滑动，点外部或「退出交互」释放。全屏直接操作。手机外框参考 [iPhone 16 Pro Max 机身比例](https://support.apple.com/zh-cn/121032)，440 CSS 像素宽的 WebUI 铺满屏幕。时钟、摄像头、信号与手势条均为装饰。模拟安全区和放大的底部导航仅由[官网演示样式](../../web/src/demo/preview.css)控制。

命令行使用 xterm.js，切换主题或视图保留已有输出、历史和输入草稿。输入 `help` 查看命令。普通命令和拼写错误在编辑时可见，敏感参数及超出预设的账号信息以圆点显示。解析失败的输入会从提示行清除，不写入历史。[解析器](../../site/src/components/simulator/cliParser.ts)只经 MessageChannel 发送校验后的选项。[模拟器](../../web/src/demo/cli.ts)复用同一份虚构网卡、账单、配置和设备数据。配置迁移、导入导出、更新和系统服务限于虚拟文件或预览。点「保活演示」按 15 秒间隔检查示例网卡，用「模拟断线」观察下一轮重连，按 Ctrl+C 停止。重置演示会恢复样本并清空历史。

终端启动时随机选取 `pixel`、`shade` 或 `ascii` 彩色标志，再执行 `ipgw-meta status`。更新 CLI 版本或标志后，从仓库根目录运行 `go run ./site/scripts/refresh-cli-banner.go`，将各终端宽度下的彩色输出同步到 `cliBanner.generated.json`。站点构建直接读取该文件，无需 Go。

核对切换视图和重置后的命令历史时，先让终端屏幕进入浏览器视口。只看到「命令行」按钮时，xterm.js 可能仍在视口外，暂停刷新屏幕和无障碍文本。[演示回归](../../web/demo-e2e/site.spec.mjs)在每次进入命令行时检查 `.xterm-screen` 可见，再按 ↑ 并校验回显。切回原会话应找回上一条命令，重置后应找回启动时执行的 `ipgw-meta status`。

窗口大小改变、切回命令行或重开文档演示时，[模拟终端](../../site/src/components/simulator/XtermCli.tsx)按实际列数选择布局。标志可在名称与版本、字标、图文并排三种布局间切换，风格保持原样。跨过布局阈值时，用已提交的显示文本及标志重绘，保留输入和光标，不重发命令。清屏后旧标志不会随缩放恢复。

[首屏画布](../../site/src/components/landing/Signal.astro)通过[粒子绘制脚本](../../site/src/components/landing/signal.ts)在浏览器本地采样 `site/public/logo.png`。彩色外缘、白色中心和背景粒子在同一张画布中持续流动。指针停留时，附近的粒子会持续响应。离开首屏、隐藏标签页或打开全屏模拟器时暂停。系统开启「减少动态效果」后，粒子与下方的图标波浪静止。标题保持为可选择的 HTML 文字。[预制粒子图](../../site/src/pages/signal-poster.webp.ts)在构建时生成，和实时画布共用采样规则。浏览器优先显示静帧，后台线程准备好数据并画出首帧后，用约 600 毫秒淡入实时画布。

[下载区两侧的粒子流](../../site/src/components/landing/InstallStream.astro)放在安装选项与命令框背后。每侧画布至少宽 28rem，超出区域的部分裁掉。窄屏上两侧可在背景交叠，向正文方向渐淡，命令框保持实色。调整窗口大小时保留当前位置，粒子按每秒 3 至 9 个 CSS 像素横移。鼠标悬停时粒子绕开指针，移开后回到原有轨迹。触屏滑动不触发悬停，离屏暂停。

[动画开关](../../site/src/components/landing/MotionToggle.astro)位于桌面顶栏主题按钮旁和手机菜单内。默认跟随系统。手动关闭后浏览器用 `ipgw-motion-off` 记住选择，刷新与跨页时仅展示预制粒子图，停止下载装饰动画并直接完成滚动对齐。重新开启会清除偏好。系统已开启减少动态效果时，开关显示系统状态。开关不改变模拟器的运行状态。

画布按浏览器报告的设备像素比绘制，总像素预算为 3840 × 2160。超过预算时等比缩小绘制尺寸。检查清晰度时，在 100% 缩放下对照半屏和 2560 × 1440 全屏，确认画布内部分辨率与实际显示像素一致。高分屏还需检查 CSS 尺寸与设备像素比的乘积。

品牌名和主标题共用同一字号。默认字号下，宽度达到 1024px 时，首屏副标题为 24px，非官方说明、两个操作按钮和「所有平台与安装方式」统一为 16px。中等宽度下这几处文字均为 16px。手机竖屏（宽度不超过 715px）和横屏（宽度小于 1024px 且高度不超过 560px）统一为 14px。单列时，图标、品牌名、标题、说明和操作区均沿首屏中线对齐。首屏底部只有粒子逐渐淡出，向下箭头和第二屏的「在线体验」保持清晰。

首页默认隐藏[动效对比面板](../../site/src/components/landing/MotionPreview.astro)。在首页的浏览器开发者工具控制台使用 [`ipgwMotion`](../../site/src/components/landing/motionSettings.ts)。面板关闭时也能查询或调整参数。

| 控制台命令 | 效果 |
| --- | --- |
| `ipgwMotion.debug()` | 切换面板，返回当前是否开启 |
| `ipgwMotion.debug(true)` | 打开并展开面板 |
| `ipgwMotion.debug(false)` | 完全关闭面板并释放固定指针，保留本次调整 |
| `ipgwMotion.get()` | 查看四个参数的当前值 |
| `ipgwMotion.get('follow')` | 单独查询平流跟随程度 |
| `ipgwMotion.set({ follow: 80 })` | 只调整跟随程度，立即生效 |
| `ipgwMotion.set({ speed: 25, sway: 55, follow: 60, radius: 350 })` | 一次调整四个参数 |
| `ipgwMotion.reset()` | 恢复默认参数并释放固定指针 |

参数使用整数。前三项范围为 0 至 100，半径范围为 0 至 350。字段名或数值有误时整次修改都不生效。滑块和控制台共享当前页面的设置，切换主题或缩放窗口会保留调整。调整不会写入地址或本地存储，刷新后恢复初始值。旧版带 `?motion=wind` 的链接仍可读入四个初始值，面板与固定指针默认关闭。

- 「平流速度」控制所有粒子从左向右移动的速度，默认 25%。设为 0% 可单独观察悬停。
- 「悬停起伏」默认 55%。平流开启时，指针附近的起伏会随背景粒子向右传递。关闭平流后，粒子仍会在原地轻微起伏。起伏设为 0% 时保留鼠标靠近时的推开效果和移开后的回弹。
- 「平流跟随」控制悬停起伏随平流向右移动的程度，默认 60%。0% 时单独起伏，25% 对应此前的轻微跟随，100% 最强。拖动时可在图标中央实时预览。平流速度和悬停起伏都大于 0% 时才有跟随效果。
- 「影响半径」在 0 至 350 像素之间调整悬停范围，默认 350 像素。拖动时，图标中央会临时显示指针和范围圈。设为 0 会关闭指针影响，平流照常运行。
- 「固定指针」将悬停位置锁在图标中央（`pin=1`），方便拖动滑块时对照效果。

[首页导航](../../site/src/components/landing/Header.astro)的「产品」菜单提供各客户端的安装文档和模拟器入口，「使用指南」菜单链接到具体操作。桌面端可悬停或点击展开，也可以在按钮上按 ↓ 进入菜单。窄屏下先打开菜单，再展开分组。按 Esc 先收起当前分组，再关闭窄屏菜单。调整文档标题时同步核对菜单里的章节链接。

首屏和下方三处功能介绍共用一个模拟器。[图标波浪](../../site/src/components/landing/FeatureWave.astro)仅作装饰，不接收点击或键盘焦点。站内 `#demo` 链接默认滚动到演示区。带 `data-scene` 属性的功能入口会打开对应的全屏场景。`overview`、`cli`、`account`、`sessions`、`reconnect`、`tray` 依次对应首页、命令行、上网明细热力图、在线设备、自动重连和快控面板。可用右上角的关闭按钮或底栏的「退出全屏」返回页面。按 Esc 先收起快控面板，再退出全屏并将键盘焦点交还入口。

下方[热力图、多网卡、快控面板](../../web/src/demo/Features.tsx)均为实时组件。它们与桌面和移动 WebUI 使用同源 iframe，共享当前标签页的虚构会话并通过 BroadcastChannel 同步。日期格保持 14 × 14 CSS 像素。窄屏可在图上按住 Shift 滚动滚轮或用触控板横向浏览。选择日期或统计周期只更新局部图表，点击「查看明细」才将选择带入完整账单。多网卡区域复用客户端的自动重连规则页和编辑弹窗。有线和 WLAN 默认分别绑定 `campus` 和 `lab-nas`，换绑、开关重连或操作快控面板即时同步。官网演示的两条预置规则可编辑、暂停和检查，仅自建规则可删除。刷新时会补回旧会话中缺失的预置规则，若已有启用的规则占用该出口，补回的规则默认关闭。切换主题时检查三个组件及全屏演示。

在 360 × 460 的触屏视口复核重连规则编辑器时，先拖动面板，停稳后再抬手。快速甩动后的第一次轻触可能只停止惯性滚动。核对面板内容确实滚动、外层页面位置不变。轻触一次「取消」后，面板应关闭，焦点回到「添加规则」，再滑动时页面应能正常滚动。

- [独立入口](../../web/src/demo/main.tsx) 复用正式前端的 `useApplication`、`AppShell` 和 `CompactWindow`。正式应用保留自己的 [App.tsx](../../web/src/App.tsx)，不导入演示入口。
- [模拟服务](../../web/src/demo/mockServer.ts) 在渲染前接管 fetch 和 EventSource。只允许模拟接口，未知请求在本地失败。示例登录使用预设账号，二维码只含演示标记。短信、个人凭据、真实文件导入和系统窗口操作都不连接真实服务。
- [历史演示](../../web/src/demo/history.ts) 按校园日期在当前窗口生成样本。教学周周五到周日的模拟用量通常更高，寒暑假保留连续空白日。热力图、趋势、明细和示例 CSV 取自同一组记录。ZIP、跨窗口持久保存及真正的定时拉取需要安装客户端。
- 所有模拟数据、截图和检查记录遵守 [AGENTS.md](../../AGENTS.md) 的脱敏要求。演示可验证网页交互，不能用于判断校园网登录结果。

## 回归与部署

完成官网构建后，运行 `npm --prefix web test` 和 `npm --prefix web run test:demo`。后者使用 Playwright，在回环地址启动独立预览，拒绝外部请求和抵达服务器的业务 API 请求。可使用已安装的 Chromium，或在 Windows PowerShell 中选择本机 Edge。

```powershell
$env:IPGW_TEST_BROWSER = 'msedge'
npm.cmd --prefix web run test:demo
```

检查深浅色、桌面与窄屏、热力图与账单、设备和重连、终端和快控面板联动、重置与全屏、下载切换、中文搜索。浏览器模拟尺寸与实体手机验证分开记录。修改演示后另行构建正式前端，检查正式资源不含 `ipgw-demo:` 或模拟数据。工作流修改后运行 `actionlint .github/workflows/deploy-site.yml`。

### 移动导航回归

运行 [Playwright 导航测试](../../web/demo-e2e/navigation.spec.mjs)，在首页 `/#install` 和 `/getting-started/cli/` 展开菜单。320、390、400、427 和 960 px 下，`#home-links` 的 `scrollWidth` 应等于 `clientWidth`。「更新日志」和「常见问题」上下排列、左边缘对齐，分别跳转到 `/changelog/` 和 `/faq/`。切到 961 px 后恢复桌面横排。实体手机另行检查左右滑动和折叠组操作。

### main 正式环境

[Deploy site](../../.github/workflows/deploy-site.yml) 对官网相关 PR 执行下载选择测试、正式前端构建与演示隔离检查、官网构建及 Chromium 演示回归。PR 不进入生产环境。`main` 的官网相关推送、同仓库发版工作流成功后、每天 UTC 03:23 及手动触发都重新读取最新主线。手动触发可重建相同内容，仍须满足发布条件。

只更新网站内容时，保持[演示版本](../../web/src/demo/releases.ts)和下载清单与公开安装包一致。核对生产清单的源码标记、本次页面变更和下载链接。仓库中的新功能待对应版本发布后再写入面向用户的操作步骤。工作流可能因等待版本对齐而正常结束并跳过部署，实际切换须检查部署任务和正式站返回的 `download-versions.json`。

1. 在 Cloudflare Pages 建立独立的 Direct Upload 项目 `ipgw-meta-production`，生产分支为 `main`。GitHub Environment `cloudflare-pages-production` 仅允许 `main` 分支，设置账户变量 `CLOUDFLARE_ACCOUNT_ID` 和仅限目标账户的 Pages 编辑密钥 `CLOUDFLARE_API_TOKEN`。密钥只提供给上传步骤。
2. 构建从 `https://ipgw-meta-production.pages.dev/download-versions.json` 恢复上次下载清单与源码标记。空项目可能返回 404 或 522，上传前必须经 Cloudflare 确认没有任何部署才能首次发布。已有部署时，核对生产部署独立地址下的清单摘要。若清单丢失、损坏或构建期间被替换，停止发布并检查部署记录。
3. 先验收项目的 `pages.dev` 地址。核实域名无冲突，再在 Pages 绑定 `ipgw-meta.unbalancedcat.cn`，核对该主机的 DNS 别名指向 `ipgw-meta-production.pages.dev`，等待证书生效。通过 API 绑定域名时还需单独配置 DNS。保留项目原地址供后续读取清单。
4. 复查 HTTPS、首页和分享标题、静态资源、404、下载清单、安装命令、演示、搜索与深浅色。搜索 TUN、Fake-IP、Clash 或 Mihomo，回车应直达并展开代理超时排障答案。分别记录桌面浏览器、手机模拟视口与真实设备的结果。
5. 发生异常时先保留运行日志、提交号和部署记录。已有正常生产版本时可在 Pages 回滚到该版本，并在修复主线前暂停生产工作流，避免定时任务再次上线问题版本。预览部署不能作为生产回滚目标。首次上线前保留原 DNS 记录，首次发布的构建产物在 Actions 中保留 14 天。

### website-dev 预览环境

[Website preview](../../.github/workflows/preview-site.yml) 在 `website-dev` 上的官网、前端或预览工作流发生变动时运行。构建使用分支内的下载版本清单，上传时排除正式域名的 `CNAME`，为预览添加 `X-Robots-Tag: noindex, nofollow`。预览链接默认可公开访问，禁止索引不能代替访问控制。

- Cloudflare Pages 使用独立的 Direct Upload 项目 `ipgw-meta-preview`，生产分支设为 `main`。此工作流只向 `website-dev` 上传预览。将 `ipgw-meta-dev.unbalancedcat.cn` 绑定到该项目，用已代理的 CNAME 指向分支别名 `website-dev.ipgw-meta-preview.pages.dev`。预览站保留正式站的 canonical 和分享地址。
- GitHub Environment `cloudflare-pages-preview` 仅允许 `website-dev` 分支部署。环境变量 `CLOUDFLARE_ACCOUNT_ID` 指定目标账户，环境密钥 `CLOUDFLARE_API_TOKEN` 仅需该账户的 Cloudflare Pages 编辑权限。只有上传步骤使用它。更新凭据后可在 Actions 重跑失败的上传任务。
- 验收时从预览域名根路径进入，检查首页、下载、文档搜索、404 和演示。Pages 会重定向带 `.html` 的地址，须确认 `/app-demo/demo.html?view=mobile` 最终保留视图参数，并能与桌面窗口同步。预览不写入正式站的下载清单。

### 旧域名兼容

保留旧主机的 DNS 代理、Pages 绑定和 HTTPS 证书。`ui-v0.2.1-beta` 的桌面端和 WebUI 都内置了旧站地址。变更前先验证两个新主机的证书、站点版本和环境隔离。Cloudflare 的跳转规则只匹配下表中的旧主机，目标固定使用 HTTPS，保留路径和查询参数。

| 原主机 | 目标主机 |
| --- | --- |
| `ipgw.unbalancedcat.cn` | `ipgw-meta.unbalancedcat.cn` |
| `ipgw-dev.unbalancedcat.cn` | `ipgw-meta-dev.unbalancedcat.cn` |

先用临时跳转检查首页、指南深链、演示参数与下载清单，确认没有循环、跨环境跳转或路径丢失后改为永久跳转。验收预览响应的 `X-Robots-Tag`，并检查正式站的 canonical、分享链接、站点地图、README 和 GitHub About。回滚时先确认旧站仍提供内容，再停用对应跳转。已缓存的永久跳转仍可能生效，需保持新域名可用。
