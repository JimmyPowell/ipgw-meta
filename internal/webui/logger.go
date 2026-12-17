package webui

import (
	"fmt"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type LogLevel string

const (
	LogDebug LogLevel = "debug"
	LogInfo  LogLevel = "info"
	LogWarn  LogLevel = "warn"
	LogError LogLevel = "error"
)

func ParseLogLevel(raw string) (LogLevel, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return LogDebug, true
	case "info":
		return LogInfo, true
	case "warn", "warning":
		return LogWarn, true
	case "error":
		return LogError, true
	default:
		return LogInfo, false
	}
}

func logLevelRank(l LogLevel) int {
	switch l {
	case LogDebug:
		return 0
	case LogInfo:
		return 1
	case LogWarn:
		return 2
	case LogError:
		return 3
	default:
		return 1
	}
}

type LogEntry struct {
	ID        int64     `json:"id"`
	Timestamp time.Time `json:"timestamp"`
	Level     LogLevel  `json:"level"`
	Source    string    `json:"source"`
	Message   string    `json:"message"`
}

type LogSnapshot struct {
	Recording     bool       `json:"recording"`
	Level         LogLevel   `json:"level"`
	LogDir        string     `json:"log_dir"`
	LogFile       string     `json:"log_file"`
	FileSizeBytes int64      `json:"file_size_bytes"`
	Entries       []LogEntry `json:"entries"`
}

const (
	defaultLogRingSize   = 500
	defaultMaxLogBytes   = 5 * 1024 * 1024 // 5 MB per file
	defaultMaxLogBackups = 3               // up to 3 rotated files (.1, .2, .3)
	logFileName          = "ipgw-meta.log"
)

// LogManager maintains an in-memory ring buffer (always active) and an opt-in
// rotating file writer (disabled by default until manually enabled).
// All messages pass through sanitizeLogMessage to enforce SEC-SECRET-001.
type LogManager struct {
	broker     *EventBroker
	logDir     string
	maxBytes   int64
	maxBackups int

	mu        sync.Mutex
	level     LogLevel
	recording bool
	entries   []LogEntry
	seq       atomic.Int64
}

func NewLogManager(baseDir string, broker *EventBroker, initialLevel LogLevel) *LogManager {
	if _, ok := ParseLogLevel(string(initialLevel)); !ok {
		initialLevel = LogInfo
	}
	dir := ""
	if strings.TrimSpace(baseDir) != "" {
		dir = filepath.Join(baseDir, "logs")
	}
	return &LogManager{
		broker:     broker,
		logDir:     dir,
		maxBytes:   defaultMaxLogBytes,
		maxBackups: defaultMaxLogBackups,
		level:      initialLevel,
		recording:  false,
		entries:    make([]LogEntry, 0, defaultLogRingSize),
	}
}

func (m *LogManager) LogDir() string {
	return m.logDir
}

func (m *LogManager) LogFile() string {
	if m.logDir == "" {
		return ""
	}
	return filepath.Join(m.logDir, logFileName)
}

func (m *LogManager) SetLevel(level LogLevel) {
	m.mu.Lock()
	m.level = level
	m.mu.Unlock()
}

func (m *LogManager) Level() LogLevel {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.level
}

func ensureLogDirectory(dir string) error {
	if err := config.EnsurePrivateDirectory(filepath.Dir(dir)); err != nil {
		return err
	}
	// Older versions created logs as a child inheriting the private root.
	if st, err := os.Lstat(dir); err == nil && st.IsDir() && st.Mode()&os.ModeSymlink == 0 {
		return nil
	}
	return config.EnsurePrivateDirectory(dir)
}

func (m *LogManager) SetRecording(enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if enabled && m.logDir != "" {
		if err := ensureLogDirectory(m.logDir); err != nil {
			return fmt.Errorf("create log directory: %w", err)
		}
	}
	m.recording = enabled
	return nil
}

func (m *LogManager) Recording() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.recording
}

func (m *LogManager) Clear() {
	m.mu.Lock()
	m.entries = m.entries[:0]
	m.mu.Unlock()
}

