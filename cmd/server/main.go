package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"opensource-hub/api"
	"opensource-hub/internal/handler"
	"opensource-hub/internal/repository"
	"opensource-hub/internal/service"
	"opensource-hub/internal/worker"
	"opensource-hub/pkg/auth"
	"opensource-hub/pkg/github"
	"opensource-hub/pkg/gitee"
	"opensource-hub/web"
)

func main() {
	port := env("PORT", "8080")
	dataFile := env("DATA_FILE", "data/store.json")
	secret := env("APP_SECRET", "change-me-in-production")
	store, err := repository.NewStore(dataFile)
	if err != nil {
		log.Fatal(err)
	}
	tokens := auth.NewTokenManager(secret, 7*24*time.Hour)
	authService := service.NewAuthService(store, tokens)
	authService.SetAllowResetTokens(env("OPENFOLIO_RESET_ALLOW", "") == "1")
	projectService := service.NewProjectService(store)
	statsService := service.NewStatsService(store)
	syncService := service.NewSyncService(store, github.NewClient(os.Getenv("GITHUB_TOKEN")), gitee.NewClient(os.Getenv("GITEE_TOKEN")))
	h := handler.New(authService, projectService, statsService, syncService)
	// 解析公开页/详情页 SSR 模板。
	publicTmpl, detailTmpl, err := service.ParseTemplates(map[string]string{
		"public":  web.PublicTemplate,
		"project": web.ProjectTemplate,
	})
	if err != nil {
		log.Fatalf("parse templates: %v", err)
	}
	pageService := service.NewPageService(authService, projectService, statsService, publicTmpl, detailTmpl)
	h.SetPageService(pageService)
	router := api.NewRouter(h, tokens, web.Files)
	syncWorker := worker.NewSyncWorker(store, syncService)
	syncWorker.Start(context.Background())
	statWorker := worker.NewStatWorker(store, statsService)
	statWorker.Start(context.Background())

	server := &http.Server{Addr: ":" + port, Handler: router, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("Openfolio is running at http://localhost:%s", port)
	log.Fatal(server.ListenAndServe())
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
