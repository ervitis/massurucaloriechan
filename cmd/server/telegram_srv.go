package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ervitis/massurucaloriechan/internal/config"
	"github.com/mymmrac/telego"
	th "github.com/mymmrac/telego/telegohandler"
	ngrokapi "github.com/ngrok/ngrok-api-go/v7"
	"github.com/ngrok/ngrok-api-go/v7/backends/tunnel_group"
	"golang.ngrok.com/ngrok/v2"
)

type telegramSrv struct {
	bot       *telego.Bot
	webhook   WebHooker
	cfg       *config.Config
	httpSrv   *http.Server
	cancelSrv context.CancelFunc
}

type TelegramServer interface {
	Setup(context.Context) (*th.BotHandler, error)
	Stop(context.Context) error
	Bot() *telego.Bot
	Start(*th.BotHandler) error

	HandleMessage(*th.BotHandler, func(*th.Context, telego.Message) error, ...th.Predicate)
}

type WebHooker interface {
	URL() string
	Listener() net.Listener
	HasListener() bool
	Port() string
	Close() error
}

func New(envApp *config.Config, wh WebHooker) (TelegramServer, error) {
	var opts []telego.BotOption
	if envApp.IsDevelopment() {
		opts = append(opts, telego.WithDefaultDebugLogger())
	}
	bot, err := telego.NewBot(envApp.Telegram.Token, opts...)
	if err != nil {
		return nil, err
	}
	return &telegramSrv{
		bot:     bot,
		webhook: wh,
		cfg:     envApp,
	}, nil
}

func (t telegramSrv) Bot() *telego.Bot {
	return t.bot
}

func (t telegramSrv) HandleMessage(bh *th.BotHandler, handle func(ctx *th.Context, message telego.Message) error, predicates ...th.Predicate) {
	bh.HandleMessage(handle, predicates...)
}

func (t telegramSrv) Start(bh *th.BotHandler) error {
	return bh.Start()
}

func (t telegramSrv) Setup(ctx context.Context) (*th.BotHandler, error) {
	_ = t.bot.DeleteWebhook(ctx, &telego.DeleteWebhookParams{DropPendingUpdates: true})

	mux := http.NewServeMux()
	updates, err := t.bot.UpdatesViaWebhook(
		ctx,
		telego.WebhookHTTPServeMux(
			mux,
			"/bot",
			t.bot.SecretToken(),
		),
		telego.WithWebhookSet(
			ctx,
			&telego.SetWebhookParams{
				URL:         t.webhook.URL() + "/bot",
				SecretToken: t.bot.SecretToken(),
			},
		),
	)
	if err != nil {
		return nil, err
	}
	bh, err := th.NewBotHandler(t.bot, updates)
	if err != nil {
		return nil, err
	}
	bh.Use(th.PanicRecovery())
	bh.Use(func(ctx *th.Context, update telego.Update) error {
		if update.Message.From.IsBot {
			return ctx.Err()
		}
		if update.Message.From.ID != t.cfg.App.AllowedUserID {
			return ctx.Err()
		}
		return ctx.Next(update)
	})

	if !t.webhook.HasListener() {
		return nil, fmt.Errorf("no handler setup")
	}

	srvCtx, cancel := context.WithCancel(context.Background())
	t.cancelSrv = cancel

	t.httpSrv = &http.Server{
		Handler: mux,
	}

	go func() {
		if err := t.httpSrv.Serve(t.webhook.Listener()); err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.bot.Logger().Errorf("ngrok serve error %v", err)
		}
	}()

	go func() {
		<-srvCtx.Done()
		stCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		t.httpSrv.Shutdown(stCtx)
	}()

	return bh, nil
}

func (t telegramSrv) Stop(ctx context.Context) error {
	if err := closeAllNgrok(); err != nil {
		return err
	}
	if err := t.bot.Close(ctx); err != nil {
		return err
	}
	if t.cancelSrv != nil {
		t.cancelSrv()
	}
	return nil
}

func WebhookerFactory(ctx context.Context, env *config.Config) WebHooker {
	if !env.IsDevelopment() {
		return newCloudRunWebhook(env.Telegram.WebhookUriPathBase, fmt.Sprintf("%v", env.App.Port))
	}
	return newTunnelWebhook(ctx)
}

type tunnelWebhook struct {
	tunn ngrok.EndpointListener
}

func closeAllNgrok() error {
	apiGrok := os.Getenv("NGROK_API_KEY")
	if strings.TrimSpace(apiGrok) == "" {
		panic("NGROK_API_KEY not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tunnelCli := tunnel_group.NewClient(ngrokapi.NewClientConfig(apiGrok))
	tunnels := tunnelCli.List(nil)

	for tunnels.Next(ctx) {
		log.Println("deleting tunnel")
		tunnelCli.Delete(ctx, tunnels.Item().ID)
	}
	if tunnels.Err() != nil {
		return tunnels.Err()
	}
	return nil
}

func newTunnelWebhook(ctx context.Context) WebHooker {
	if strings.TrimSpace(os.Getenv("NGROK_AUTHTOKEN")) == "" {
		panic("NGROK_AUTHTOKEN not set")
	}
	log.Println("tunnel creating")
	ln, err := ngrok.Listen(ctx)
	if err != nil {
		panic(err)
	}
	return &tunnelWebhook{
		tunn: ln,
	}
}

func (w *tunnelWebhook) URL() string {
	return w.tunn.URL().String()
}

func (w *tunnelWebhook) Listener() net.Listener {
	return w.tunn
}

func (w *tunnelWebhook) HasListener() bool {
	return w.tunn != nil
}

func (w *tunnelWebhook) Port() string {
	return ""
}

func (w *tunnelWebhook) Close() error {
	return w.tunn.Close()
}

type cloudRunWebhook struct {
	uri  string
	port string
	lis  net.Listener
}

func newCloudRunWebhook(uri, port string) WebHooker {
	return &cloudRunWebhook{
		uri:  uri,
		port: port,
	}
}

func (w *cloudRunWebhook) URL() string {
	return w.uri
}

func (w *cloudRunWebhook) Listener() net.Listener {
	lis, err := net.Listen("tcp", ":"+w.port)
	if err != nil {
		fmt.Println("listener err:", err)
		return nil
	}
	return lis
}

func (w *cloudRunWebhook) HasListener() bool {
	return w.lis != nil
}

func (w *cloudRunWebhook) Port() string {
	return w.port
}

func (w *cloudRunWebhook) Close() error {
	return nil
}
