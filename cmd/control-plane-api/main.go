package main

import (
	"context"
	"crypto/tls"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// 单一监听的超时与优雅停机窗口集中登记，避免业务魔幻数字散落。
const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 15 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 60 * time.Second
	shutdownWait      = 10 * time.Second

	flagCheckConfig   = "--check-config"
	flagCheckAssembly = "--check-assembly"
)

// checkMode 只接受零个或一个校验分面参数；未知参数一律拒绝，不回落到默认启动。
func checkMode(args []string) (string, error) {
	if len(args) == 0 {
		return "", nil
	}
	if len(args) == 1 && (args[0] == flagCheckConfig || args[0] == flagCheckAssembly) {
		return args[0], nil
	}
	return "", assemblyFault("only --check-config or --check-assembly is supported")
}

// main 是唯一组合根的启动入口：读配置、静态校验、装配 handler，然后只启动一个监听。
func main() {
	facet, err := checkMode(os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	c, err := Load()
	if err != nil {
		log.Fatal(err)
	}
	// 静态校验与装配都不监听，失败即退出，不回落到演示模式。
	if err := c.Validate(); err != nil {
		log.Fatal(err)
	}
	if facet == flagCheckConfig {
		log.Printf("check-config OK: mode=%s audience_configured=%t", c.Mode, c.Audience != "")
		return
	}
	handler, err := assemble(c)
	if err != nil {
		log.Fatal(err)
	}
	if facet == flagCheckAssembly {
		log.Printf("check-assembly OK: mode=%s", c.Mode)
		return
	}
	server := &http.Server{
		Addr: c.Address, Handler: handler, ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout: readTimeout, WriteTimeout: writeTimeout, IdleTimeout: idleTimeout,
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	// 收到退出信号后才触发优雅停机，不额外开监听或后台进程。
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), shutdownWait)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("LOCAL ONLY (%s): %s", c.Mode, c.Address)
	if c.TLSCertFile != "" {
		server.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS13}
		err = server.ListenAndServeTLS(c.TLSCertFile, c.TLSKeyFile)
	} else {
		err = server.ListenAndServe()
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
