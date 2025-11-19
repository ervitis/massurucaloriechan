package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ervitis/massurucaloriechan/cmd/server"
	"github.com/ervitis/massurucaloriechan/internal/ai/google"
	"github.com/ervitis/massurucaloriechan/internal/config"
	"github.com/ervitis/massurucaloriechan/internal/handlers"
)

func main() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)

	envs, err := config.Load()
	if err != nil {
		panic(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv, err := server.New(envs, server.WebhookerFactory(ctx, envs))
	if err != nil {
		log.Println(err)
		return
	}
	bh, err := srv.Setup(ctx)
	if err != nil {
		log.Println(err)
		return
	}

	visionCli, err := google.NewPredictClient(ctx, envs)
	if err != nil {
		log.Println(err)
		return
	}

	log.Println("running...")
	srv.HandleMessage(bh, handlers.HandlePicture(srv.Bot(), visionCli))
	go func() {
		if err := bh.Start(); err != nil {
			log.Println(err)
			return
		}
	}()

	<-ch
	ctx, cancel = context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_ = srv.Stop(ctx)
}
