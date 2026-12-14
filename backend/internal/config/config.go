package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
)

type MySQL struct {
	Addr           string
	DBName         string
	AppUser        string
	AppPassword    string
	ReaderUser     string
	ReaderPassword string
}

type Redis struct {
	Addr string
}

type OpenAI struct {
	BaseURL string
	APIKey  string
	Model   string
}

type BootstrapAdmin struct {
	Username string
	Password string
	Name     string
	Tenant   string
}

type Config struct {
	HTTPAddr      string
	WorkerMetrics string
	SkillsDir     string
	ImportsDir    string
	CampaignsFile string
	MySQL         MySQL
	Redis         Redis
	OpenAI        OpenAI
	Admin         BootstrapAdmin
}

// Load 加载 .env（存在时）与环境变量，构建完整运行配置。
func Load(envPaths ...string) (Config, error) {
	if len(envPaths) == 0 {
		envPaths = []string{"../.env", ".env"}
	}
	for _, path := range envPaths {
		if _, err := os.Stat(path); err == nil {
			if err := godotenv.Load(path); err != nil {
				return Config{}, fmt.Errorf("加载环境配置 %s: %w", path, err)
			}
			break
		}
	}

	appPassword, err := requireEnv("MYSQL_PASSWORD")
	if err != nil {
		return Config{}, err
	}
	readerPassword, err := requireEnv("READER_PASSWORD")
	if err != nil {
		return Config{}, err
	}

	return Config{
		HTTPAddr:      envOr("HTTP_ADDR", "127.0.0.1:24100"),
		WorkerMetrics: envOr("WORKER_METRICS_ADDR", "127.0.0.1:24101"),
		SkillsDir:     envOr("SKILLS_DIR", "../skills"),
		ImportsDir:    envOr("IMPORTS_DIR", "../.local/imports"),
		CampaignsFile: envOr("CAMPAIGNS_FILE", "../.local/campaigns.json"),
		MySQL: MySQL{
			Addr:           envOr("MYSQL_ADDR", "127.0.0.1:24306"),
			DBName:         envOr("MYSQL_DATABASE", "forgedata"),
			AppUser:        envOr("MYSQL_USER", "app"),
			AppPassword:    appPassword,
			ReaderUser:     envOr("READER_USER", "reader"),
			ReaderPassword: readerPassword,
		},
		Redis: Redis{
			Addr: envOr("REDIS_ADDR", "127.0.0.1:26479"),
		},
		OpenAI: OpenAI{
			BaseURL: os.Getenv("OPENAI_BASE_URL"),
			APIKey:  os.Getenv("OPENAI_API_KEY"),
			Model:   os.Getenv("OPENAI_MODEL"),
		},
		Admin: BootstrapAdmin{
			Username: os.Getenv("BOOTSTRAP_USERNAME"),
			Password: os.Getenv("BOOTSTRAP_PASSWORD"),
			Name:     os.Getenv("BOOTSTRAP_NAME"),
			Tenant:   os.Getenv("BOOTSTRAP_TENANT"),
		},
	}, nil
}

// ImportFile 返回指定批次的本地上传 CSV 路径。
func (c Config) ImportFile(batchID string) string {
	return filepath.Join(c.ImportsDir, batchID+".csv")
}

func requireEnv(key string) (string, error) {
	value := os.Getenv(key)
	if value == "" {
		return "", fmt.Errorf("缺少配置 %s", key)
	}
	return value, nil
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
