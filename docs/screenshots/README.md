# Screenshots

The images here are real screenshots of the panel's own pages, taken against a
demo server that serves the real templates, CSS and JavaScript with made-up
locations (see `panel/demo_server_test.go`). Nothing is installed or downloaded.

```bash
# 1. start the demo server
cd panel && DEMO_ADDR=127.0.0.1:8099 go test -count=1 -timeout 60m -run DemoServer -v ./...

# 2. take a screenshot with any Chromium browser, headless (Edge or Chrome)
msedge --headless=new --hide-scrollbars --force-device-scale-factor=1 \
  --window-size=1280,968 --virtual-time-budget=10000 \
  --screenshot=dashboard.png "http://127.0.0.1:8099/?lang=en"
```

- `/` is the dashboard; it runs "Test all" by itself. `?mode=google` opens the
  Google tab first. `/settings` is the Settings page (make the window tall, then
  crop the cards you want). `?lang=fa|ar|ru|zh` switches the language.
- Compress with a 256-colour palette (the UI is flat colours): each image stays
  around 20 to 40 KB.
