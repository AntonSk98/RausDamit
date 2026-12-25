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
	messages  []string
	chatIDs   []int64
	data      []byte
	downloads int
	sendErr   error
}

func (c *fakeClient) send(_ context.Context, chatID int64, text string) error {
	c.messages = append(c.messages, text)
	c.chatIDs = append(c.chatIDs, chatID)
	return c.sendErr
}

func (c *fakeClient) download(_ context.Context, _ *models.Document) ([]byte, error) {
	c.downloads++
	return c.data, nil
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
	t.Helper()
	h := &handler{userID: 42, client: client, store: store, timezone: "Europe/Berlin"}
	b, err := bot.New("test-token", bot.WithSkipGetMe(), bot.WithNotAsyncHandlers(),
		bot.WithMiddlewares(h.authorize), bot.WithDefaultHandler(func(context.Context, *bot.Bot, *models.Update) {}))
	if err != nil {
		t.Fatal(err)
	}
	h.registerHandlers(b)
	return b
}

func privateMessage(userID int64) *models.Message {
	return &models.Message{
		From: &models.User{ID: userID},
		Chat: models.Chat{ID: userID, Type: models.ChatTypePrivate},
	}
}

func TestUploadCommandExplainsHowToUpdateCalendar(t *testing.T) {
	client := &fakeClient{}
	b := testBot(t, client, &fakeStore{})
	message := privateMessage(42)
	message.Text = "/upload"
	message.Entities = []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Length: len(message.Text)}}

	b.ProcessUpdate(context.Background(), &models.Update{Message: message})
	if len(client.messages) != 1 || !strings.Contains(client.messages[0], "CSV document") ||
		!strings.Contains(client.messages[0], "any time") {
		t.Fatalf("expected upload instructions, got %v", client.messages)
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

func TestNextCommandReportsWhenThereAreNoUpcomingCollections(t *testing.T) {
	client := &fakeClient{}
	b := testBot(t, client, &fakeStore{})
	message := privateMessage(42)
	message.Text = "/next"
	message.Entities = []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Length: len(message.Text)}}

	b.ProcessUpdate(context.Background(), &models.Update{Message: message})
	if len(client.messages) != 1 || !strings.Contains(client.messages[0], "No upcoming") {
		t.Fatalf("expected no upcoming collection message, got %v", client.messages)
	}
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
	csv := "ort,ortsteil,standort,fraktion,termin\nMunich,Central,Home,Paper,25.12.2026\n"
	client := &fakeClient{data: []byte(csv)}
	cfg := &config.Config{
		Calendar: filepath.Join(t.TempDir(), "calendar.csv"),
		CalendarColumns: config.CalendarColumns{
			City: "ort", District: "ortsteil", Location: "standort", Fraction: "fraktion", Date: "termin",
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
	if len(client.messages) != 1 || !strings.Contains(client.messages[0], "successfully") {
		t.Fatalf("expected upload confirmation, got %v", client.messages)
	}
}

func TestInvalidCalendarUploadExplainsTheProblem(t *testing.T) {
	client := &fakeClient{data: []byte("invalid calendar")}
	store := &fakeStore{err: fmt.Errorf("%w: missing column", service.ErrInvalidCalendar)}
	b := testBot(t, client, store)
	message := privateMessage(42)
	message.Document = &models.Document{}

	b.ProcessUpdate(context.Background(), &models.Update{Message: message})
	if len(client.messages) != 1 || !strings.Contains(client.messages[0], "missing column") {
		t.Fatalf("expected a validation error, got %v", client.messages)
	}
}

func TestUserIsNotifiedWhenCalendarCannotBeSaved(t *testing.T) {
	client := &fakeClient{data: []byte("calendar")}
	b := testBot(t, client, &fakeStore{err: errors.New("storage unavailable")})
	message := privateMessage(42)
	message.Document = &models.Document{}

	b.ProcessUpdate(context.Background(), &models.Update{Message: message})
	if len(client.messages) != 1 || !strings.Contains(client.messages[0], "Could not save") {
		t.Fatalf("expected a storage error, got %v", client.messages)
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
