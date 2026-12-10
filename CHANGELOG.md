# Changelog

## 0.1.14

- Save and switch between multiple models for one OpenAI-compatible translation endpoint.
- Switch between original and translated views without resending, view bilingual Markdown by block, and track or cancel translation.
- Copy or export the result without overwriting the original. The connection test sends only a fixed sample.

## 0.1.13

- Added a Translation button beside the document tabs for Markdown and plain text. The menu bar entry remains available.
- Plain-text files still open in edit mode. Finish editing before translating; CatView only sends the document after confirmation.

## 0.1.12

- Fixed workspace recovery after restarting CatView. Open folders, document tabs, and the selected document are remembered while you work.
- When there is no usable saved workspace, CatView opens the most recent folder that is still available. Unsaved document content is not stored in the session.

## 0.1.11

- Migrated the native interface to MyGo 1.0 beta 10. The file tree, tabs, editor, previews, and translation controls remain in CatView.
- Added optional idle installation of verified stable updates (off by default). The updater checks for unsaved work, validates the replacement, and retains the previous app for recovery if the new app fails its startup check.
- The arm64 build declares macOS 13 or later, matching the executable's minimum OS.

## 0.1.10

- 阅读区自动检测当前文件的外部修改并刷新，兼容替换保存；未保存内容不会被覆盖。
- 文本及代码文件默认可编辑，保存后保持编辑。
- Markdown、HTML 保留预览，顶部铅笔图标或 ⌘E 进入编辑，勾号结束编辑；⌘S 保存。

## 0.1.9

- Markdown 代码块可独立选择跟随阅读主题、浅色或深色。
- 在「设置 → 阅读 → 代码块主题」中切换，支持白色阅读区搭配深色代码块。
- 同步调整代码背景、文字及语法高亮，保存选择并支持跨窗口同步；行内代码保持阅读主题。

## 0.1.8

- 恢复原来的平面标签样式，移除选中标签边框与额外滚动槽。
- 新打开或切换的标签自动滚入可视区域，仍可手动横向滚动。
- 已实机验证标签切换、关闭当前及其他标签、右键菜单与滚动条拖动。

## 0.1.7

- 正常退出后恢复阅读窗口、文件夹、标签顺序、当前标签及侧栏状态。
- Dock 右键新增最近打开，同步系统最近文档；文件夹在新窗口打开。
- 修正标签栏裁切布局，当前标签使用中性细边框，标签不再挤压。
- 滚动条使用细圆角、低对比明暗配色，放在独立底部区域，避免遮挡标题。

构建与静态检查通过，窗口重启恢复、Dock 点击及标签滚动尚未完成实机验收。未保存文本仍由原有保存提示处理，不提供崩溃恢复或窗口位置恢复。macOS 12+ Apple Silicon；临时签名，尚未 Apple 公证。

## 0.1.6

- 阅读字体和代码字体可独立选择，使用本机字体列表，保存并同步到其他窗口。
- 接入 Markdown 正文/代码块、代码预览、HTML 和 EPUB；保留系统默认选项。
- EPUB 字号上限同步为 48，方便投屏阅读。
- 去掉色样选中外圈，以内部勾号标记当前颜色。
- 隐藏标签栏横向滚动条及其点击区域，避免遮挡文件名和关闭按钮；保留横向滚动。

构建与静态检查通过；字体切换、字体回退和标签滚动交互尚未完成实机验收。macOS 12+ Apple Silicon；临时签名，尚未 Apple 公证。

## 0.1.5

- 移除模拟液态玻璃效果，恢复简洁控件和系统侧栏；保留隐藏设置标题、配色修正及字号快捷键。
- 声明支持接收文件夹，拖到 Dock 图标后在新窗口打开；多个文件夹分别开窗，保留原窗口和标签。
- 保留已有文件类型关联，不更改系统默认文件管理器。

构建和打包声明已检查，Finder 到 Dock 的实际拖放尚未实机验收。macOS 12+ Apple Silicon；临时签名，尚未 Apple 公证。

## 0.1.4

