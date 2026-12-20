package main

import (
	"acm/internal/config"
	"acm/internal/repository"
	"acm/internal/router"
	"acm/internal/secure"
	"acm/internal/service"
	"acm/internal/ses"
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"golang.org/x/term"
	"io"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}
func run(args []string) error {
	if len(args) == 1 && args[0] == "hash-password" {
		return passwordCommand()
	}
	if len(args) > 1 || (len(args) == 1 && args[0] != "serve") {
		return errors.New("命令可选 serve、hash-password")
	}
	log.SetOutput(os.Stdout)
	log.Print("[启动] 正在启动比赛账号领取服务")
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := repository.Open(cfg.DatabaseURL, cfg.KeyFile)
	if err != nil {
		return err
	}
	defer db.Close()
	log.Print("[启动] PostgreSQL 连接、表结构及密钥校验完成")
	operator := cfg.Operator
	if operator == nil {
		log.Print("未配置有效的管理员账号和密码，管理登录已禁用")
	}
	app := service.New(db, operator)
	if cfg.SES != nil {
		client, err := ses.New(cfg.SES)
		if err != nil {
			return err
		}
		app.WithMailer(client)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go app.RunMail(ctx)
		log.Print("[邮件] 通知队列已启动")
	} else {
		log.Print("[邮件] 未配置发信服务，队列未启动")
	}
	srv := http.Server{Addr: cfg.Listen, Handler: router.New(cfg, app), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 25 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	log.Printf("[启动] 领取服务 %s · 监听 %s", cfg.Origin, cfg.Listen)
	return srv.ListenAndServe()
}

func passwordCommand() error {
	fd := int(os.Stdin.Fd())
	var password []byte
	var err error
	if term.IsTerminal(fd) {
		fmt.Fprint(os.Stderr, "输入管理员密码（至少 15 个字符） ")
		password, err = term.ReadPassword(fd)
		if err != nil {
			return err
		}
		fmt.Fprint(os.Stderr, "\n再次输入密码 ")
		confirm, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil || !bytes.Equal(password, confirm) {
			return errors.New("两次输入不一致")
		}
	} else {
		line, _, err := bufio.NewReader(io.LimitReader(os.Stdin, 1025)).ReadLine()
		if err != nil {
			return err
		}
		password = line
	}
	if !secure.ValidPassword(password) {
		return errors.New("密码须为 15 个字符以上的非空文本，最长 1024 字节")
	}
	fmt.Printf("ACM_ADMIN_PASSWORD_HASH='%s'\n", secure.EncodePassword(password))
	return nil
}
