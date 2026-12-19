package config

import (
	"acm/internal/secure"
	"errors"
	"github.com/joho/godotenv"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const LocalOrigin = "http://localhost:8080"

type Config struct {
	Origin                       *url.URL
	Listen, DatabaseURL, KeyFile string
	Operator                     *secure.Operator
	SES                          *SES
	LocalDocker                  bool
	Proxy                        netip.Addr
}

func Load() (*Config, error) {
	get := os.Getenv
	if path := os.Getenv("ACM_ENV_FILE"); path != "" {
		values, err := godotenv.Read(path)
		if err != nil {
			return nil, errors.New("无法读取 ACM_ENV_FILE，请检查配置文件")
		}
		get = func(name string) string { return values[name] }
	} else if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("无法读取 .env，请检查配置文件")
	}
	databaseURL := os.Getenv("ACM_DATABASE_URL")
	if databaseURL == "" {
		databaseURL = get("ACM_DATABASE_URL")
	}
	dsn, err := url.Parse(databaseURL)
	if err != nil || (dsn.Scheme != "postgres" && dsn.Scheme != "postgresql") || len(dsn.Path) <= 1 {
		return nil, errors.New("请配置有效的 ACM_DATABASE_URL 和数据库名")
	}
	if path := os.Getenv("ACM_DATABASE_PASSWORD_FILE"); path != "" {
		pw, err := os.ReadFile(path)
		if err != nil || len(strings.TrimSpace(string(pw))) == 0 || dsn.User.Username() == "" {
			return nil, errors.New("请检查数据库密码文件和用户名")
		}
		dsn.User = url.UserPassword(dsn.User.Username(), strings.TrimRight(string(pw), "\r\n"))
		databaseURL = dsn.String()
	}
	origin := os.Getenv("ACM_ORIGIN")
	if origin == "" {
		origin = LocalOrigin
	}
	key := os.Getenv("ACM_KEY_FILE")
	var proxy netip.Addr
	listen := "127.0.0.1:8080"
	localDocker := origin == LocalOrigin && os.Getenv("ACM_LOCAL_DOCKER") == "1"
	if localDocker {
		listen = "0.0.0.0:8080"
	}
	if origin != LocalOrigin {
		var err error
		proxy, err = netip.ParseAddr(os.Getenv("ACM_PROXY_IP"))
		if err != nil || proxy.IsUnspecified() || proxy.Zone() != "" || key == "" {
			return nil, errors.New("生产环境须设置 ACM_PROXY_IP 和独立的 ACM_KEY_FILE")
		}
		proxy = proxy.Unmap()
		listen = "127.0.0.1:8081"
		if !proxy.IsLoopback() {
			listen = "0.0.0.0:8081"
		}
	}

	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || u.User != nil || origin != u.Scheme+"://"+u.Host || (origin != LocalOrigin && u.Scheme != "https") {
		return nil, errors.New("ACM_ORIGIN 须为 HTTPS 站点根源地址或 " + LocalOrigin)
	}

	if key == "" {
		key = filepath.Join("keys", "master.key")
	}
	return &Config{Origin: u, Listen: listen, DatabaseURL: databaseURL, Operator: operator(get), SES: sesConfig(get), KeyFile: key, LocalDocker: localDocker, Proxy: proxy}, nil
}

func operator(get func(string) string) *secure.Operator {
	hash := get("ACM_ADMIN_PASSWORD_HASH")
	if hash == "" {
		password := []byte(get("ACM_ADMIN_PASSWORD"))
		if !secure.ValidPassword(password) {
			return nil
		}
		hash = secure.EncodePassword(password)
	}
	return secure.ParseOperator(get("ACM_ADMIN_USER"), hash)
}