func (m *LogManager) Log(level LogLevel, source, message string) {
	if m == nil {
		return
	}
	cleanMsg := sanitizeLogMessage(message)
	if cleanMsg == "" {
		return
	}
	src := strings.TrimSpace(source)
	if src == "" {
		src = "webui"
	}

	m.mu.Lock()
	if logLevelRank(level) < logLevelRank(m.level) {
		m.mu.Unlock()
		return
	}
	entry := LogEntry{
		ID:        m.seq.Add(1),
		Timestamp: time.Now().UTC(),
		Level:     level,
		Source:    src,
		Message:   cleanMsg,
	}
	if len(m.entries) >= defaultLogRingSize {
		copy(m.entries, m.entries[1:])
		m.entries[len(m.entries)-1] = entry
	} else {
		m.entries = append(m.entries, entry)
	}
	shouldWrite := m.recording && m.logDir != ""
	m.mu.Unlock()

	if shouldWrite {
		m.appendToFile(entry)
	}
	if m.broker != nil {
		m.broker.Publish("log", entry)
	}
}

func (m *LogManager) Logf(level LogLevel, source, format string, args ...any) {
	m.Log(level, source, fmt.Sprintf(format, args...))
}

func (m *LogManager) Snapshot() LogSnapshot {
	m.mu.Lock()
	entries := make([]LogEntry, len(m.entries))
	copy(entries, m.entries)
	rec := m.recording
	lvl := m.level
	dir := m.logDir
	m.mu.Unlock()

	filePath := ""
	var size int64
	if dir != "" {
		filePath = filepath.Join(dir, logFileName)
		if info, err := os.Stat(filePath); err == nil {
			size = info.Size()
		}
	}
	return LogSnapshot{
		Recording:     rec,
		Level:         lvl,
		LogDir:        dir,
		LogFile:       filePath,
		FileSizeBytes: size,
		Entries:       entries,
	}
}

// ExportText returns either the current on-disk log file (if present and non-empty)
// or the formatted in-memory ring buffer.
func (m *LogManager) ExportText() string {
	filePath := m.LogFile()
	if filePath != "" {
		if data, err := os.ReadFile(filePath); err == nil && len(data) > 0 {
			return string(data)
		}
	}
	snap := m.Snapshot()
	var b strings.Builder
	for _, e := range snap.Entries {
		b.WriteString(formatLogLine(e))
	}
	return b.String()
}

func formatLogLine(e LogEntry) string {
	return fmt.Sprintf("%s [%s] [%s] %s\n",
		e.Timestamp.Format(time.RFC3339),
		strings.ToUpper(string(e.Level)),
		e.Source,
		e.Message,
	)
}

func (m *LogManager) appendToFile(entry LogEntry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.recording || m.logDir == "" {
		return
	}
	if err := ensureLogDirectory(m.logDir); err != nil {
		return
	}
	line := formatLogLine(entry)
	target := filepath.Join(m.logDir, logFileName)

	if info, err := os.Stat(target); err == nil && info.Size()+int64(len(line)) > m.maxBytes {
		m.rotateLocked(target)
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	_, _ = f.WriteString(line)
	_ = f.Close()
}

func (m *LogManager) rotateLocked(basePath string) {
	if m.maxBackups <= 0 {
		_ = os.Remove(basePath)
		return
	}
	oldest := fmt.Sprintf("%s.%d", basePath, m.maxBackups)
	_ = os.Remove(oldest)
	for i := m.maxBackups - 1; i >= 1; i-- {
		src := fmt.Sprintf("%s.%d", basePath, i)
		dst := fmt.Sprintf("%s.%d", basePath, i+1)
		_ = os.Rename(src, dst)
	}
	_ = os.Rename(basePath, fmt.Sprintf("%s.1", basePath))
}

var (
	reURLQuery    = regexp.MustCompile(`(https?://[^\s?]+)\?[^\s"']+`)
	reSecretPairs = regexp.MustCompile(`(?i)\b(password|passwd|secret|token|ticket|tgt|lt|cookie|authorization|sms[_-]?code|captcha|phone)\s*([=:])\s*([^\s,;'"&]+)`)
)

// sanitizeLogMessage enforces SEC-SECRET-001 by stripping query strings from URLs
// and redacting key=value / key:value secret patterns.
func sanitizeLogMessage(msg string) string {
	s := strings.TrimSpace(msg)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = reURLQuery.ReplaceAllString(s, "$1?[redacted]")
	s = reSecretPairs.ReplaceAllString(s, "$1$2[redacted]")
	return s
}
