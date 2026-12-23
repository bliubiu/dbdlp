// Package config 运行配置加载：dbdlp.toml 三级优先级 + 字段校验（docs/02 §8）。
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Config 运行配置：仅保留运行期真正生效的参数项（docs/02 §8.2）。
// 加密算法不在配置中指定：密文载荷首字节为算法标签，解密自动按标签路由；
// 新数据统一使用 AES-256-GCM（0x00）；密钥文件固定为 <配置目录>/.dbdlp/key（0600）。
type Config struct {
	Log     LogConfig     `toml:"log"`
	Storage StorageConfig `toml:"storage"`
	Scan    ScanConfig    `toml:"scan"`
	Report  ReportConfig  `toml:"report"`
	Web     WebConfig     `toml:"web"`
	Notify  NotifyConfig  `toml:"notify"`

	ConfigDir string // 配置目录（密钥/规则基准路径）
}

type LogConfig struct {
	Level         string `toml:"level"`
	Dir           string `toml:"dir"`
	Console       bool   `toml:"console"`
	RetentionDays int    `toml:"retention_days"`
	FilePrefix    string `toml:"file_prefix"`
}
type StorageConfig struct {
	SQLitePath string `toml:"sqlite_path"`
}
type ScanConfig struct {
	SampleRows      int    `toml:"sample_rows"`
	BatchSize       int    `toml:"batch_size"`
	Concurrency     int    `toml:"concurrency"`
	BatchIntervalMs int    `toml:"batch_interval_ms"`
	TaskTimeoutMin  int    `toml:"task_timeout_min"`
	MaxTextLen      int    `toml:"max_text_len"`
	LowPeakWindow   string `toml:"low_peak_window"`
}
type ReportConfig struct {
	OutDir string `toml:"out_dir"`
}
type WebConfig struct {
	Enabled       bool   `toml:"enabled"`
	Listen        string `toml:"listen"`
	SessionTTLMin int    `toml:"session_ttl_min"`
}
type NotifyConfig struct {
	Enabled               bool   `toml:"enabled"`
	WebhookURL            string `toml:"webhook_url"`
	TimeoutMs             int    `toml:"timeout_ms"`
	HighFindingsThreshold int    `toml:"high_findings_threshold"`
	FailedTablesThreshold int    `toml:"failed_tables_threshold"`
}

func defaults() Config {
	return Config{
		Log:     LogConfig{Level: "INFO", Dir: "logs", Console: true, RetentionDays: 32, FilePrefix: "dbdlp"},
		Storage: StorageConfig{SQLitePath: "data/dbdlp.db"},
		Scan:    ScanConfig{SampleRows: 20, BatchSize: 20, Concurrency: 1, BatchIntervalMs: 50, TaskTimeoutMin: 120, MaxTextLen: 2000, LowPeakWindow: "22:00-06:00"},
		Report:  ReportConfig{OutDir: "reports"},
		Web:     WebConfig{Enabled: true, Listen: "127.0.0.1:8080", SessionTTLMin: 480},
		Notify:  NotifyConfig{Enabled: false, WebhookURL: "", TimeoutMs: 5000},
	}
}

// Load 三级优先级：CLI 覆盖 > toml 配置 > 内置默认。
// configDir 为 dbdlp.toml / .dbdlp/key / configs/ 的基准目录；为空时取当前目录。
func Load(configDir string) (*Config, error) {
	cfg := defaults()
	if configDir == "" {
		configDir = "."
	}
	if !filepath.IsAbs(configDir) {
		if abs, err := filepath.Abs(configDir); err == nil {
			configDir = abs
		}
	}
	cfg.ConfigDir = configDir

	tomlPath := filepath.Join(configDir, "dbdlp.toml")
	if data, err := os.ReadFile(tomlPath); err == nil {
		dec := toml.NewDecoder(strings.NewReader(string(data))).DisallowUnknownFields()
		if err := dec.Decode(&cfg); err != nil {
			return nil, fmt.Errorf("配置文件存在未识别字段或格式错误，启动终止：%w", err)
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("读取 dbdlp.toml 失败：%w", err)
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// validate 字段约束校验（docs/02 §8.3）。
func (c *Config) validate() error {
	levels := map[string]bool{"TRACE": true, "DEBUG": true, "INFO": true, "WARN": true, "ERROR": true}
	if !levels[strings.ToUpper(c.Log.Level)] {
		return fmt.Errorf("日志级别非法：%s（仅允许 TRACE/DEBUG/INFO/WARN/ERROR）", c.Log.Level)
	}
	c.Log.Level = strings.ToUpper(c.Log.Level)
	if c.Log.RetentionDays < 32 {
		return fmt.Errorf("日志保留天数不允许小于 32，当前：%d", c.Log.RetentionDays)
	}
	if c.Scan.SampleRows < 1 || c.Scan.SampleRows > 1000 {
		return fmt.Errorf("采样行数必须为 1~1000，当前：%d", c.Scan.SampleRows)
	}
	if c.Scan.Concurrency < 1 || c.Scan.Concurrency > 4 {
		return fmt.Errorf("并发度必须为 1~4，当前：%d", c.Scan.Concurrency)
	}
	if c.Scan.BatchSize < 1 || c.Scan.BatchSize > 500 || c.Scan.BatchSize > c.Scan.SampleRows {
		return fmt.Errorf("批大小必须为 1~500 且 ≤ 采样行数，当前：%d", c.Scan.BatchSize)
	}
	if c.Scan.MaxTextLen < 1 || c.Scan.MaxTextLen > 65535 {
		return fmt.Errorf("最大文本长度必须为 1~65535，当前：%d", c.Scan.MaxTextLen)
	}
	if c.Web.Listen == "" {
		return fmt.Errorf("web 监听地址不能为空")
	}
	return nil
}
