# slog-helper

A Go package that wraps `log/slog` with opinionated defaults, multiple output formats, and environment-based configuration. One function call gets you a working logger.

## Install

```sh
go get github.com/kabili207/slog-helper
```

## Quick start

```go
import sloghelper "github.com/kabili207/slog-helper"

func main() {
    // Initialize from environment variables and set as default logger
    sloghelper.InitFromEnv()

    slog.Info("ready")
}
```

## Formats

| Format     | Value        | Description                                                  |
|------------|--------------|--------------------------------------------------------------|
| Color      | `color`      | Colorized terminal output via [slogcolor](https://github.com/MatusOllah/slogcolor). Default. |
| JSON       | `json`       | Structured JSON, good for production log aggregation.        |
| Journal    | `journal`    | systemd journal with inlined attributes (Linux only).        |
| Event Log  | `eventlog`   | Windows Event Log (Windows only).                            |

Platform-specific formats (journal, eventlog) fall back to color with a warning if the platform doesn't support them or initialization fails.

## Configuration

Levels and formats are resolved from environment variables first, then config values, then defaults.

### Environment variables

| Variable     | Values                                  |
|--------------|-----------------------------------------|
| `LOG_LEVEL`  | `debug`, `info`, `warn`, `warning`, `error` |
| `LOG_FORMAT` | `color`, `json`, `journal`, `eventlog`  |
| `DEBUG`      | Set to anything to enable debug level   |

### Priority order

**Level:** `LOG_LEVEL` env > `DEBUG` env > config value > `info`

**Format:** `LOG_FORMAT` env > config value > `color`

## Usage patterns

### Two-stage initialization

Initialize early from env vars, then reconfigure after loading your config file:

```go
func main() {
    sloghelper.InitFromEnv()

    if err := run(); err != nil {
        slog.Error("Fatal error", "error", err)
        os.Exit(1)
    }
}

func run() error {
    // ... load config ...
    sloghelper.InitFromConfig(config.LogLevel, config.LogFormat, "")
    // ...
}
```

The third parameter to `InitFromConfig` is the Windows Event Log source name. Pass `""` on Linux.

### Custom options

```go
logger := sloghelper.NewLogger(&sloghelper.Options{
    Level:  slog.LevelDebug,
    Format: sloghelper.FormatJSON,
})
```

### Standalone handler

If you need just the handler (for color or JSON formats):

```go
handler := sloghelper.NewHandler(os.Stderr, &sloghelper.Options{
    Level:  slog.LevelWarn,
    Format: sloghelper.FormatJSON,
})
```

## Bridging stdlib loggers

Many libraries accept a `*log.Logger` or an interface with `Printf`/`Println`. slog-helper provides adapters that route those calls through slog.

### StdLogger (interface adapter)

```go
// Basic adapter
stdLog := sloghelper.NewStdLogger(slog.Default(), slog.LevelInfo)
thirdPartyLib.SetLogger(stdLog) // works if the lib expects Printf/Println/Print

// With a parser to extract levels from "[DEBUG] message" prefixes
stdLog := sloghelper.NewStdLogger(slog.Default(), slog.LevelInfo,
    sloghelper.WithParser(sloghelper.BracketedLevelParser))

// With static attributes on every message
stdLog := sloghelper.NewStdLogger(slog.Default(), slog.LevelDebug,
    sloghelper.WithAttrs("component", "mqtt"))
```

### LogLogger (*log.Logger adapter)

For APIs that specifically require a `*log.Logger`:

```go
stdLog := sloghelper.NewLogLogger(slog.Default(), slog.LevelInfo,
    sloghelper.WithParser(sloghelper.BracketedLevelParser))
```

### Built-in parsers

`BracketedLevelParser` extracts log levels from `[DEBUG]`, `[INFO]`, `[WARN]`, `[ERROR]` prefixes.

`BracketedModuleParser(attrKey)` extracts a bracketed module name as a structured attribute. For example, `BracketedModuleParser("module")` turns `[mqtt] connected` into message `connected` with attr `module=mqtt`.

`ChainParsers(...)` composes multiple parsers. Each one receives the message from the previous parser. The first parser to return a non-default level wins. Attributes from all parsers are combined.

```go
parser := sloghelper.ChainParsers(
    sloghelper.BracketedLevelParser,
    sloghelper.BracketedModuleParser("component"),
)
// "[DEBUG] [mqtt] connected" -> level=DEBUG, msg="connected", component=mqtt
```

### Options

| Option            | Description                                          |
|-------------------|------------------------------------------------------|
| `WithParser`      | Set a custom parser for extracting level/attrs from messages. |
| `WithAttrs`       | Add static attributes included with every log entry. |
| `WithCapturePC`   | Toggle program counter capture for source locations. Enabled by default. |

## Windows Event Log

Event log requires a registered source. Register it during installation (requires admin):

```go
sloghelper.InstallEventSource("MyApp")
```

Remove it during uninstallation:

```go
sloghelper.RemoveEventSource("MyApp")
```

Both functions return an error on non-Windows platforms.

## License

See [LICENSE](LICENSE) for details.
