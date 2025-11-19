package handlers

import (
	"context"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/mymmrac/telego"
	th "github.com/mymmrac/telego/telegohandler"

	"github.com/ervitis/massurucaloriechan/internal/ai/google"
)

func HandlePicture(bot *telego.Bot, cliVision *google.Predict) func(ctx *th.Context, message telego.Message) error {
	return func(ctx *th.Context, message telego.Message) error {
		if message.Photo == nil {
			return nil
		}
		photo := message.Photo[len(message.Photo)-1]
		file, err := bot.GetFile(ctx, &telego.GetFileParams{FileID: photo.FileID})
		if err != nil {
			return err
		}
		ctxBgr := context.Background()
		ctx2, cancel := context.WithTimeout(ctxBgr, 5*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx2, http.MethodGet, bot.FileDownloadURL(file.FilePath), nil)
		cli := &http.Client{}
		resp, err := cli.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		pBytes, err := io.ReadAll(resp.Body)
		if err != nil {
			return err
		}

		respAi, err := cliVision.Request(message.Caption, pBytes).Do(ctxBgr)
		if err != nil {
			return err
		}
		log.Printf("response: %+v\n", respAi)

		return nil
	}
}