- 设置隐藏可见窗口标题与标题栏横线，保留窗口控制和拖动区域。
- 侧栏恢复系统 sidebar 材质；展开/收起、打开文件夹按钮加入玻璃质感与按压反馈。
- 设置切页、分段选择、下拉框和主要操作按钮使用 MyGo 玻璃渲染，并非 AppKit 原生玻璃按钮；复选框与滑块保留原有控件。
- 修正强调色色样与实际选中态、链接的色系不一致，调整选中文字对比度。

按钮尺寸、居中与间距已做代码检查；本版玻璃控件外观及点击尚未完成实机验收。macOS 12+ Apple Silicon；临时签名，尚未 Apple 公证。

## 0.1.3

- macOS 主题侧栏接入系统 Liquid Glass，旧系统回退到系统材质；阅读区保持不透明。
- 强调色改为圆形色样与选中圈，顶部栏使用中性色，移除侧栏顶部实色覆盖。
- 投屏阅读字号范围扩大为 12–48，⌘+ / ⌘− 调整，⌘0 恢复默认 15；图片仍保留缩放及适应窗口行为。
- 修复字号变化未同步 HTML 阅读区，设置与保存范围同步更新。

已实机检查色样、深浅模式和偏好恢复。字号快捷键的实际按键及编辑/搜索焦点交互、旧 macOS 材质回退尚未实机验收。macOS 12+ Apple Silicon；临时签名，尚未 Apple 公证。

## 0.1.2

- 注册常用文件类型，让 Finder 的「打开方式」可以识别 CatView。
- 支持外部打开 Markdown、文本代码、PDF/EPUB、图片、表格和已接入的文档、音视频等文件。
- 保持只读预览，不自动更改系统默认应用；第三方应用自定义菜单由其自身控制。

macOS 12+ Apple Silicon；临时签名，尚未 Apple 公证。已核对应用包的文件关联声明，Finder 菜单显示仍待实机验收。

## 0.1.1

- 修复正式版仍识别自身为 Alpha 5、重复提示更新的问题；运行时版本与打包配置统一。
- 新增独立多窗口（⌘N），可同时打开不同文件夹。
- 最近打开支持文件与文件夹，新增本地打开历史及清空操作。
- 标签右键支持关闭其他、左侧、右侧、全部标签，保留未保存提示。
- 安装包提供独立 SHA-256 文件，修复脚本安装校验文件缺失。

macOS 12+ Apple Silicon；临时签名，尚未 Apple 公证。构建及签名检查通过；标签批量关闭取消和历史重启持久化尚未完成 GUI 验收。

## 0.1.0

- 新增 CSV/TSV 原生表格、JSON/XML 格式化阅读。
- 图片增加缩放、静态 SVG、HEIC/AVIF/图标、GIF 动画、多页 TIFF 与 CBZ 翻页。
- 接入 macOS 原生音视频播放，打开不自动播放，离开标签停止。
- 新增只读 EML 邮件与 ICS 日历预览，不访问账户或导入事件。
- ZIP/TAR 系列与系统 7z/RAR 目录浏览，不解压；增加 Quick Look 文档入口。
- 异步加载、资源限制、可见错误与重试入口。

部分专业图片、音频编码、RAR 变体及 Quick Look 文档依赖系统能力，未逐项实测；MOBI/AZW、DRM、MKV/AVI/WebM 与 TAR.XZ 尚未接入。

首个正式版本。macOS 12+ Apple Silicon；临时签名，尚未 Apple 公证。Alpha 5 可自动发现并下载，点击安装并重启后升级。Alpha 4 及更早版本请手动安装 ZIP。

## 0.1.0-alpha.5

- 后台检查和下载更新，通过签名验证后提示「安装并重启」。
- 设置新增自动检查、自动下载开关，安装前保护未保存的编辑。
- 优先使用 GitHub Release 订阅检查版本，减少 API 限流；下载完成后可离线安装。
- Mermaid 采用 Codex 风格的蓝色明暗配色、圆角节点和细线，随阅读区宽度适配。
- 初始页增加淡色猫图标、打开文件/文件夹入口和对齐的快捷键提示。

Alpha 4 及更早版本需要手动安装此版一次。仍为 Apple Silicon Alpha，尚未经过 Apple 公证。
