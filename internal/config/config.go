package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/ashishk1331/seline-agent/internal/logging"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
)

var allowlistPattern = regexp.MustCompile(
	`^(@[a-zA-Z][a-zA-Z0-9_]{4,31})(,@[a-zA-Z][a-zA-Z0-9_]{4,31})*$`,
)

const DefaultRouterWSURL = "wss://seline-server:9091/ws/agent"

type Config struct {
	AIGatewayURL             string
	AIGatewayToken           string
	TinyfishAPIKey           string
	TelegramBotToken         string
	TelegramAllowlist        string
	TelegramAllowlistCleaned []string

	MaxTokens               int
	MaxContextTokens        int
	Temperature             float64
	TinyfishSearchURL       string
	TinyfishFetchURL        string
	CompactionThreshold     float64
	CompactionRecentN       int
	MaxToolCalls            int
	MessageDebounceDelay    float64
	MessageDebounceJitter   float64
	MessageDebounceMaxDelay float64

	RouterWSURL      string
	RouterWSCertFile string
	RouterWSKeyFile  string
	RouterWSCAFile   string

	WorkspaceDir string
	DatabasePath string

	Date      string
	Time      string
	Platform  string
	GoVersion string
	Timezone  string
	Locale    string
}

func Load() (*Config, error) {
	c := &Config{}

	var err error
	if c.TinyfishAPIKey, err = required("TINYFISH_API_KEY", ""); err != nil {
		return nil, err
	}

	c.RouterWSURL = os.Getenv("ROUTER_WS_URL")
	c.RouterWSCertFile = os.Getenv("ROUTER_WS_CERT_FILE")
	c.RouterWSKeyFile = os.Getenv("ROUTER_WS_KEY_FILE")
	c.RouterWSCAFile = os.Getenv("ROUTER_WS_CA_FILE")

	if c.RouterWSURL == "" && os.Getenv("TELEGRAM_BOT_TOKEN") == "" {
		c.RouterWSURL = DefaultRouterWSURL
	}

	if c.RouterWSURL == "" {
		if c.TelegramBotToken, err = required("TELEGRAM_BOT_TOKEN", ""); err != nil {
			return nil, err
		}
		if c.TelegramAllowlist, err = required(
			"TELEGRAM_ALLOWLIST",
			"Add comma-separated Telegram usernames to allow access to Seline. Example: @john_doe,@jane_doe",
		); err != nil {
			return nil, err
		}
		if c.TelegramAllowlistCleaned, err = sanitizeAllowlist(c.TelegramAllowlist); err != nil {
			return nil, err
		}
	} else {
		c.TelegramAllowlist = os.Getenv("TELEGRAM_ALLOWLIST")
		c.TelegramBotToken = os.Getenv("TELEGRAM_BOT_TOKEN")
		if c.TelegramAllowlist != "" {
			if c.TelegramAllowlistCleaned, err = sanitizeAllowlist(c.TelegramAllowlist); err != nil {
				return nil, err
			}
		}
	}

	if c.AIGatewayURL, err = required("AI_GATEWAY_URL", ""); err != nil {
		return nil, err
	}
	c.AIGatewayURL = strings.TrimSpace(c.AIGatewayURL)
	if c.AIGatewayToken, err = required("AI_GATEWAY_TOKEN", ""); err != nil {
		return nil, err
	}

	c.MaxTokens = getenvInt("MAX_TOKENS", 1000)
	c.MaxContextTokens = getenvInt("MAX_CONTEXT_TOKENS", 131000)
	c.Temperature = getenvFloat("TEMPERATURE", 0.7)
	c.TinyfishSearchURL = getenvOr("TINYFISH_SEARCH_URL", "https://api.search.tinyfish.ai")
	c.TinyfishFetchURL = getenvOr("TINYFISH_FETCH_URL", "https://api.fetch.tinyfish.ai")
	c.CompactionThreshold = getenvFloat("COMPACTION_THRESHOLD", 0.9)
	c.CompactionRecentN = getenvInt("COMPACTION_RECENT_N", 5)
	c.MaxToolCalls = getenvInt("MAX_TOOL_CALLS", 5)
	c.MessageDebounceDelay = getenvFloat("MESSAGE_DEBOUNCE_DELAY", 1.0)
	c.MessageDebounceJitter = getenvFloat("MESSAGE_DEBOUNCE_JITTER", 0.3)
	c.MessageDebounceMaxDelay = getenvFloat("MESSAGE_DEBOUNCE_MAX_DELAY", 2.0)

	base := os.Getenv("WORKSPACE_DIR")
	if base == "" {
		if home, herr := os.UserHomeDir(); herr == nil {
			base = home
		}
	}
	c.WorkspaceDir = filepath.Join(base, ".workspace")
	c.DatabasePath = filepath.Join(base, ".workspace", "agent.db")

	now := time.Now()
	c.Date = now.Format("2006-01-02")
	c.Time = now.Format("15:04:05")
	c.Platform = fmt.Sprintf("%s %s", runtime.GOOS, runtime.GOARCH)
	c.GoVersion = runtime.Version()
	zone, _ := now.Zone()
	c.Timezone = zone
	c.Locale = detectLocale()

	return c, nil
}

func (c *Config) Print() {
	pct := fmt.Sprintf("%d%%", int(c.CompactionThreshold*100+0.5))
	delay := fmt.Sprintf("[%gs, %gs] (step=%gs)",
		c.MessageDebounceDelay, c.MessageDebounceMaxDelay, c.MessageDebounceJitter)

	t := table.New().
		Border(lipgloss.NormalBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(lipgloss.Color("63"))).
		Headers("Key", "Value").
		Row("AI Gateway Url", c.AIGatewayURL).
		Row("Max Tokens", strconv.Itoa(c.MaxTokens)).
		Row("Context Window Size", strconv.Itoa(c.MaxContextTokens)).
		Row("Workspace Dir", c.WorkspaceDir).
		Row("Compaction Threshold", pct).
		Row("Message Delay", delay).
		Row("Telegram Allowlist", strings.Join(c.TelegramAllowlistCleaned, ", ")).
		Row("Date", c.Date).
		Row("Time", c.Time).
		Row("Platform", c.Platform).
		Row("Go Version", c.GoVersion).
		Row("Timezone", c.Timezone).
		Row("Locale", c.Locale)

	fmt.Println(t)
}

func required(key, message string) (string, error) {
	v := os.Getenv(key)
	if v == "" {
		if message != "" {
			return "", fmt.Errorf("%s", message)
		}
		return "", fmt.Errorf("environment variable %q is required but not set", key)
	}
	return v, nil
}

func sanitizeAllowlist(allowlist string) ([]string, error) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(allowlist), " ", "")
	if !allowlistPattern.MatchString(cleaned) {
		return nil, fmt.Errorf(
			"invalid TELEGRAM_ALLOWLIST format. Expected: @john_doe,@jane_doe. Got: %s", cleaned,
		)
	}
	return strings.Split(cleaned, ","), nil
}

func getenvOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getenvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
		logging.Log.Warn("invalid int env var, using default", "key", key, "value", v, "default", def)
	}
	return def
}

func getenvFloat(key string, def float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
			return f
		}
		logging.Log.Warn("invalid float env var, using default", "key", key, "value", v, "default", def)
	}
	return def
}

func detectLocale() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(key); v != "" {

			if i := strings.IndexByte(v, '.'); i >= 0 {
				v = v[:i]
			}
			return v
		}
	}
	return "unknown"
}
