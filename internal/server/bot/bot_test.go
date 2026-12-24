package bot

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"testing"

	botservice "github.com/go-sphere/sphere-telegram-layout/internal/service/bot"
	tgbot "github.com/go-telegram/bot"
)

func TestNewAppSkipsBotWithoutToken(t *testing.T) {
	for _, token := range []string{"", "YOUR_TELEGRAM_BOT_TOKEN", "  "} {
		app, err := NewApp(Config{Token: token}, botservice.NewService())
		if err != nil {
			t.Fatalf("NewApp(%q) error = %v", token, err)
		}
		if !app.disabled {
			t.Fatalf("NewApp(%q) expected disabled bot", token)
		}
		if err := app.Start(context.Background()); err != nil {
			t.Fatalf("disabled bot Start() error = %v", err)
		}
		if err := app.Stop(context.Background()); err != nil {
			t.Fatalf("disabled bot Stop() error = %v", err)
		}
	}
}

func TestStopLeavesShutdownToStartContext(t *testing.T) {
	polling := make(chan struct{}, 1)
	closeCalled := make(chan struct{}, 1)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The server only notices a cancelled request once its body is read.
		_, _ = io.Copy(io.Discard, r.Body)
		switch path.Base(r.URL.Path) {
		case "getUpdates":
			select {
			case polling <- struct{}{}:
			default:
			}
			<-r.Context().Done()
			return
		case "close":
			closeCalled <- struct{}{}
		}
		_, _ = io.WriteString(w, `{"ok":true,"result":true}`)
	}))
	defer api.Close()

	app, err := NewApp(Config{Token: "1:test"}, botservice.NewService())
	if err != nil {
		t.Fatalf("NewApp() error = %v", err)
	}
	app.bot.Update(tgbot.WithServerURL(api.URL))

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	started := make(chan error, 1)
	go func() { started <- app.Start(ctx) }()
	select {
	case <-polling:
	case err := <-started:
		t.Fatalf("Start() returned before polling: %v", err)
	}

	if err := app.Stop(t.Context()); err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
	select {
	case <-closeCalled:
		t.Fatal("Stop() called the Bot API close method")
	default:
	}

	cancel()
	if err := <-started; err != nil {
		t.Fatalf("Start() error = %v after its context was cancelled", err)
	}
}
