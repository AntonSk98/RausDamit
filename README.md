# RausDamit

Never miss bin day again. RausDamit reads your rubbish collection calendar and
sends reminders via Telegram and email.

- Get a reminder at 18:00 the day before a collection and a weekly overview on
  Sunday at 08:00 (Europe/Berlin by default).
- Ask your Telegram bot `/next` to see the next collection.
- Update your calendar by sending the bot a CSV file. Only the configured
  Telegram user can use the bot.

## What you need

- A Telegram bot token from [@BotFather](https://t.me/BotFather) and your
  numeric Telegram user ID.
- A GMX email address and SMTP password, plus at least one recipient address.
  The default SMTP server is `mail.gmx.net:587`; to use another provider,
  change `config/config.yml` (and rebuild the image if using Docker).
- A collection calendar CSV with the columns `ort`, `ortsteil`, `standort`,
  `fraktion`, and `termin`. Dates must contain `DD.MM.YYYY`, for example:

  ```csv
  ort,ortsteil,standort,fraktion,termin
  Munich,Central,Home,Paper,25.12.2026
  ```

## Start with Docker Compose

Install Docker and Docker Compose, then copy `.env.example` to `.env` and fill
in your details. `RECIPIENTS` must be a YAML list, for example
`["first@example.com", "second@example.com"]`. Keep `.env` private.

```sh
docker compose up -d
```

In Cosmos Cloud, add `compose.yml` as an app and set the variables from
`.env.example` in Cosmos instead. The calendar is stored in the
`raus-damit-data` volume so it survives container updates.

The image is built and published to `ghcr.io/antonsk98/raus-damit` when changes
are pushed to `main`.

## Start locally

Install Go 1.27.5 or later. Copy `config/config.yml` to `config.local.yml`, and
change its `calendar` setting to `./data/calendar.csv`. Then create the
directory, set your credentials, and start the app from the repository root:

```sh
mkdir -p data
export TELEGRAM_BOT_TOKEN='your-bot-token'
export TELEGRAM_USER_ID='your-numeric-user-id'
export SENDER='sender@example.com'
export RECIPIENTS='["recipient@example.com"]'
export EMAIL_PASSWORD='your-email-password'
CONFIG_PATH=config.local.yml go run .
```

## Add your calendar

After starting the app, send the CSV as a document in a private chat with your
bot. Send `/upload` for instructions or `/next` to check the next collection.
The app starts without a calendar, but cannot send collection reminders until
you upload one.
