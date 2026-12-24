package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"SMSCall/config"
	"SMSCall/db"
	"SMSCall/web"

	"github.com/gin-gonic/gin"
	"gopkg.in/natefinch/lumberjack.v2"
)

// version 由构建时通过 -ldflags 注入
var version = "dev"

// options 运行时路径及服务操作参数
type options struct {
	configPath string
	dbPath     string
	logPath    string
	service    string
}

// defaultBaseDir 默认安装/运行根目录
// Linux 默认 /opt/apps/smscall，Windows 默认为可执行文件所在目录
func defaultBaseDir() string {
	if runtime.GOOS == "windows" {
		if exe, err := os.Executable(); err == nil {
			return filepath.Dir(exe)
		}
		return "."
	}
	return "/opt/apps/smscall"
}

func parseOptions() options {
	base := os.Getenv("SMSCALL_HOME")
	if base == "" {
		base = defaultBaseDir()
	}

	var opts options
	flag.StringVar(&opts.configPath, "config", filepath.Join(base, "config", "config.json"), "配置文件路径")
	flag.StringVar(&opts.dbPath, "f", filepath.Join(base, "data", "data.db"), "数据库文件路径")
	flag.StringVar(&opts.logPath, "log", filepath.Join(base, "logs", "smscall.log"), "日志文件路径")
	flag.StringVar(&opts.service, "service", "", "Windows 服务操作: install|uninstall|start|stop|run")
	flag.Parse()
	return opts
}

// setupLogger 配置日志输出到控制台与文件（自动轮转）
func setupLogger(logPath string) (*lumberjack.Logger, error) {
	if err := os.MkdirAll(filepath.Dir(logPath), 0755); err != nil {
		return nil, fmt.Errorf("创建日志目录失败: %w", err)
	}
	logger := &lumberjack.Logger{
		Filename:   logPath,
		MaxSize:    10, // MB
		MaxBackups: 5,
		MaxAge:     30, // 天
		Compress:   true,
	}
	log.SetOutput(io.MultiWriter(os.Stdout, logger))
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	// gin 访问日志同时写入日志文件
	gin.DefaultWriter = log.Writer()
	gin.DefaultErrorWriter = log.Writer()
	return logger, nil
}

// runApp 运行主程序，ctx 取消时优雅退出
func runApp(ctx context.Context, opts options) error {
	logger, err := setupLogger(opts.logPath)
	if err != nil {
		return err
	}
	defer logger.Close()

	config.SetPath(opts.configPath)
	if err := config.EnsureDefault(); err != nil {
		return fmt.Errorf("初始化配置文件失败: %w", err)
	}
	if err := db.Init(opts.dbPath); err != nil {
		return err
	}

	app := web.NewApp()
	if err := app.Init(); err != nil {
		return fmt.Errorf("初始化应用失败: %w", err)
	}

	log.Printf("smscall %s 启动，配置文件=%s 数据库=%s 日志=%s", version, opts.configPath, opts.dbPath, opts.logPath)

	errCh := make(chan error, 1)
	go func() {
		errCh <- app.Run()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		log.Printf("收到退出信号，正在停止服务...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := app.Shutdown(shutdownCtx); err != nil {
			log.Printf("关闭 HTTP 服务失败: %v", err)
		}
		select {
		case err := <-errCh:
			return err
		case <-time.After(3 * time.Second):
			return nil
		}
	}
}

func main() {
	opts := parseOptions()

	if opts.service != "" {
		handled, err := handleServiceAction(opts.service, opts)
		if handled {
			if err != nil {
				fmt.Fprintf(os.Stderr, "%v\n", err)
				os.Exit(1)
			}
			return
		}
	}

	if isServiceProcess() || opts.service == "run" {
		if err := runAsService(opts); err != nil {
			fmt.Fprintf(os.Stderr, "服务启动失败: %v\n", err)
			os.Exit(1)
		}
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := runApp(ctx, opts); err != nil {
		log.Printf("服务异常退出: %v", err)
		os.Exit(1)
	}
}
