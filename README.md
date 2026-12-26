# TAI

A terminal client for OpenAI-compatible chat completion APIs, usable as a CLI or a Go package.

## Build

Requires Go 1.25+.

```sh
make
```

Binary output: `./bin/tai`.

Prebuilt binaries: [latest release](https://github.com/eja/tai/releases/latest).

## Usage

```sh
./bin/tai [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-api-url` | `http://127.0.0.1:9931/v1/chat/completions` | API endpoint |
| `-api-key` | | Bearer token |
| `-api-model` | | Model name |
| `-dir` | current directory | Base directory for chats and files |
| `-h`, `--help` | | Print version and usage |

## Controls

- **Chat:** `Enter` send, `Esc` menu, `Up`/`Down`/`PgUp`/`PgDn`/`Home`/`End` scroll, `Ctrl-X` clear attachments, `Ctrl-C` exit.
- **File browser:** `Space` mark files, `a` attach marked, `n` new folder.

## Files & Encryption

- All file browsing, saving, loading, and folder creation are restricted to `-dir` (symlinks outside it are ignored/rejected).
- `Load chat` decrypts `.jsonl.256` files automatically when prompted for the password.
- `Save full chat` writes `.jsonl`. Enter a password to encrypt it with AES-256-GCM (PBKDF2-HMAC-SHA256) as `.jsonl.256`; leave blank for plaintext.
- `Save last message` writes the last assistant message as plain `.md`.

## Package

```go
import "github.com/eja/tai"

err := tai.Run(tai.Config{
	APIURL:     "http://127.0.0.1:9931/v1/chat/completions",
	APIKey:     "",
	Model:      "local-model",
	DefaultDir: "./chats",
})
```
