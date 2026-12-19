package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/luizmrd/terraria-server/internal/config"
	"github.com/luizmrd/terraria-server/internal/httpapi"
	"github.com/luizmrd/terraria-server/internal/terraria"
)

func main() {
	cfg := config.Load()

	if cfg.PanelPassword == "" {
		log.Println("AVISO: PANEL_PASSWORD não está definida. O painel está acessível sem senha.")
	}

	mgr := terraria.NewManager(cfg)

	if cfg.AutoStart {
		log.Println("AUTO_START habilitado. Iniciando servidor Terraria...")
		if err := mgr.Start(); err != nil {
			log.Printf("Erro ao iniciar automaticamente o Terraria: %v", err)
		}
	}

	srv := &http.Server{
		Addr:              ":" + cfg.PanelPort,
		Handler:           httpapi.NewRouter(mgr, cfg.PanelPassword),
		ReadHeaderTimeout: 10 * time.Second,
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Printf("Painel Terraria listening on http://0.0.0.0:%s (idle timeout: %s)", cfg.PanelPort, cfg.IdleTimeout)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("erro no servidor HTTP: %v", err)
		}
	}()

	sig := <-sigCh
	log.Printf("Sinal %s recebido. Encerrando com segurança...", sig)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("Erro ao encerrar servidor HTTP: %v", err)
	}

	if err := mgr.Stop("Encerramento do container"); err != nil && !errors.Is(err, terraria.ErrAlreadyStopped) {
		log.Printf("Erro ao parar o servidor Terraria: %v", err)
	}
	log.Println("Encerramento concluído.")
}
