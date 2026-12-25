package telegram

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"raus-damit/adapter/calendar"
	"raus-damit/config"
	"raus-damit/service"
	"strings"
	"testing"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

type fakeClient struct {
	messages    []string
	chatIDs     []int64
	data        []byte
	downloads   int
	sendErr     error
	downloadErr error
}

func (c *fakeClient) send(_ context.Context, chatID int64, text string) error {
	c.messages = append(c.messages, text)
	c.chatIDs = append(c.chatIDs, chatID)
	return c.sendErr
}

func (c *fakeClient) download(_ context.Context, _ *models.Document) ([]byte, error) {
	c.downloads++
	return c.data, c.downloadErr
}

type fakeStore struct {
	data   []byte
	err    error
	events []service.RubbishEvent
	from   time.Time
}

func (s *fakeStore) FindNext(from time.Time) []service.RubbishEvent {
	s.from = from
	return s.events
}

func (s *fakeStore) Replace(data []byte) error {
	if s.err != nil {
		return s.err
	}
	s.data = data
	return nil
}

func testBot(t *testing.T, client client, store calendarStore) *bot.Bot {
	return testBotWithConfig(t, client, store, exampleTelegramConfig(t))
}

func exampleTelegramConfig(t *testing.T) config.Telegram {
	t.Helper()
	t.Setenv("RECIPIENTS", "[]")
	return config.LoadConfig("../../config/config.yml").Telegram
}

func testBotWithConfig(t *testing.T, client client, store calendarStore, cfg config.Telegram) *bot.Bot {
	t.Helper()
	h := &handler{userID: 42, client: client, store: store, timezone: "Europe/Berlin", commands: cfg.Commands, messages: cfg.Messages}
	b, err := bot.New("test-token", bot.WithSkipGetMe(), bot.WithNotAsyncHandlers(),
		bot.WithMiddlewares(h.authorize), bot.WithDefaultHandler(func(context.Context, *bot.Bot, *models.Update) {}))
	if err != nil {
		t.Fatal(err)
	}
	h.registerHandlers(b)
	return b
}

func TestConfiguredCommandsAndReplies(t *testing.T) {
	cfg := config.Telegram{
		Commands: config.TelegramCommands{Upload: "update", Next: "upcoming"},
		Messages: config.TelegramMessages{UploadInstructions: "Send CSV", NextCollection: "Upcoming: {events}", NoUpcoming: "Nothing scheduled"},
	}
	client := &fakeClient{}
	store := &fakeStore{events: []service.RubbishEvent{{Date: time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC), Fraction: "Paper"}}}
	b := testBotWithConfig(t, client, store, cfg)
	for _, command := range []string{"/upload", "/next", "/update", "/upcoming"} {
		message := privateMessage(42)
		message.Text = command
		message.Entities = []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Length: len(command)}}
		b.ProcessUpdate(context.Background(), &models.Update{Message: message})
	}
	if len(client.messages) != 2 || client.messages[0] != "Send CSV" || !strings.HasPrefix(client.messages[1], "Upcoming: ") || !strings.Contains(client.messages[1], "Paper") {
		t.Fatalf("unexpected replies: %v", client.messages)
	}
	store.events = nil
	message := privateMessage(42)
	message.Text = "/upcoming"
	message.Entities = []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Length: len(message.Text)}}
	b.ProcessUpdate(context.Background(), &models.Update{Message: message})
	if len(client.messages) != 3 || client.messages[2] != "Nothing scheduled" {
		t.Fatalf("unexpected empty response: %v", client.messages)
	}
}

func TestConfiguredUploadResponses(t *testing.T) {
	cfg := config.Telegram{Messages: config.TelegramMessages{
		DownloadError: "limit {maxCalendarSizeMB} MB", InvalidCalendar: "bad: {error}",
		SaveError: "save failed", UploadSuccess: "done",
	}}
	tests := []struct {
		name                  string
		downloadErr, storeErr error
		want                  string
	}{
		{"download", errors.New("download failure"), nil, "limit 10 MB"},
		{"invalid", nil, fmt.Errorf("%w: missing column", service.ErrInvalidCalendar), "bad: missing column"},
		{"save", nil, errors.New("storage unavailable"), "save failed"},
		{"success", nil, nil, "done"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &fakeClient{downloadErr: tt.downloadErr}
			b := testBotWithConfig(t, client, &fakeStore{err: tt.storeErr}, cfg)
			message := privateMessage(42)
			message.Document = &models.Document{}
			b.ProcessUpdate(context.Background(), &models.Update{Message: message})
			if len(client.messages) != 1 || client.messages[0] != tt.want {
				t.Fatalf("got %v, want %q", client.messages, tt.want)
			}
		})
	}
}

func privateMessage(userID int64) *models.Message {
	return &models.Message{
		From: &models.User{ID: userID},
		Chat: models.Chat{ID: userID, Type: models.ChatTypePrivate},
	}
}

