package config

import (
	"fmt"
	"log"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Timezone        string          `yaml:"timezone"`
	Calendar        string          `yaml:"calendar"`
	CalendarColumns CalendarColumns `yaml:"calendarColumns"`
	Telegram        Telegram        `yaml:"telegram"`
	Email           Email           `yaml:"email"`
}

type CalendarColumns struct {
	City     string `yaml:"city"`
	District string `yaml:"district"`
	Location string `yaml:"location"`
	Fraction string `yaml:"fraction"`
	Date     string `yaml:"date"`
}

type Telegram struct {
	Token    string           `yaml:"token"`
	UserID   string           `yaml:"userId"`
	Commands TelegramCommands `yaml:"commands"`
	Messages TelegramMessages `yaml:"messages"`
}

type TelegramCommands struct {
	Upload string `yaml:"upload"`
	Next   string `yaml:"next"`
}

type TelegramMessages struct {
	UploadInstructions string `yaml:"uploadInstructions"`
	NextCollection     string `yaml:"nextCollection"`
	NoUpcoming         string `yaml:"noUpcoming"`
	DownloadError      string `yaml:"downloadError"`
	InvalidCalendar    string `yaml:"invalidCalendar"`
	SaveError          string `yaml:"saveError"`
	UploadSuccess      string `yaml:"uploadSuccess"`
	DailyReminder      string `yaml:"dailyReminder"`
	WeeklyReminder     string `yaml:"weeklyReminder"`
}

type Email struct {
	From       string              `yaml:"from"`
	Recepients []string            `yaml:"recipients"`
	Password   string              `yaml:"password"`
	SMTPHost   string              `yaml:"smtpHost"`
	SMTPPort   string              `yaml:"smtpPort"`
	Templates  map[string]Template `yaml:"templates"`
}

func LoadConfig(path string) *Config {
	file, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}

	// Expand environment variables in the file content
	content := os.ExpandEnv(string(file))

	var cfg Config
	err = yaml.Unmarshal([]byte(content), &cfg)
	if err != nil {
		log.Fatal(err)
	}

	return &cfg
}

type Template struct {
	Subject         string `yaml:"subject"`
	TemplateContent string `yaml:"templateContent"`
}

func (template *Template) ResolveContent(templateVars map[string]string) string {
	content := template.TemplateContent
	for key, value := range templateVars {
		placeholder := "{" + key + "}"
		content = strings.ReplaceAll(content, placeholder, value)
	}
	return content
}

func (config *Config) FindTemplateBy(templateType string) (Template, error) {
	template, ok := config.Email.Templates[string(templateType)]
	if !ok {
		return Template{}, fmt.Errorf("template %s not found in configuration", templateType)
	}

	return template, nil
}