func TestNextCommandRepliesWithAllCollectionsOnTheNextDate(t *testing.T) {
	client := &fakeClient{}
	date := time.Date(2026, time.December, 25, 0, 0, 0, 0, time.UTC)
	store := &fakeStore{events: []service.RubbishEvent{
		{Date: date, Fraction: "Paper"}, {Date: date, Fraction: "Glass"},
	}}
	b := testBot(t, client, store)
	message := privateMessage(42)
	message.Text = "/next"
	message.Entities = []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Length: len(message.Text)}}

	b.ProcessUpdate(context.Background(), &models.Update{Message: message})
	if len(client.messages) != 1 || !strings.Contains(client.messages[0], "2026-12-25") ||
		!strings.Contains(client.messages[0], "Paper") || !strings.Contains(client.messages[0], "Glass") {
		t.Fatalf("expected next collection date and both fractions, got %v", client.messages)
	}
	localNow := time.Now().In(mustLoadLocation(t, "Europe/Berlin"))
	expected := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, time.UTC)
	if !store.from.Equal(expected) {
		t.Fatalf("expected search to include today %s, got %s", expected, store.from)
	}
}

func mustLoadLocation(t *testing.T, name string) *time.Location {
	t.Helper()
	location, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return location
}

func TestNextCommandIgnoresOtherUsersAndGroupChats(t *testing.T) {
	client := &fakeClient{}
	b := testBot(t, client, &fakeStore{})
	for _, message := range []*models.Message{privateMessage(99), privateMessage(42)} {
		if message.From.ID == 42 {
			message.Chat.Type = models.ChatTypeGroup
		}
		message.Text = "/next"
		message.Entities = []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Length: len(message.Text)}}
		b.ProcessUpdate(context.Background(), &models.Update{Message: message})
	}
	if len(client.messages) != 0 {
		t.Fatalf("unexpected replies to unauthorized users: %v", client.messages)
	}
}

func TestOnlyConfiguredUserCanUploadCalendar(t *testing.T) {
	client := &fakeClient{data: []byte("calendar")}
	store := &fakeStore{}
	b := testBot(t, client, store)
	otherUser := privateMessage(99)
	otherUser.Document = &models.Document{}
	groupMessage := privateMessage(42)
	groupMessage.Chat.Type = models.ChatTypeGroup
	groupMessage.Document = &models.Document{}

	b.ProcessUpdate(context.Background(), &models.Update{Message: otherUser})
	b.ProcessUpdate(context.Background(), &models.Update{Message: groupMessage})
	if client.downloads != 0 || len(store.data) != 0 {
		t.Fatal("an unauthorized upload was accepted")
	}
}

func TestCalendarCanBeUploadedWithoutCommand(t *testing.T) {
	csv := "ORT,ORTSTEIL,STANDORT,FRAKTION,TERMIN\nMunich,Central,Home,Paper,25.12.2026\n"
	client := &fakeClient{data: []byte(csv)}
	cfg := &config.Config{
		Calendar: filepath.Join(t.TempDir(), "calendar.csv"),
		CalendarColumns: config.CalendarColumns{
			City: "ORT", District: "ORTSTEIL", Location: "STANDORT", Fraction: "FRAKTION", Date: "TERMIN",
		},
	}
	store := calendar.NewRubbishEventRepository(cfg)
	b := testBot(t, client, store)
	message := privateMessage(42)
	message.Document = &models.Document{}

	b.ProcessUpdate(context.Background(), &models.Update{Message: message})
	date := time.Date(2026, time.December, 25, 0, 0, 0, 0, time.UTC)
	events := store.FindOnDate(date)
	if len(events) != 1 || events[0].Fraction != "Paper" {
		t.Fatalf("expected the uploaded collection, got %+v", events)
	}
}

func TestCalendarUploadRejectsFilesOver10MB(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bottest-token/getFile" {
			fmt.Fprint(w, `{"ok":true,"result":{"file_id":"file","file_unique_id":"unique","file_path":"calendar.csv"}}`)
			return
		}
		fmt.Fprint(w, strings.Repeat("x", 10*1024*1024+1))
	}))
	defer server.Close()

	b, err := bot.New("test-token", bot.WithServerURL(server.URL), bot.WithSkipGetMe())
	if err != nil {
		t.Fatal(err)
	}
	client := &telegramClient{bot: b, http: server.Client()}
	if _, err := client.download(context.Background(), &models.Document{FileID: "file"}); err == nil {
		t.Fatal("expected an oversized calendar to be rejected")
	}
}

func TestBotRequiresTokenAndAuthorizedUser(t *testing.T) {
	for _, cfg := range []config.Telegram{
		{UserID: "42"}, {Token: "token"}, {Token: "token", UserID: "-1"},
	} {
		if _, err := New(cfg, nil, "Europe/Berlin"); err == nil {
			t.Fatalf("expected invalid Telegram configuration to fail")
		}
	}
}
